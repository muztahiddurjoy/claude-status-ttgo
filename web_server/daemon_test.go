package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// isolate points every file limitd uses at a temporary folder.
func isolate(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	for _, name := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_RUNTIME_DIR", "XDG_CACHE_HOME", "APPDATA", "LOCALAPPDATA", "USERPROFILE"} {
		t.Setenv(name, dir)
	}
}

func TestBackoff(t *testing.T) {
	for failures, want := range map[int]time.Duration{0: 10 * time.Second, 1: 20 * time.Second, 3: 80 * time.Second, 50: maxBackoff} {
		if got := backoff(10*time.Second, failures); got != want {
			t.Errorf("%d failures: %v, want %v", failures, got, want)
		}
	}
	if got := backoff(time.Hour, 3); got != time.Hour {
		t.Errorf("a longer interval must not shrink: %v", got)
	}
}

func TestHistory(t *testing.T) {
	isolate(t)
	h, err := loadHistory()
	if err != nil {
		t.Fatal(err)
	}
	snap := func(now int64, used float64) Snapshot {
		return Snapshot{Now: now, Accounts: []Account{{Name: "A", Limits: []Limit{{Label: "Week", Used: used}}}}}
	}
	h.add(snap(1000, 1))
	h.add(snap(1010, 2)) // too soon
	for i := int64(1); i <= maxSamples; i++ {
		h.add(snap(1000+i*sampleEvery, 3))
	}
	got := h.copy()[historyKey("A", "Week")]
	if len(got) != maxSamples || got[0].Used != 3 {
		t.Errorf("%d samples, first %+v", len(got), got[0])
	}
	again, err := loadHistory()
	if err != nil || len(again.copy()[historyKey("A", "Week")]) != maxSamples {
		t.Errorf("the history did not survive a restart: %v", err)
	}
}

func TestSameReadings(t *testing.T) {
	a := Snapshot{Accounts: []Account{{Name: "A", AsOf: 1, Limits: []Limit{{Used: 5}}}}}
	b := Snapshot{Accounts: []Account{{Name: "A", AsOf: 9, Limits: []Limit{{Used: 5}}}}}
	if !sameReadings(a, b) {
		t.Error("the reading time alone is not a change")
	}
	b.Accounts[0].Limits[0].Used = 6
	if sameReadings(a, b) {
		t.Error("usage is a change")
	}
}

func TestControlAccess(t *testing.T) {
	isolate(t)
	stopped := false
	d := &daemon{token: "secret", stop: func() { stopped = true }, history: &history{}}
	e := &engine{daemon: d, collector: newCollector(Config{}, []AccountConfig{{Name: "A"}}, nil), wake: make(chan struct{}, 1)}
	for _, tc := range []struct {
		method, path, host, token string
		want                      int
	}{
		{"GET", "/api/status", "127.0.0.1:8787", "", 200},
		{"GET", "/api/status", "evil.example:8787", "", 403},
		{"POST", "/api/status", "localhost:8787", "", 405},
		{"GET", "/api/state", "localhost:8787", "", 401},
		{"GET", "/api/state", "localhost:8787", "secret", 200},
		{"POST", "/api/stop", "localhost:8787", "wrong", 401},
		{"POST", "/api/poll", "[::1]:8787", "secret", 200},
		{"POST", "/api/board", "localhost:8787", "secret", 502}, // nothing paired
	} {
		r := httptest.NewRequest(tc.method, tc.path, nil)
		r.Host = tc.host
		r.Header.Set("Authorization", "Bearer "+tc.token)
		w := httptest.NewRecorder()
		e.handler().ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Errorf("%s %s from %s: %d, want %d", tc.method, tc.path, tc.host, w.Code, tc.want)
		}
	}
	if stopped {
		t.Error("a wrong token stopped the daemon")
	}
}

func freeAddress(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}

func TestDaemonStartsAnswersAndStops(t *testing.T) {
	isolate(t)
	exe, err := os.Executable() // any existing file: polling fails, the daemon keeps running
	if err != nil {
		t.Fatal(err)
	}
	cfg := Config{PollSeconds: 60, Listen: freeAddress(t), ClaudePath: exe + "-missing", Accounts: []AccountConfig{{Name: "A"}}}
	if err := cfg.save(); err != nil {
		t.Fatal(err)
	}
	if err := callDaemon("GET", "/api/state", nil, nil); !errors.Is(err, errNotRunning) {
		t.Fatalf("before the start: %v", err)
	}
	done := make(chan error, 1)
	go func() { done <- run(context.Background()) }()
	var s State
	for i := 0; i < 100; i++ {
		if err = callDaemon("GET", "/api/state", nil, &s); err == nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if err != nil || s.PollSeconds != 60 || s.Paired || len(s.Events) == 0 {
		t.Fatalf("state %+v, %v", s, err)
	}
	if err := stopDaemon(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(5 * time.Second):
		t.Error("run did not return")
	}
}

func TestDaemonNoticesANewLogin(t *testing.T) {
	dir := home(t, ".claude+", ".claude-office")
	t.Setenv("LIMITD_FAKE_CLAUDE", "1")
	defer func(d time.Duration) { checkEvery = d }(checkEvery)
	checkEvery = 20 * time.Millisecond
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err := (Config{PollSeconds: 60, Listen: freeAddress(t), ClaudePath: exe}).save(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- run(ctx) }()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()
	wait := func(want ...string) {
		t.Helper()
		var got []string
		for i := 0; i < 200; i++ {
			var s Snapshot
			got = nil
			if callDaemon("GET", "/api/status", nil, &s) == nil {
				for _, a := range s.Accounts {
					if len(a.Limits) > 0 {
						got = append(got, a.Name)
					}
				}
			}
			if reflect.DeepEqual(got, want) {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatalf("accounts with a reading: %q, want %q", got, want)
	}
	wait("Claude")
	login := filepath.Join(dir, ".claude-office", ".credentials.json")
	if err := os.WriteFile(login, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	wait("Claude", "Office")
	if err := os.Remove(login); err != nil {
		t.Fatal(err)
	}
	wait("Claude")
}

func TestOldDaemonIsReported(t *testing.T) {
	isolate(t)
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()
	cfg := Config{PollSeconds: 10, Listen: srv.Listener.Addr().String()}
	if err := cfg.save(); err != nil {
		t.Fatal(err)
	}
	if err := callDaemon("GET", "/api/state", nil, nil); !errors.Is(err, errOldDaemon) {
		t.Errorf("got %v", err)
	}
	t.Setenv("PATH", t.TempDir())
	if err := startService(); err == nil || !strings.Contains(err.Error(), "claude not found") {
		t.Errorf("start without claude: %v", err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cfg.ClaudePath = exe
	if err := cfg.save(); err != nil {
		t.Fatal(err)
	}
	if err := startService(); !errors.Is(err, errOldDaemon) {
		t.Errorf("start must refuse: %v", err)
	}
}
