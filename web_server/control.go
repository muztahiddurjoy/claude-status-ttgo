package main

import (
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var (
	errNotRunning = errors.New("the background service is not running")
	errOldDaemon  = errors.New("an older limitd, or another program, is using the local port: stop it first")
)

// State is everything the terminal app shows.
type State struct {
	Version     string              `json:"version"`
	PollSeconds int                 `json:"poll_seconds"`
	Snapshot    Snapshot            `json:"snapshot"`
	Paired      bool                `json:"paired"`
	Via         string              `json:"via"`
	Link        string              `json:"link"`
	Board       BoardInfo           `json:"board"`
	History     map[string][]Sample `json:"history"`
	Events      []Event             `json:"events"`
}

func (e *engine) state() State {
	s := State{
		Version:     version,
		PollSeconds: e.collector.cfg.PollSeconds,
		Snapshot:    e.collector.snapshot(),
		Paired:      e.link != nil,
		History:     e.daemon.history.copy(),
		Events:      e.daemon.events.copy(),
	}
	if e.link != nil {
		s.Via, s.Link, s.Board = e.link.status()
	}
	return s
}

// handler serves this machine only. The snapshot is open to local scripts. The
// rest needs the control token, so a web page in a browser cannot use it.
func (e *engine) handler() http.Handler {
	mux := http.NewServeMux()
	handle := func(method, path string, open bool, fn func(*http.Request) (interface{}, error)) {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			switch {
			case !isLoopback(r.Host): // a web page using DNS tricks
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			case r.Method != method:
				http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
				return
			case !open && !e.daemon.authorized(r):
				http.Error(w, "wrong control token", http.StatusUnauthorized)
				return
			}
			out, err := fn(r)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadGateway)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			if err := json.NewEncoder(w).Encode(out); err != nil {
				log.Printf("local endpoint: %v", err)
			}
		})
	}
	done := map[string]bool{"ok": true}
	handle("GET", "/api/status", true, func(*http.Request) (interface{}, error) { return e.collector.snapshot(), nil })
	handle("GET", "/api/state", false, func(*http.Request) (interface{}, error) { return e.state(), nil })
	handle("POST", "/api/poll", false, func(*http.Request) (interface{}, error) {
		select {
		case e.wake <- struct{}{}:
		default: // already asked
		}
		return done, nil
	})
	handle("POST", "/api/stop", false, func(*http.Request) (interface{}, error) {
		log.Print("stopping on request")
		time.AfterFunc(100*time.Millisecond, e.daemon.stop) // after the reply
		return done, nil
	})
	handle("POST", "/api/release", false, func(*http.Request) (interface{}, error) {
		if e.link != nil {
			e.link.release()
		}
		return done, nil
	})
	handle("POST", "/api/resume", false, func(*http.Request) (interface{}, error) {
		if e.link != nil {
			e.link.resume()
		}
		return done, nil
	})
	handle("POST", "/api/board", false, func(r *http.Request) (interface{}, error) {
		if e.link == nil {
			return nil, errors.New("no board paired")
		}
		var changes map[string]int
		if err := json.NewDecoder(io.LimitReader(r.Body, 1024)).Decode(&changes); err != nil {
			return nil, err
		}
		return done, e.link.set(r.Context(), changes)
	})
	return mux
}

func isLoopback(hostport string) bool {
	host, _, err := net.SplitHostPort(hostport)
	if err != nil {
		host = hostport
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return host == "localhost" || ip != nil && ip.IsLoopback()
}

func (d *daemon) authorized(r *http.Request) bool {
	return subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+d.token)) == 1
}

func controlTokenPath() (string, error) {
	dir, err := configDir()
	return filepath.Join(dir, "control.token"), err
}

// createControlToken reuses the saved token, or makes one only the user can read.
func createControlToken() (string, error) {
	path, err := controlTokenPath()
	if err != nil {
		return "", err
	}
	if data, err := os.ReadFile(path); err == nil && len(data) >= 32 {
		return string(data), nil
	}
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	token := hex.EncodeToString(raw)
	return token, writeFileAtomic(path, []byte(token))
}

var controlClient = &http.Client{Timeout: 30 * time.Second}

// callDaemon talks to the running daemon. `in` and `out` may be nil.
func callDaemon(method, path string, in, out interface{}) error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	if cfg.Listen == "off" {
		return errors.New(`the local endpoint is off, remove "listen" from config.json`)
	}
	tokenPath, err := controlTokenPath()
	if err != nil {
		return err
	}
	token, err := os.ReadFile(tokenPath)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	body, err := json.Marshal(in)
	if err != nil {
		return err
	}
	req, err := http.NewRequest(method, "http://"+cfg.Listen+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+string(token))
	resp, err := controlClient.Do(req)
	if err != nil {
		var netErr *net.OpError
		if errors.As(err, &netErr) && netErr.Op == "dial" {
			return errNotRunning
		}
		return err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return err
	}
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound, http.StatusUnauthorized, http.StatusForbidden:
		return errOldDaemon
	default:
		return fmt.Errorf("%s", firstLine(string(data)))
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(data, out)
}
