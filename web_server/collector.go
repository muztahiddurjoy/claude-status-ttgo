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
	active []AccountConfig // the accounts to read, which are more than cfg lists
	claude *claudeCLI

	// Used by poll only.
	planAt   []time.Time
	problems []string

	mu       sync.Mutex
	accounts []Account // same order as active
	credits  []Credit  // same order as cfg.Credits, unnamed until first read
}

func newCollector(cfg Config, active []AccountConfig, claude *claudeCLI) *collector {
	c := &collector{cfg: cfg, active: active, claude: claude, credits: make([]Credit, len(cfg.Credits)),
		planAt: make([]time.Time, len(active)), problems: make([]string, len(active))}
	for _, a := range active {
		c.accounts = append(c.accounts, Account{Name: a.Name, Limits: []Limit{}})
	}
	return c
}

// planInterval is how often the subscription name is read. It rarely changes.
const planInterval = time.Hour

// poll refreshes every account.
func (c *collector) poll(ctx context.Context) {
	for i := range c.active {
		c.check(ctx, i)
	}
}

// check refreshes one account and reports whether that worked. An account that
// fails keeps its last reading, whose as_of time lets the board mark it as old.
func (c *collector) check(ctx context.Context, i int) bool {
	a := c.active[i]
	limits, err := c.claude.usage(ctx, a.ConfigDir)
	if ctx.Err() != nil {
		return false
	}
	if err != nil {
		c.logOnce(i, a.Name, err.Error())
		return false
	}
	c.logOnce(i, a.Name, "")
	plan := ""
	if time.Since(c.planAt[i]) > planInterval {
		if plan, err = c.claude.plan(ctx, a.ConfigDir); err != nil {
			log.Printf("account %q: %v", a.Name, err)
		}
		c.planAt[i] = time.Now()
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	acc := &c.accounts[i]
	acc.Limits, acc.AsOf = limits, time.Now().Unix()
	if plan != "" {
		acc.Plan = plan
	}
	return true
}

// turns decides which account is read next. Reading one at a time keeps the cost
// the same for any number of accounts.
type turns []struct {
	last     time.Time
	resting  time.Time // no check before this, after failures
	failures int
}

// next returns the account that has waited longest, or -1 when all are resting.
func (t turns) next(now time.Time) int {
	next := -1
	for i := range t {
		if !now.Before(t[i].resting) && (next < 0 || t[i].last.Before(t[next].last)) {
			next = i
		}
	}
	return next
}

// done notes a check. Every failure in a row doubles the rest, so that a service
// problem is not made worse and an expired login costs little.
func (t turns) done(i int, ok bool, now time.Time, interval time.Duration) {
	t[i].last = now
	if ok {
		t[i].failures, t[i].resting = 0, time.Time{}
		return
	}
	t[i].failures++
	t[i].resting = now.Add(backoff(interval, t[i].failures))
}

// logOnce logs a problem when it starts and when it ends, not on every check.
func (c *collector) logOnce(i int, account, problem string) {
	if problem == c.problems[i] {
		return
	}
	if problem == "" {
		log.Printf("account %q: working again", account)
	} else {
		log.Printf("account %q: %s", account, problem)
	}
	c.problems[i] = problem
}

// applyStatusline merges readings that Claude Code sent since the last poll.
func (c *collector) applyStatusline() {
	for i, a := range c.active {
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
