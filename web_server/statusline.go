package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type statusWindow struct {
	Used   *float64 `json:"used_percentage"`
	Resets int64    `json:"resets_at"`
}

// statusInput is the part of the status line JSON that limitd uses.
// https://code.claude.com/docs/en/statusline
type statusInput struct {
	RateLimits struct {
		FiveHour *statusWindow `json:"five_hour"`
		SevenDay *statusWindow `json:"seven_day"`
	} `json:"rate_limits"`
}

type reading struct {
	AsOf   int64   `json:"as_of"`
	Limits []Limit `json:"limits"`
}

func parseStatusInput(data []byte) ([]Limit, error) {
	var in statusInput
	if err := json.Unmarshal(data, &in); err != nil {
		return nil, err
	}
	var limits []Limit
	add := func(w *statusWindow, label string, window int64) {
		if w != nil && w.Used != nil {
			limits = append(limits, Limit{label, *w.Used, w.Resets, window})
		}
	}
	add(in.RateLimits.FiveHour, sessionLabel, sessionWindow)
	add(in.RateLimits.SevenDay, weekLabel, weekWindow)
	return limits, nil
}

// statusFile is where the status line command leaves its reading for the daemon.
func statusFile(claudeConfigDir string) string {
	if claudeConfigDir == "" {
		home, _ := os.UserHomeDir()
		claudeConfigDir = filepath.Join(home, ".claude")
	}
	sum := sha256.Sum256([]byte(filepath.Clean(claudeConfigDir)))
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		dir, _ = os.UserCacheDir()
	}
	return filepath.Join(dir, appName, "statusline-"+hex.EncodeToString(sum[:6])+".json")
}

// runStatusline is the Claude Code status line command. It prints a short line
// and stores the limits for the daemon.
func runStatusline(in io.Reader, out io.Writer) error {
	data, err := io.ReadAll(in)
	if err != nil {
		return err
	}
	limits, err := parseStatusInput(data)
	if err != nil {
		return err
	}
	if len(limits) == 0 { // normal before the first response of a session
		return nil
	}
	var parts []string
	for _, l := range limits {
		parts = append(parts, fmt.Sprintf("%s %.0f%%", l.Label, l.Used))
	}
	fmt.Fprintln(out, strings.Join(parts, " · "))

	body, err := json.Marshal(reading{AsOf: time.Now().Unix(), Limits: limits})
	if err != nil {
		return err
	}
	return writeFileAtomic(statusFile(os.Getenv("CLAUDE_CONFIG_DIR")), body)
}
