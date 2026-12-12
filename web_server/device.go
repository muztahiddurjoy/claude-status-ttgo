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
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// releaseFor is how long the USB port stays free for pairing or flashing.
const releaseFor = 3 * time.Minute

// Device is the paired board, stored when pairing.
type Device struct {
	Port  string `json:"port"`            // the only serial port limitd opens
	Host  string `json:"host,omitempty"`  // empty when the board has no Wi-Fi
	IP    string `json:"ip,omitempty"`    // used when Host cannot be looked up
	Token string `json:"token,omitempty"` // authorises Wi-Fi messages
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

// link talks to the board, over USB when it is plugged in, else Wi-Fi.
type link struct {
	dev  Device
	http *http.Client

	mu       sync.Mutex // one message at a time
	port     *serialPort
	addr     string // last address that worked
	released time.Time

	infoMu sync.Mutex
	via    string // "USB", "Wi-Fi", or "" when not reachable
	state  string // last logged state
	info   BoardInfo
}

func newLink(dev Device) *link {
	return &link{dev: dev, http: &http.Client{Timeout: 8 * time.Second}}
}

func (l *link) push(ctx context.Context, s Snapshot) error {
	return l.send(ctx, s, s, "/api/status")
}

// set changes board settings such as "face", "rotation" and "brightness".
func (l *link) set(ctx context.Context, changes map[string]int) error {
	usb := map[string]interface{}{"cmd": "set"}
	for k, v := range changes {
		usb[k] = v
	}
	return l.send(ctx, usb, changes, "/api/settings")
}

func (l *link) send(ctx context.Context, usbMsg, wifiMsg interface{}, path string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	info, usbErr := l.sendUSB(usbMsg)
	if usbErr == nil {
		l.report("USB", "connected over USB", info)
		return nil
	}
	if l.dev.Host == "" {
		l.report("", "board not reachable: "+usbErr.Error(), info)
		return usbErr
	}
	info, wifiErr := l.sendWiFi(ctx, wifiMsg, path)
	if wifiErr == nil {
		l.report("Wi-Fi", "connected over Wi-Fi", info)
		return nil
	}
	l.report("", fmt.Sprintf("board not reachable: USB: %v; Wi-Fi: %v", usbErr, wifiErr), info)
	return wifiErr
}

func (l *link) sendUSB(msg interface{}) (BoardInfo, error) {
	if time.Since(l.released) < releaseFor {
		return BoardInfo{}, errors.New("port released for pairing")
	}
	if l.port == nil {
		port, err := openSerial(l.dev.Port)
		if err != nil {
			return BoardInfo{}, err
		}
		if _, err := port.hello(5); err != nil {
			port.Close()
			return BoardInfo{}, err
		}
		l.port = port
	}
	info, err := l.port.ask(msg, 3*time.Second)
	if err != nil {
		l.closePort()
	}
	return info, err
}

func (l *link) sendWiFi(ctx context.Context, msg interface{}, path string) (BoardInfo, error) {
	body, err := json.Marshal(msg)
	if err != nil {
		return BoardInfo{}, err
	}
	var tried string
	if l.addr != "" {
		info, err := l.post(ctx, l.addr, path, body)
		if err == nil {
			return info, nil
		}
		tried, l.addr = l.addr, "" // the address may have changed
	}
	addr, lookupErr := l.address(ctx)
	if lookupErr != nil {
		return BoardInfo{}, lookupErr
	}
	info, err := l.post(ctx, addr, path, body)
	if err == nil {
		l.addr = addr
	} else if tried == addr {
		return info, fmt.Errorf("no answer from %s: %w", addr, err)
	}
	return info, err
}

// address returns host or host:port for the board.
func (l *link) address(ctx context.Context) (string, error) {
	if _, _, err := net.SplitHostPort(l.dev.Host); err == nil {
		return l.dev.Host, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	ip, err := resolveHost(ctx, l.dev.Host)
	if err != nil && l.dev.IP != "" {
		return l.dev.IP, nil
	}
	return ip, err
}

func (l *link) post(ctx context.Context, addr, path string, body []byte) (BoardInfo, error) {
	var info BoardInfo
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://"+addr+path, bytes.NewReader(body))
	if err != nil {
		return info, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+l.dev.Token)
	resp, err := l.http.Do(req)
	if err != nil {
		return info, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxReply))
	if err != nil {
		return info, err
	}
	if resp.StatusCode != http.StatusOK {
		return info, fmt.Errorf("HTTP %d: %s", resp.StatusCode, firstLine(string(data)))
	}
	return info, json.Unmarshal(data, &info)
}

func (l *link) closePort() {
	if l.port != nil {
		l.port.Close()
		l.port = nil
	}
}

// release frees the USB port for a while, so that pairing can use it.
func (l *link) release() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.closePort()
	l.released = time.Now()
}

func (l *link) resume() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.released = time.Time{}
}

func (l *link) close() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.closePort()
}

// report logs changes only, so an unplugged board does not fill the log.
func (l *link) report(via, state string, info BoardInfo) {
	l.infoMu.Lock()
	defer l.infoMu.Unlock()
	if state != l.state {
		log.Print(state)
	}
	l.via, l.state = via, state
	if via != "" {
		l.info = info
	}
}

func (l *link) status() (via, state string, info BoardInfo) {
	l.infoMu.Lock()
	defer l.infoMu.Unlock()
	return l.via, l.state, l.info
}
