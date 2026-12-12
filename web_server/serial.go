package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"sort"
	"time"

	"go.bug.st/serial"
)

const maxReply = 4096

var errNoAnswer = errors.New("no answer")

// serialPort is a 115200 8N1 line to the board, exchanging one JSON object per line.
type serialPort struct {
	port serial.Port
	buf  []byte
}

func openSerial(path string) (*serialPort, error) {
	port, err := serial.Open(path, &serial.Mode{BaudRate: 115200})
	var portErr *serial.PortError
	if errors.As(err, &portErr) {
		switch portErr.Code() {
		case serial.PortBusy:
			return nil, fmt.Errorf("%s is in use by another program", path)
		case serial.PermissionDenied:
			return nil, fmt.Errorf("no permission to open %s (on Linux, join the dialout group and log in again)", path)
		case serial.PortNotFound:
			return nil, errors.New("not plugged in")
		}
	}
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	return &serialPort{port: port}, nil
}

func (p *serialPort) Close() error { return p.port.Close() }

// BoardInfo is how the board answers every message.
type BoardInfo struct {
	OK         bool     `json:"ok"`
	Error      string   `json:"error,omitempty"`
	Hello      string   `json:"hello"`
	FW         string   `json:"fw"`
	Host       string   `json:"host"`
	IP         string   `json:"ip,omitempty"`
	RSSI       int      `json:"rssi,omitempty"`
	Face       int      `json:"face"`
	Faces      []string `json:"faces"`
	Rotation   int      `json:"rotation"`
	Brightness int      `json:"brightness"`
	DrawMS     int      `json:"draw_ms"`
	Heap       int      `json:"heap"`
}

// ask sends one message and waits for the JSON reply, skipping boot messages.
func (p *serialPort) ask(msg interface{}, timeout time.Duration) (BoardInfo, error) {
	line, err := json.Marshal(msg)
	if err != nil {
		return BoardInfo{}, err
	}
	if err := p.port.ResetInputBuffer(); err != nil { // drops late answers
		return BoardInfo{}, err
	}
	p.buf = nil
	if _, err := p.port.Write(append(line, '\n')); err != nil {
		return BoardInfo{}, err
	}
	deadline := time.Now().Add(timeout)
	chunk := make([]byte, 512)
	for {
		for {
			i := bytes.IndexByte(p.buf, '\n')
			if i < 0 {
				break
			}
			var r BoardInfo
			got := bytes.TrimSpace(p.buf[:i])
			p.buf = p.buf[i+1:]
			if len(got) > 0 && got[0] == '{' && json.Unmarshal(got, &r) == nil {
				if r.Error != "" {
					return r, fmt.Errorf("board: %s", r.Error)
				}
				return r, nil
			}
		}
		if len(p.buf) > maxReply {
			p.buf = nil
		}
		left := time.Until(deadline)
		if left <= 0 {
			return BoardInfo{}, errNoAnswer
		}
		if err := p.port.SetReadTimeout(left); err != nil {
			return BoardInfo{}, err
		}
		n, err := p.port.Read(chunk) // 0 bytes when the time is up
		if err != nil {
			return BoardInfo{}, err
		}
		p.buf = append(p.buf, chunk[:n]...)
	}
}

// hello checks that the Claude Status firmware answers. A board that has just
// been powered on needs a moment, so it tries a few times.
func (p *serialPort) hello(attempts int) (BoardInfo, error) {
	for i := 0; i < attempts; i++ {
		r, err := p.ask(map[string]string{"cmd": "hello"}, time.Second)
		if err == nil && r.Hello == "claude-status" {
			return r, nil
		}
		if err != nil && !errors.Is(err, errNoAnswer) {
			return BoardInfo{}, err
		}
	}
	return BoardInfo{}, errors.New("the Claude Status firmware did not answer")
}

// listPorts returns the serial ports a board could be on. Linux names them by
// the adapter's serial number, so a saved port always means the same board.
func listPorts() ([]string, error) {
	var patterns []string
	switch runtime.GOOS {
	case "linux":
		patterns = []string{"/dev/serial/by-id/*"}
	case "darwin":
		patterns = []string{"/dev/cu.usb*", "/dev/cu.wchusb*", "/dev/cu.SLAB*"}
	default:
		return serial.GetPortsList()
	}
	var ports []string
	for _, pattern := range patterns {
		found, err := filepath.Glob(pattern)
		if err != nil {
			return nil, err
		}
		ports = append(ports, found...)
	}
	sort.Strings(ports)
	return ports, nil
}
