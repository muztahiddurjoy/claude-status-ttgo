package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"syscall"
	"time"
	"unsafe"
)

const maxReply = 4096

// serialPort is a 115200 8N1 line to the board, exchanging one JSON object per line.
type serialPort struct {
	f   *os.File
	buf []byte
}

func openSerial(path string) (*serialPort, error) {
	// O_NONBLOCK lets the Go runtime poll the port, which makes deadlines work.
	f, err := os.OpenFile(path, os.O_RDWR|syscall.O_NOCTTY|syscall.O_NONBLOCK, 0)
	if errors.Is(err, syscall.EBUSY) {
		return nil, fmt.Errorf("%s is in use (is limitd already running? systemctl --user stop limitd)", path)
	}
	if err != nil {
		return nil, err
	}
	conn, err := f.SyscallConn()
	if err != nil {
		f.Close()
		return nil, err
	}
	var setupErr error
	err = conn.Control(func(fd uintptr) { setupErr = setupPort(fd) })
	if err == nil {
		err = setupErr
	}
	if err != nil {
		f.Close()
		return nil, fmt.Errorf("configure %s: %w", path, err)
	}
	return &serialPort{f: f}, nil
}

// setupPort selects raw mode. Leaving out HUPCL keeps the board from resetting
// on close, and TIOCEXCL stops another program from sharing the port by accident.
func setupPort(fd uintptr) error {
	t := syscall.Termios{
		Cflag:  syscall.CS8 | syscall.CREAD | syscall.CLOCAL | syscall.B115200,
		Ispeed: syscall.B115200,
		Ospeed: syscall.B115200,
	}
	t.Cc[syscall.VMIN] = 1
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, fd, syscall.TCSETS, uintptr(unsafe.Pointer(&t))); e != 0 {
		return e
	}
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, fd, syscall.TIOCEXCL, 0); e != 0 {
		return e
	}
	return nil
}

// Close also gives up exclusive use, which otherwise lasts for as long as any
// other program has the port open.
func (p *serialPort) Close() error {
	if conn, err := p.f.SyscallConn(); err == nil {
		_ = conn.Control(func(fd uintptr) {
			syscall.Syscall(syscall.SYS_IOCTL, fd, syscall.TIOCNXCL, 0)
		})
	}
	return p.f.Close()
}

// reply is everything the board can answer.
type reply struct {
	OK    bool   `json:"ok"`
	Error string `json:"error"`
	Hello string `json:"hello"`
	FW    string `json:"fw"`
	Host  string `json:"host"`
	IP    string `json:"ip"`
}

// ask sends one message and waits for the JSON reply, skipping boot messages.
func (p *serialPort) ask(msg interface{}, timeout time.Duration) (reply, error) {
	line, err := json.Marshal(msg)
	if err != nil {
		return reply{}, err
	}
	if err := p.f.SetDeadline(time.Now().Add(timeout)); err != nil {
		return reply{}, err
	}
	p.buf = nil
	if _, err := p.f.Write(append(line, '\n')); err != nil {
		return reply{}, err
	}
	chunk := make([]byte, 256)
	for {
		for {
			i := bytes.IndexByte(p.buf, '\n')
			if i < 0 {
				break
			}
			var r reply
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
		n, err := p.f.Read(chunk)
		if err != nil {
			return reply{}, err
		}
		p.buf = append(p.buf, chunk[:n]...)
	}
}

// hello checks that the Claude Status firmware answers. A board that has just
// been powered on needs a moment, so it tries a few times.
func (p *serialPort) hello(attempts int) (reply, error) {
	var err error
	for i := 0; i < attempts; i++ {
		var r reply
		r, err = p.ask(map[string]string{"cmd": "hello"}, time.Second)
		if err == nil && r.Hello == "claude-status" {
			return r, nil
		}
		if err != nil && !errors.Is(err, os.ErrDeadlineExceeded) {
			return reply{}, err
		}
	}
	return reply{}, fmt.Errorf("the Claude Status firmware did not answer: %v", err)
}
