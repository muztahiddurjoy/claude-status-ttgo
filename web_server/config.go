package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	appName        = "limitd"
	minPollSeconds = 5
	maxAccounts    = 8 // kMaxAccounts in the firmware
	maxCredits     = 3
)

// Config is read from ~/.config/limitd/config.json. Every field is optional.
type Config struct {
	PollSeconds int              `json:"poll_seconds"`
	Listen      string           `json:"listen"`                // loopback JSON endpoint, "off" disables it
	ClaudePath  string           `json:"claude_path,omitempty"` // found automatically when empty
	Accounts    []AccountConfig  `json:"accounts,omitempty"`    // others are found, see allAccounts
	Credits     []ProviderConfig `json:"credits,omitempty"`
}

// AccountConfig is one Claude login. ConfigDir is the CLAUDE_CONFIG_DIR it uses.
type AccountConfig struct {
	Name      string `json:"name"`
	ConfigDir string `json:"config_dir,omitempty"` // empty for the normal folder
	Hidden    bool   `json:"hidden,omitempty"`
}

// ProviderConfig is one pay-as-you-go platform.
type ProviderConfig struct {
	Type    string  `json:"type"` // "anthropic" or "openrouter"
	Name    string  `json:"name"`
	KeyFile string  `json:"key_file"`
	Budget  float64 `json:"budget,omitempty"` // anthropic only: what the month's spend is shown against
}

func (c Config) pollInterval() time.Duration {
	return time.Duration(c.PollSeconds) * time.Second
}

func configDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, appName), nil
}

func configPath() (string, error) {
	dir, err := configDir()
	return filepath.Join(dir, "config.json"), err
}

// save checks the configuration before replacing the file.
func (c Config) save() error {
	path, err := configPath()
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	if _, err := parseConfig(data); err != nil {
		return err
	}
	return writeFileAtomic(path, append(data, '\n'))
}

func loadConfig() (Config, error) {
	path, err := configPath()
	if err != nil {
		return Config{}, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		data = []byte("{}")
	} else if err != nil {
		return Config{}, err
	}
	cfg, err := parseConfig(data)
	if err != nil {
		return Config{}, fmt.Errorf("%s: %w", path, err)
	}
	return cfg, nil
}

func parseConfig(data []byte) (Config, error) {
	cfg := Config{PollSeconds: 10, Listen: "127.0.0.1:8787"}
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields() // a misspelt option should not be ignored
	if err := dec.Decode(&cfg); err != nil {
		return Config{}, err
	}
	if cfg.PollSeconds < minPollSeconds {
		return Config{}, fmt.Errorf("poll_seconds must be at least %d", minPollSeconds)
	}
	shown := 0
	for i := range cfg.Accounts {
		a := &cfg.Accounts[i]
		if a.Name == "" {
			return Config{}, fmt.Errorf("account %d needs a name", i+1)
		}
		a.ConfigDir = expandHome(a.ConfigDir)
		if claudeDir(a.ConfigDir) == claudeDir("") {
			a.ConfigDir = "" // Claude Code treats its normal folder differently when it is named
		}
		if !a.Hidden {
			shown++
		}
	}
	if shown > maxAccounts || len(cfg.Credits) > maxCredits {
		return Config{}, fmt.Errorf("the board shows at most %d accounts and %d credits", maxAccounts, maxCredits)
	}
	for i := range cfg.Credits {
		p := &cfg.Credits[i]
		if p.Type != "anthropic" && p.Type != "openrouter" {
			return Config{}, fmt.Errorf("unknown credit type %q", p.Type)
		}
		if p.KeyFile == "" {
			return Config{}, fmt.Errorf("credit %q needs a key_file", p.Type)
		}
		p.KeyFile = expandHome(p.KeyFile)
	}
	return cfg, nil
}

func expandHome(path string) string {
	if strings.HasPrefix(path, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, path[2:])
		}
	}
	return path
}

// shortPath is the opposite of expandHome, for showing a path.
func shortPath(path string) string {
	home, err := os.UserHomeDir()
	if err != nil || !strings.HasPrefix(path, home+string(filepath.Separator)) {
		return path
	}
	return "~" + path[len(home):]
}

// writeFileAtomic replaces path in one step, readable only by the user.
func writeFileAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*") // created with mode 0600
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
