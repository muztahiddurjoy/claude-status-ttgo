package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// Device is the paired board, stored by `limitd pair`.
type Device struct {
	Port  string `json:"port"`            // /dev/serial/by-id path, so no other board is opened
	Host  string `json:"host,omitempty"`  // empty when the board has no Wi-Fi
	Token string `json:"token,omitempty"` // authorises Wi-Fi pushes
}

func devicePath() (string, error) {
	dir, err := configDir()
	return filepath.Join(dir, "device.json"), err
}

// loadDevice returns nil when nothing is paired yet.
func loadDevice() (*Device, error) {
	path, err := devicePath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var d Device
	if err := json.Unmarshal(data, &d); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &d, nil
}

func (d Device) save() error {
	path, err := devicePath()
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(path, append(data, '\n'))
}

// link delivers snapshots, over USB when the board is plugged in, else Wi-Fi.
type link struct {
	dev   Device
	port  *serialPort
	http  *http.Client
	state string // last logged state
}

func newLink(dev Device) *link {
	return &link{dev: dev, http: &http.Client{Timeout: 5 * time.Second}}
}

func (l *link) push(ctx context.Context, s Snapshot) error {
	usbErr := l.pushUSB(s)
	if usbErr == nil {
		l.report("connected over USB")
		return nil
	}
	if l.dev.Host == "" {
		l.report("board not reachable: " + usbErr.Error())
		return usbErr
	}
	wifiErr := l.pushWiFi(ctx, s)
	if wifiErr == nil {
		l.report("connected over Wi-Fi")
		return nil
	}
	l.report(fmt.Sprintf("board not reachable: USB: %v; Wi-Fi: %v", usbErr, wifiErr))
	return wifiErr
}

func (l *link) pushUSB(s Snapshot) error {
	if l.port == nil {
		port, err := openSerial(l.dev.Port)
		if err != nil {
			return err
		}
		if _, err := port.hello(5); err != nil {
			port.Close()
			return err
		}
		l.port = port
	}
	if _, err := l.port.ask(s, 3*time.Second); err != nil {
		l.port.Close()
		l.port = nil
		return err
	}
	return nil
}

func (l *link) pushWiFi(ctx context.Context, s Snapshot) error {
	body, err := json.Marshal(s)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://"+l.dev.Host+"/api/status", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+l.dev.Token)
	resp, err := l.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 200))
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, firstLine(string(msg)))
	}
	return nil
}

// report logs changes only, so an unplugged board does not fill the journal.
func (l *link) report(state string) {
	if state != l.state {
		log.Print(state)
		l.state = state
	}
}
