package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestParseConfig(t *testing.T) {
	cfg, err := parseConfig([]byte(`{}`))
	if err != nil || cfg.PollSeconds != 10 || len(cfg.Accounts) != 0 {
		t.Fatalf("defaults: %+v, %v", cfg, err)
	}
	for _, bad := range []string{
		`{"poll_second": 30}`,
		`{"poll_seconds": 1}`,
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

// TestMain lets the test program stand in for the claude CLI, on every system.
func TestMain(m *testing.M) {
	if os.Getenv("LIMITD_FAKE_CLAUDE") == "" {
		os.Exit(m.Run())
	}
	switch {
	case os.Getenv("ANTHROPIC_API_KEY") != "":
		os.Exit(9)
	case os.Args[1] == "auth":
		fmt.Println(`{"subscriptionType":"max"}`)
	case os.Getenv("CLAUDE_CONFIG_DIR") == "/broken":
		fmt.Fprintln(os.Stderr, "not logged in")
		os.Exit(1)
	default:
		fmt.Println("Current session: 12% used")
	}
}

func fakeClaude(t *testing.T) *claudeCLI {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("LIMITD_FAKE_CLAUDE", "1")
	return &claudeCLI{path: exe, workDir: t.TempDir()}
}

func TestPollAndStatusline(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	t.Setenv("ANTHROPIC_API_KEY", "must-not-reach-the-cli")
	cli := fakeClaude(t)
	c := newCollector(Config{}, []AccountConfig{{Name: "A", ConfigDir: "/a"}, {Name: "B", ConfigDir: "/broken"}}, cli)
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

func TestAccountsTakeTurns(t *testing.T) {
	const interval = 10 * time.Second
	now := time.Unix(1000, 0)
	turns := make(turns, 3)
	for i := range turns {
		turns.done(i, true, now, interval)
	}
	// Account 1 has no login any more. Its first retries come no later than its
	// usual turn, then it waits longer. The others must keep their pace.
	checked := make([]int, 3)
	var order []int
	for step := 0; step < 360; step++ { // an hour
		now = now.Add(interval)
		i := turns.next(now)
		if i < 0 {
			t.Fatalf("nothing to do at step %d", step)
		}
		checked[i]++
		if step < 5 {
			order = append(order, i)
		}
		turns.done(i, i != 1, now, interval)
	}
	if want := []int{0, 1, 2, 0, 1}; !reflect.DeepEqual(order, want) {
		t.Errorf("order %v, want %v", order, want)
	}
	if checked[0] < 160 || checked[2] < 160 {
		t.Errorf("a failing account slowed the others down: %v", checked)
	}
	if checked[1] < 10 || checked[1] > 20 { // at most every 5 minutes in the end
		t.Errorf("the failing account was checked %d times", checked[1])
	}

	turns.done(1, true, now, interval)
	if got := turns.next(now.Add(interval)); got == 1 {
		t.Error("a working account goes to the end of the queue")
	}
}

func TestAFailingAccountAloneWaits(t *testing.T) {
	now := time.Unix(1000, 0)
	turns := make(turns, 1)
	turns.done(0, false, now, 10*time.Second)
	if got := turns.next(now.Add(10 * time.Second)); got != -1 {
		t.Errorf("checked again too soon: %d", got)
	}
	if got := turns.next(now.Add(20 * time.Second)); got != 0 {
		t.Errorf("not checked again: %d", got)
	}
}

// The service may be started from a terminal that is set to one account.
func TestAccountEnv(t *testing.T) {
	for _, name := range []string{"CLAUDE_CONFIG_DIR", "CLAUDE_CODE_OAUTH_TOKEN", "ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN"} {
		t.Setenv(name, "/from-the-shell")
	}
	for _, dir := range []string{"", "/office"} {
		var got []string
		for _, kv := range accountEnv(dir) {
			if strings.Contains(kv, "/from-the-shell") || strings.HasPrefix(kv, "CLAUDE_CONFIG_DIR=") {
				got = append(got, kv)
			}
		}
		var want []string
		if dir != "" {
			want = []string{"CLAUDE_CONFIG_DIR=" + dir}
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("folder %q: got %q, want %q", dir, got, want)
		}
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
