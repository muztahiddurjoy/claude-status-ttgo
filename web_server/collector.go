package main

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"os"
	"sync"
	"time"
)

// resetSlack absorbs rounding: the CLI prints minutes, the status line seconds.
const resetSlack = 5 * 60

// collector keeps the latest reading of every account and credit source.
type collector struct {
	cfg    Config
	claude *claudeCLI

	mu       sync.Mutex
	accounts []Account
	credits  []Credit // same order as cfg.Credits, unnamed until first read
}

func newCollector(cfg Config, claude *claudeCLI) *collector {
	c := &collector{cfg: cfg, claude: claude, credits: make([]Credit, len(cfg.Credits))}
	for _, a := range cfg.Accounts {
		c.accounts = append(c.accounts, Account{Name: a.Name, Limits: []Limit{}})
	}
	return c
}

// poll refreshes everything. A source that fails keeps its last reading, whose
// as_of time lets the board mark it as old.
func (c *collector) poll(ctx context.Context) {
	for i, a := range c.cfg.Accounts {
		limits, err := c.claude.usage(ctx, a.ConfigDir)
		if err != nil {
			log.Printf("account %q: %v", a.Name, err)
			continue
		}
		plan, err := c.claude.plan(ctx, a.ConfigDir)
		if err != nil {
			log.Printf("account %q: %v", a.Name, err)
		}
		c.mu.Lock()
		acc := &c.accounts[i]
		acc.Limits, acc.AsOf = limits, time.Now().Unix()
		if plan != "" {
			acc.Plan = plan
		}
		c.mu.Unlock()
	}
}

// applyStatusline merges readings that Claude Code sent since the last poll.
func (c *collector) applyStatusline() {
	for i, a := range c.cfg.Accounts {
		data, err := os.ReadFile(statusFile(a.ConfigDir))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		var r reading
		if err == nil {
			err = json.Unmarshal(data, &r)
		}
		if err != nil {
			log.Printf("status line reading for %q: %v", a.Name, err)
			continue
		}
		c.mu.Lock()
		if acc := &c.accounts[i]; r.AsOf > acc.AsOf {
			acc.Limits, acc.AsOf = mergeLimits(acc.Limits, r.Limits), r.AsOf
		}
		c.mu.Unlock()
	}
}

// mergeLimits prefers, per limit, the later window and then the higher usage.
// An idle session can repeat old numbers, and usage only grows within a window.
func mergeLimits(current, incoming []Limit) []Limit {
	merged := append([]Limit{}, current...)
next:
	for _, in := range incoming {
		for i, cur := range merged {
			if cur.Label != in.Label {
				continue
			}
			newer := in.Resets > cur.Resets+resetSlack
			same := !newer && in.Resets >= cur.Resets-resetSlack
			if newer || (same && in.Used > cur.Used) {
				merged[i] = in
			}
			continue next
		}
		merged = append(merged, in)
	}
	return merged
}

func (c *collector) snapshot() Snapshot {
	c.applyStatusline()
	now := time.Now()
	_, offset := now.Zone()
	s := Snapshot{Version: 1, Now: now.Unix(), TZ: offset, Credits: []Credit{}}
	c.mu.Lock()
	defer c.mu.Unlock()
	s.Accounts = append(s.Accounts, c.accounts...)
	for _, cr := range c.credits {
		if cr.Name != "" {
			s.Credits = append(s.Credits, cr)
		}
	}
	return s
}
