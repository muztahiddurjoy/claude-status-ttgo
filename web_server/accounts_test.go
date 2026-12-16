package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// home makes a home folder with these Claude folders. A trailing "+" means signed in.
func home(t *testing.T, folders ...string) string {
	t.Helper()
	isolate(t)
	dir, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range folders {
		in := f[len(f)-1] == '+'
		if in {
			f = f[:len(f)-1]
		}
		if err := os.MkdirAll(filepath.Join(dir, f), 0o700); err != nil {
			t.Fatal(err)
		}
		if in {
			// Not valid on purpose: limitd must not need to read it.
			if err := os.WriteFile(filepath.Join(dir, f, ".credentials.json"), nil, 0o000); err != nil {
				t.Fatal(err)
			}
		}
	}
	return dir
}

func names(accounts []AccountConfig) []string {
	var out []string
	for _, a := range accounts {
		out = append(out, a.Name)
	}
	return out
}

func TestActiveAccounts(t *testing.T) {
	for _, tc := range []struct {
		name    string
		folders []string
		config  string
		want    []string
	}{
		{"nothing at all", nil, `{}`, []string{"Claude"}},
		{"only the normal folder", []string{".claude+"}, `{}`, []string{"Claude"}},
		{"found folders, without the empty ones", []string{".claude+", ".claude-office+", ".claude-empty", ".claude-my_side-job+", ".claudette+"}, `{}`,
			[]string{"Claude", "My side job", "Office"}},
		{"no login in the normal folder", []string{".claude", ".claude-office+"}, `{}`, []string{"Office"}},
		{"configured ones come first", []string{".claude+", ".claude-a+", ".claude-b+"},
			`{"accounts": [{"name": "Bee", "config_dir": "~/.claude-b"}]}`, []string{"Bee", "Claude", "A"}},
		{"hidden", []string{".claude+", ".claude-a+"},
			`{"accounts": [{"name": "A", "config_dir": "~/.claude-a", "hidden": true}]}`, []string{"Claude"}},
		{"all hidden", []string{".claude+"}, `{"accounts": [{"name": "Me", "hidden": true}]}`, []string{"Me"}},
		{"configured without a login", []string{".claude+"},
			`{"accounts": [{"name": "Elsewhere", "config_dir": "/data/claude"}]}`, []string{"Elsewhere", "Claude"}},
		{"the normal folder by its path", []string{".claude+"},
			`{"accounts": [{"name": "Me", "config_dir": "~/.claude/"}]}`, []string{"Me"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home(t, tc.folders...)
			cfg, err := parseConfig([]byte(tc.config))
			if err != nil {
				t.Fatal(err)
			}
			if got := names(cfg.activeAccounts()); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestAccountsHaveALimit(t *testing.T) {
	var folders []string
	for c := 'a'; c < 'a'+maxAccounts+3; c++ {
		folders = append(folders, ".claude-"+string(c)+"+")
	}
	home(t, folders...)
	cfg := Config{}
	if got := len(cfg.activeAccounts()); got != maxAccounts {
		t.Errorf("%d accounts shown, want %d", got, maxAccounts)
	}
	if got := len(cfg.allAccounts()); got != maxAccounts+4 { // and the normal folder
		t.Errorf("%d accounts listed", got)
	}
}

// The normal folder must be used without CLAUDE_CONFIG_DIR: setting it, even to
// the same folder, makes Claude Code look for its settings file elsewhere.
func TestNormalFolderHasNoPath(t *testing.T) {
	dir := home(t, ".claude+", ".claude-office+")
	cfg, err := parseConfig([]byte(`{"accounts": [{"name": "Me", "config_dir": "~/.claude"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	got := cfg.activeAccounts()
	want := []AccountConfig{{Name: "Me"}, {Name: "Office", ConfigDir: filepath.Join(dir, ".claude-office")}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

// On macOS the login is in the keychain, so the profile file has to tell.
func TestHasProfile(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".claude.json")
	if hasProfile(path) {
		t.Error("a missing file is not a login")
	}
	for text, want := range map[string]bool{`{}`: false, `{"oauthAccount": null}`: false, `{"oauthAccount": {"x": 1}}`: true, `{`: false} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := hasProfile(path); got != want {
			t.Errorf("%s: %v", text, got)
		}
	}
}

// The firmware refuses messages over kMaxMessage.
func TestFullMessageFitsTheBoard(t *testing.T) {
	const kMaxMessage = 4096
	s := Snapshot{Version: 1, Now: 1797097350, TZ: 21600}
	for i := 0; i < maxAccounts; i++ {
		a := Account{Name: "nineteen characters", Plan: "Enterprise", AsOf: 1797097350}
		for j := 0; j < 4; j++ {
			a.Limits = append(a.Limits, Limit{"Sonnet 4.5 week", 26.512345678, 1797541200, weekWindow})
		}
		s.Accounts = append(s.Accounts, a)
	}
	for i := 0; i < maxCredits; i++ {
		s.Credits = append(s.Credits, Credit{"nineteen characters", 1234.5678901234, 5000.25})
	}
	data, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%d bytes", len(data))
	if len(data) > kMaxMessage {
		t.Errorf("%d bytes, the board takes %d", len(data), kMaxMessage)
	}
}
