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

const appName = "limitd"

// Config is read from ~/.config/limitd/config.json. Every field is optional.
type Config struct {
	PollMinutes int              `json:"poll_minutes"`
	Listen      string           `json:"listen"`      // loopback JSON endpoint, "off" disables it
	ClaudePath  string           `json:"claude_path"` // found automatically when empty
	Accounts    []AccountConfig  `json:"accounts"`
	Credits     []ProviderConfig `json:"credits"`
}

// AccountConfig is one Claude login. ConfigDir is the CLAUDE_CONFIG_DIR it uses.
type AccountConfig struct {
	Name      string `json:"name"`
	ConfigDir string `json:"config_dir"`
}

// ProviderConfig is one pay-as-you-go platform.
type ProviderConfig struct {
	Type    string  `json:"type"` // "anthropic" or "openrouter"
	Name    string  `json:"name"`
	KeyFile string  `json:"key_file"`
	Budget  float64 `json:"budget"` // anthropic only: what the month's spend is shown against
}

func (c Config) pollInterval() time.Duration {
	return time.Duration(c.PollMinutes) * time.Minute
}

func configDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, appName), nil
}

func loadConfig() (Config, error) {
	dir, err := configDir()
	if err != nil {
		return Config{}, err
	}
	path := filepath.Join(dir, "config.json")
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
	cfg := Config{PollMinutes: 5, Listen: "127.0.0.1:8787"}
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields() // a misspelt option should not be ignored
	if err := dec.Decode(&cfg); err != nil {
		return Config{}, err
	}
	if cfg.PollMinutes < 1 {
		return Config{}, errors.New("poll_minutes must be at least 1")
	}
	if len(cfg.Accounts) == 0 {
		cfg.Accounts = []AccountConfig{{Name: "Claude"}}
	}
	for i := range cfg.Accounts {
		if cfg.Accounts[i].Name == "" {
			return Config{}, fmt.Errorf("account %d needs a name", i+1)
		}
		cfg.Accounts[i].ConfigDir = expandHome(cfg.Accounts[i].ConfigDir)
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
