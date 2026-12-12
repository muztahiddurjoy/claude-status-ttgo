package main

import (
	"bytes"
	"context"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestParseConfig(t *testing.T) {
	cfg, err := parseConfig([]byte(`{}`))
	if err != nil || cfg.PollMinutes != 5 || len(cfg.Accounts) != 1 {
		t.Fatalf("defaults: %+v, %v", cfg, err)
	}
	for _, bad := range []string{
		`{"poll_minuts": 3}`,
		`{"poll_minutes": 0}`,
		`{"accounts": [{"config_dir": "/x"}]}`,
		`{"credits": [{"type": "nope", "key_file": "/x"}]}`,
		`{"credits": [{"type": "anthropic"}]}`,
	} {
		if _, err := parseConfig([]byte(bad)); err == nil {
			t.Errorf("%s: want an error", bad)
		}
	}
}

func TestMergeLimits(t *testing.T) {
	current := []Limit{{"Session", 40, 10000, sessionWindow}, {"Opus week", 9, 90000, weekWindow}}
	for _, tc := range []struct {
		name     string
		incoming Limit
		want     float64
	}{
		{"same window, more used", Limit{"Session", 45, 10030, sessionWindow}, 45},
		{"same window, repeated old value", Limit{"Session", 30, 10030, sessionWindow}, 40},
		{"new window", Limit{"Session", 2, 28000, sessionWindow}, 2},
		{"previous window", Limit{"Session", 99, 1000, sessionWindow}, 40},
	} {
		got := mergeLimits(current, []Limit{tc.incoming})
		if len(got) != 2 || got[0].Used != tc.want || got[1] != current[1] {
			t.Errorf("%s: got %+v", tc.name, got)
		}
	}
}

// fakeClaude writes a script that stands in for the CLI.
func fakeClaude(t *testing.T, script string) *claudeCLI {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "claude")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
	return &claudeCLI{path: path, workDir: dir}
}

func TestPollAndStatusline(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	t.Setenv("ANTHROPIC_API_KEY", "must-not-reach-the-cli")
	cli := fakeClaude(t, `
[ -n "$ANTHROPIC_API_KEY" ] && exit 9
case "$1" in
auth) echo '{"subscriptionType":"max"}' ;;
*) [ "$CLAUDE_CONFIG_DIR" = /broken ] && { echo "not logged in" >&2; exit 1; }
   echo "Current session: 12% used" ;;
esac`)
	cfg := Config{Accounts: []AccountConfig{{Name: "A", ConfigDir: "/a"}, {Name: "B", ConfigDir: "/broken"}}}
	c := newCollector(cfg, cli)
	c.poll(context.Background())

	s := c.snapshot()
	if a := s.Accounts[0]; a.Plan != "Max" || a.AsOf == 0 || a.Limits[0].Used != 12 {
		t.Errorf("account A: %+v", a)
	}
	if b := s.Accounts[1]; b.AsOf != 0 || len(b.Limits) != 0 {
		t.Errorf("a failed account must stay empty: %+v", b)
	}

	// A later status line reading for account A shows up in the next snapshot.
	c.accounts[0].AsOf -= 60
	t.Setenv("CLAUDE_CONFIG_DIR", "/a")
	var out bytes.Buffer
	in := `{"model":{},"rate_limits":{"five_hour":{"used_percentage":23.5,"resets_at":1738425600}}}`
	if err := runStatusline(strings.NewReader(in), &out); err != nil {
		t.Fatal(err)
	}
	if out.String() != "Session 24%\n" {
		t.Errorf("status line printed %q", out.String())
	}
	want := []Limit{{"Session", 23.5, 1738425600, sessionWindow}}
	if got := c.snapshot().Accounts[0].Limits; !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestStatuslineWithoutLimits(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	var out bytes.Buffer
	if err := runStatusline(strings.NewReader(`{"model":{}}`), &out); err != nil || out.Len() != 0 {
		t.Errorf("got %q, %v", out.String(), err)
	}
}

func TestExampleConfig(t *testing.T) {
	data, err := os.ReadFile("config.example.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parseConfig(data); err != nil {
		t.Error(err)
	}
}

func TestHandler(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	c := newCollector(Config{Accounts: []AccountConfig{{Name: "A"}}}, nil)
	for method, want := range map[string]int{"GET": 200, "POST": 405} {
		w := httptest.NewRecorder()
		handler(c).ServeHTTP(w, httptest.NewRequest(method, "/api/status", nil))
		if w.Code != want {
			t.Errorf("%s: %d, want %d", method, w.Code, want)
		}
	}
}
