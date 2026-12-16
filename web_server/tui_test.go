package main

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func sampleTUI(w, h int) *tui {
	now := time.Now()
	m := &tui{now: now, width: w, height: h}
	m.state = State{PollSeconds: 10, Paired: true, Via: "USB",
		Board: BoardInfo{Host: "claude-status-ab12", FW: "0.2.0", Faces: []string{"Rings", "Fuel"}, Brightness: 255},
		Snapshot: Snapshot{Now: now.Unix(),
			Accounts: []Account{{Name: "Personal", Plan: "Pro", AsOf: now.Unix(), Limits: []Limit{
				{"Session", 22, now.Unix() + 9000, sessionWindow}, {"Week", 95, now.Unix() + 400000, weekWindow}}}},
			Credits: []Credit{{"Claude API", 12.5, 50}, {"Other", 3, 0}}},
		Events: []Event{{now.Unix(), "connected over USB"}},
	}
	return m
}

func keys(m *tui, names ...string) {
	for _, k := range names {
		msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
		switch k {
		case "enter":
			msg = tea.KeyMsg{Type: tea.KeyEnter}
		case "esc":
			msg = tea.KeyMsg{Type: tea.KeyEsc}
		case "right":
			msg = tea.KeyMsg{Type: tea.KeyRight}
		case "down":
			msg = tea.KeyMsg{Type: tea.KeyDown}
		}
		m.Update(msg)
	}
}

// Every screen must fill the terminal exactly, or the display scrolls.
func TestViewsFitTheTerminal(t *testing.T) {
	isolate(t)
	for _, size := range [][2]int{{64, 20}, {80, 24}, {95, 30}, {96, 24}, {140, 45}} {
		m := sampleTUI(size[0], size[1])
		check := func(name string) {
			t.Helper()
			lines := strings.Split(m.View(), "\n")
			if len(lines) != size[1] {
				t.Errorf("%s at %v: %d lines", name, size, len(lines))
			}
			for _, l := range lines {
				if lipgloss.Width(l) > size[0] {
					t.Errorf("%s at %v: line is %d wide: %q", name, size, lipgloss.Width(l), l)
				}
			}
		}
		check("main")
		keys(m, "c")
		check("settings")
		keys(m, "down", "down", "enter")
		check("form")
		keys(m, "esc", "esc", "p")
		check("ports")
		m.mode, m.err = modeMain, errNotRunning
		check("not running")
	}
}

func TestSettingsAreSaved(t *testing.T) {
	isolate(t)
	m := sampleTUI(100, 30)
	keys(m, "c", "right", "down", "down", "enter", "W", "o", "r", "k", "enter", "/", "w", "enter")
	cfg, err := loadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.PollSeconds != 15 || len(cfg.Accounts) != 2 || cfg.Accounts[1] != (AccountConfig{Name: "Work", ConfigDir: "/w"}) {
		t.Fatalf("saved %+v (notice %q)", cfg, m.notice)
	}
	keys(m, "d") // the cursor is on the new account
	if cfg, _ = loadConfig(); len(cfg.Accounts) != 1 {
		t.Errorf("not removed: %+v", cfg.Accounts)
	}
}

func TestFoundAccountsInSettings(t *testing.T) {
	dir := home(t, ".claude+", ".claude-empty", ".claude-office+")
	office, empty := filepath.Join(dir, ".claude-office"), filepath.Join(dir, ".claude-empty")
	saved := func() Config {
		t.Helper()
		cfg, err := loadConfig()
		if err != nil {
			t.Fatal(err)
		}
		return cfg
	}
	m := sampleTUI(100, 30)
	keys(m, "c")
	for _, want := range []string{"Claude", "Empty", "not signed in", "Office"} {
		if !strings.Contains(m.View(), want) {
			t.Errorf("settings do not show %q:\n%s", want, m.View())
		}
	}

	// Renaming keeps the order on the board, and leaves out the folder without a login.
	keys(m, "down", "down", "down", "enter", "2", "enter", "enter")
	want := []AccountConfig{{Name: "Claude"}, {Name: "Office2", ConfigDir: office}}
	if got := saved(); !reflect.DeepEqual(got.Accounts, want) || !reflect.DeepEqual(got.activeAccounts(), want) {
		t.Fatalf("after the new name: %+v (notice %q)", got.Accounts, m.notice)
	}

	// A found folder cannot be removed, so it is hidden, and shown again.
	keys(m, "d")
	if got := names(saved().activeAccounts()); !reflect.DeepEqual(got, []string{"Claude"}) {
		t.Errorf("after hiding: %q (notice %q)", got, m.notice)
	}
	if !strings.Contains(m.View(), "hidden") {
		t.Error("the hidden account must stay in the list")
	}
	keys(m, "d")
	if got := names(saved().activeAccounts()); !reflect.DeepEqual(got, []string{"Claude", "Office2"}) {
		t.Errorf("after showing it again: %q", got)
	}

	// Hiding the one without a login changes nothing on the board.
	keys(m, "down", "d")
	if got := saved().Accounts; len(got) != 3 || got[2] != (AccountConfig{Name: "Empty", ConfigDir: empty, Hidden: true}) {
		t.Errorf("hidden without a login: %+v", got)
	}
}

func TestTheLastAccountStays(t *testing.T) {
	home(t, ".claude+")
	m := sampleTUI(100, 30)
	keys(m, "c", "down", "d")
	if !m.noticeBad {
		t.Error("want a message")
	}
	cfg, err := loadConfig()
	if err != nil || len(cfg.Accounts) != 0 {
		t.Errorf("%+v, %v", cfg, err)
	}
}

func TestCreditKeyIsPrivate(t *testing.T) {
	isolate(t)
	m := sampleTUI(100, 30)
	keys(m, "c", "down", "down", "down", "enter", "enter", "enter", "s", "e", "c")
	if strings.Contains(m.View(), "sec") {
		t.Error("the key is readable on screen")
	}
	keys(m, "enter", "enter")
	cfg, err := loadConfig()
	if err != nil || len(cfg.Credits) != 1 {
		t.Fatalf("%+v, %v, notice %q", cfg, err, m.notice)
	}
	if key, err := readKey(cfg.Credits[0].KeyFile); err != nil || key != "sec" {
		t.Errorf("key %q, %v", key, err)
	}
	path, _ := configPath()
	if data, _ := os.ReadFile(path); strings.Contains(string(data), "sec\"") {
		t.Error("the key must not be in config.json")
	}
}

func TestBoardKeysNeedABoard(t *testing.T) {
	m := sampleTUI(100, 30)
	m.state.Via = ""
	if cmd := m.mainKey("f"); cmd != nil || !m.noticeBad {
		t.Error("want a message when the board is away")
	}
	m.err = errors.New("x")
	if !strings.Contains(m.View(), "x") {
		t.Error("the problem is not shown")
	}
}

func TestGraph(t *testing.T) {
	rows := graph([]Sample{{50, 100}, {100, 0}}, 0, 100, 4, 2)
	if len(rows) != 2 || lipgloss.Width(rows[0]) != 4 {
		t.Fatalf("%q", rows)
	}
	if !strings.Contains(rows[0], "⣿") {
		t.Errorf("full use should fill the top row: %q", rows)
	}
}
