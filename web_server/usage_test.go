package main

import (
	"errors"
	"testing"
	"time"
)

func dhaka(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("Asia/Dhaka")
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

func TestParseUsage(t *testing.T) {
	loc := dhaka(t)
	now := time.Date(2026, 12, 12, 23, 40, 0, 0, loc)
	// Real output from Claude Code 2.1.346, plus a model-specific week.
	text := `You are currently using your subscription to power your Claude Code usage

Current session: 12% used · 1h 56m of 5h · resets Dec 13, 2:40am (Asia/Dhaka)
Current week (all models): 25% used · day 2 of 7 · resets Dec 18, 3am (Asia/Dhaka)
Current week (Opus only): 7.5% used · resets Dec 18, 3am (Asia/Dhaka)

What's contributing to your usage?
  90%  Start fresh when you switch tasks · run /clear
`
	got, err := parseUsage(text, now)
	if err != nil {
		t.Fatal(err)
	}
	week := time.Date(2026, 12, 18, 3, 0, 0, 0, loc).Unix()
	want := []Limit{
		{"Session", 12, time.Date(2026, 12, 13, 2, 40, 0, 0, loc).Unix(), 18000},
		{"Week", 25, week, 604800},
		{"Opus week", 7.5, week, 604800},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d limits, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("limit %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestParseUsageWithoutReset(t *testing.T) {
	got, err := parseUsage("Current session: 0% used\n", time.Now())
	if err != nil || len(got) != 1 || got[0].Resets != 0 {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestParseUsageErrors(t *testing.T) {
	if _, err := parseUsage("Invalid API key", time.Now()); !errors.Is(err, errNoLimits) {
		t.Errorf("want errNoLimits, got %v", err)
	}
	// A reset time we cannot read must fail, not show a wrong countdown.
	if _, err := parseUsage("Current session: 5% used · resets soonish (UTC)", time.Now()); err == nil {
		t.Error("want an error for an unknown reset format")
	}
}

func TestParseReset(t *testing.T) {
	loc := dhaka(t)
	newYearsEve := time.Date(2026, 12, 31, 23, 0, 0, 0, loc)
	for _, tc := range []struct {
		text string
		want time.Time
	}{
		{"Jan 1, 2:40am", time.Date(2027, 1, 1, 2, 40, 0, 0, loc)},
		{"Dec 31, 11:30pm", time.Date(2026, 12, 31, 23, 30, 0, 0, loc)},
		{"11:30pm", time.Date(2026, 12, 31, 23, 30, 0, 0, loc)},
		{"4am", time.Date(2027, 1, 1, 4, 0, 0, 0, loc)},
	} {
		got, err := parseReset(tc.text, "Asia/Dhaka", newYearsEve)
		if err != nil || !got.Equal(tc.want) {
			t.Errorf("%q = %v, %v; want %v", tc.text, got, err, tc.want)
		}
	}
}
