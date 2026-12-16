package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

const defaultAccount = "Claude" // the name of the normal folder, ~/.claude

// accountInfo is an account limitd knows of, shown on the board or not.
type accountInfo struct {
	AccountConfig
	Saved    bool // written in config.json
	Found    bool // a folder limitd finds by itself, so removing it has no effect
	SignedIn bool
	Shown    bool
}

// claudeDir returns the folder of an account. The normal one has no configured path.
func claudeDir(configDir string) string {
	if configDir == "" {
		home, _ := os.UserHomeDir()
		return filepath.Join(home, ".claude")
	}
	return filepath.Clean(configDir)
}

// allAccounts lists the configured accounts, then the other Claude folders in
// the home folder. A found folder is shown once somebody has signed in there.
func (c Config) allAccounts() []accountInfo {
	var list []accountInfo
	at := map[string]int{}
	for _, a := range c.Accounts {
		at[claudeDir(a.ConfigDir)] = len(list)
		list = append(list, accountInfo{AccountConfig: a, Saved: true})
	}
	for _, dir := range append([]string{""}, findAccountDirs()...) {
		if i, ok := at[claudeDir(dir)]; ok {
			list[i].Found = true
			continue
		}
		list = append(list, accountInfo{AccountConfig: AccountConfig{Name: folderName(dir), ConfigDir: dir}, Found: true})
	}
	shown := 0
	for i := range list {
		a := &list[i]
		a.SignedIn = signedIn(a.ConfigDir)
		a.Shown = !a.Hidden && (a.Saved || a.SignedIn) && shown < maxAccounts
		if a.Shown {
			shown++
		}
	}
	if shown == 0 {
		list[0].Shown = true // the board needs one, and can then say that it has no reading
	}
	return list
}

// activeAccounts are the ones to read and to show, in order.
func (c Config) activeAccounts() []AccountConfig {
	var active []AccountConfig
	for _, a := range c.allAccounts() {
		if a.Shown {
			active = append(active, a.AccountConfig)
		}
	}
	return active
}

func accountNames(accounts []AccountConfig) string {
	var names []string
	for _, a := range accounts {
		names = append(names, a.Name)
	}
	return strings.Join(names, ", ")
}

// findAccountDirs returns the folders named like ~/.claude-work, sorted by name.
func findAccountDirs() []string {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	entries, err := os.ReadDir(home)
	if err != nil {
		return nil
	}
	var dirs []string
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), ".claude-") && !strings.HasPrefix(e.Name(), ".claude_") {
			continue
		}
		path := filepath.Join(home, e.Name())
		if info, err := os.Stat(path); err == nil && info.IsDir() { // also through a link
			dirs = append(dirs, path)
		}
	}
	sort.Strings(dirs)
	return dirs
}

// folderName turns ~/.claude-my_job into "My job".
func folderName(dir string) string {
	if dir == "" {
		return defaultAccount
	}
	name := strings.TrimPrefix(filepath.Base(dir), ".claude")
	name = strings.TrimSpace(strings.NewReplacer("-", " ", "_", " ").Replace(name))
	first, size := utf8.DecodeRuneInString(name)
	if size == 0 {
		return defaultAccount
	}
	return string(unicode.ToUpper(first)) + name[size:]
}

// signedIn checks that a login exists, without opening the file that holds it.
func signedIn(configDir string) bool {
	if _, err := os.Stat(filepath.Join(claudeDir(configDir), ".credentials.json")); err == nil {
		return true
	}
	if runtime.GOOS != "darwin" {
		return false
	}
	// macOS keeps the login in the keychain. The profile next to it is readable.
	if configDir == "" {
		home, _ := os.UserHomeDir()
		return hasProfile(filepath.Join(home, ".claude.json"))
	}
	return hasProfile(filepath.Join(configDir, ".claude.json"))
}

func hasProfile(path string) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	var profile struct {
		Account *json.RawMessage `json:"oauthAccount"`
	}
	return json.Unmarshal(data, &profile) == nil && profile.Account != nil
}
