//go:build linux

package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"syscall"
	"testing"
	"unsafe"
)

// openPTY returns a pseudo terminal: the test plays the board on the master side.
func openPTY(t *testing.T) (*os.File, string) {
	t.Helper()
	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Skip("no pseudo terminals:", err)
	}
	t.Cleanup(func() { master.Close() })
	var unlock, n int32
	for req, arg := range map[uintptr]*int32{syscall.TIOCSPTLCK: &unlock, syscall.TIOCGPTN: &n} {
		if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, master.Fd(), req, uintptr(unsafe.Pointer(arg))); e != 0 {
			t.Fatal(e)
		}
	}
	return master, fmt.Sprintf("/dev/pts/%d", n)
}

func TestPushUSB(t *testing.T) {
	master, path := openPTY(t)
	got := make(chan Snapshot, 1)
	go func() {
		in := bufio.NewScanner(master)
		for in.Scan() {
			if strings.Contains(in.Text(), `"cmd":"hello"`) {
				fmt.Fprint(master, "rst:0x1 (POWERON_RESET)\r\n{not json\r\n")
				fmt.Fprint(master, `{"hello":"claude-status","fw":"0.1.0","host":"claude-status-ab12"}`+"\n")
				continue
			}
			var s Snapshot
			if json.Unmarshal(in.Bytes(), &s) == nil {
				got <- s
				fmt.Fprintln(master, `{"ok":true}`)
			}
		}
	}()
	l := newLink(Device{Port: path})
	if err := l.push(context.Background(), Snapshot{Version: 1, Now: 42}); err != nil {
		t.Fatal(err)
	}
	if s := <-got; s.Now != 42 {
		t.Errorf("board received %+v", s)
	}
	if via, _, _ := l.status(); via != "USB" {
		t.Errorf("via = %q", via)
	}
	l.close()
}

func TestPushFallsBackToWiFi(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" || r.URL.Path != "/api/status" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		fmt.Fprint(w, `{"ok":true,"face":1}`)
	}))
	defer srv.Close()
	host := strings.TrimPrefix(srv.URL, "http://")

	if err := newLink(Device{Port: "/nonexistent", Host: host, Token: "tok"}).push(context.Background(), Snapshot{}); err != nil {
		t.Error(err)
	}
	if err := newLink(Device{Port: "/nonexistent", Host: host, Token: "bad"}).push(context.Background(), Snapshot{}); err == nil {
		t.Error("want an error for a rejected token")
	}
	if err := newLink(Device{Port: "/nonexistent"}).push(context.Background(), Snapshot{}); err == nil {
		t.Error("want an error when only USB is paired and it is missing")
	}
}
