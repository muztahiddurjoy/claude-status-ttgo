package main

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	sessionLabel  = "Session"
	weekLabel     = "Week"
	sessionWindow = int64(5 * 60 * 60)
	weekWindow    = int64(7 * 24 * 60 * 60)
)

var (
	errNoLimits = errors.New("no limits in /usage output (is this account signed in with a Claude subscription?)")

	// Current week (all models): 25% used · day 2 of 7 · resets Dec 18, 3am (Asia/Dhaka)
	limitLine = regexp.MustCompile(`(?m)^\s*Current (session|week)(?: \(([^)]+)\))?: (\d+(?:\.\d+)?)% used(.*)$`)
	resetPart = regexp.MustCompile(`resets (.+?) \(([^)]+)\)`)
)

// parseUsage reads the text printed by `claude -p "/usage"`.
func parseUsage(text string, now time.Time) ([]Limit, error) {
	var limits []Limit
	for _, m := range limitLine.FindAllStringSubmatch(text, -1) {
		used, err := strconv.ParseFloat(m[3], 64)
		if err != nil {
			return nil, fmt.Errorf("percentage %q: %w", m[3], err)
		}
		limit := Limit{Label: sessionLabel, Used: used, Window: sessionWindow}
		if m[1] == "week" {
			limit.Label, limit.Window = weekLabel, weekWindow
			if scope := m[2]; scope != "" && !strings.EqualFold(scope, "all models") {
				limit.Label = strings.TrimSuffix(scope, " only") + " week"
			}
		}
		if r := resetPart.FindStringSubmatch(m[4]); r != nil {
			at, err := parseReset(r[1], r[2], now)
			if err != nil {
				return nil, err
			}
			limit.Resets = at.Unix()
		}
		limits = append(limits, limit)
	}
	if len(limits) == 0 {
		return nil, errNoLimits
	}
	return limits, nil
}

// parseReset turns "Dec 13, 2:40am" or "2:40am" into the next such moment.
// The text has no year, so the one closest to now is used.
func parseReset(text, zone string, now time.Time) (time.Time, error) {
	loc, err := time.LoadLocation(zone)
	if err != nil {
		return time.Time{}, fmt.Errorf("reset time zone: %w", err)
	}
	now = now.In(loc)

	for _, layout := range []string{"Jan 2, 3:04pm", "Jan 2, 3pm", "Jan 2"} {
		t, err := time.Parse(layout, text)
		if err != nil {
			continue
		}
		at := time.Date(now.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), 0, 0, loc)
		if at.Before(now.AddDate(0, -6, 0)) {
			at = at.AddDate(1, 0, 0)
		} else if at.After(now.AddDate(0, 6, 0)) {
			at = at.AddDate(-1, 0, 0)
		}
		return at, nil
	}
	for _, layout := range []string{"3:04pm", "3pm"} {
		t, err := time.Parse(layout, text)
		if err != nil {
			continue
		}
		at := time.Date(now.Year(), now.Month(), now.Day(), t.Hour(), t.Minute(), 0, 0, loc)
		if at.Before(now) {
			at = at.AddDate(0, 0, 1)
		}
		return at, nil
	}
	return time.Time{}, fmt.Errorf("unrecognised reset time %q", text)
}
