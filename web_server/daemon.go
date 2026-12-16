package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"time"
)

var checkEvery = 5 * time.Second // how soon a changed reading, setting or login is noticed

const (
	pushEvery   = 30 * time.Second // regular update, which also tells the board we are alive
	maxBackoff  = 5 * time.Minute
	sampleEvery = int64(60)
	maxSamples  = 24 * 60 // one day
)

// Sample is one point of the usage history.
type Sample struct {
	T    int64   `json:"t"`
	Used float64 `json:"used"`
}

// history remembers a day of usage per account and limit. It is kept in a cache
// file, so a restart does not empty the graph.
type history struct {
	path   string
	mu     sync.Mutex
	series map[string][]Sample
}

func loadHistory() (*history, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}
	h := &history{path: filepath.Join(cache, appName, "history.json")}
	data, err := os.ReadFile(h.path)
	if os.IsNotExist(err) {
		return h, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &h.series); err != nil {
		log.Printf("starting a new history, the old one is damaged: %v", err)
		h.series = nil
	}
	return h, nil
}

func historyKey(account, limit string) string { return account + "/" + limit }

func (h *history) add(s Snapshot) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.series == nil {
		h.series = map[string][]Sample{}
	}
	added := false
	for _, a := range s.Accounts {
		for _, l := range a.Limits {
			key := historyKey(a.Name, l.Label)
			points := h.series[key]
			if n := len(points); n > 0 && s.Now-points[n-1].T < sampleEvery {
				continue
			}
			points = append(points, Sample{s.Now, l.Used})
			if len(points) > maxSamples {
				points = points[len(points)-maxSamples:]
			}
			h.series[key] = points
			added = true
		}
	}
	if !added || h.path == "" {
		return
	}
	data, err := json.Marshal(h.series)
	if err == nil {
		err = writeFileAtomic(h.path, data)
	}
	if err != nil {
		log.Printf("saving the history: %v", err)
	}
}

func (h *history) copy() map[string][]Sample {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make(map[string][]Sample, len(h.series))
	for k, v := range h.series {
		out[k] = append([]Sample(nil), v...)
	}
	return out
}

// Event is one log line, shown in the terminal app.
type Event struct {
	T    int64  `json:"t"`
	Text string `json:"text"`
}

// eventLog keeps the last log lines. It is an io.Writer for the log package.
type eventLog struct {
	mu     sync.Mutex
	events []Event
}

func (e *eventLog) Write(p []byte) (int, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.events = append(e.events, Event{time.Now().Unix(), strings.TrimSpace(string(p))})
	if len(e.events) > 50 {
		e.events = e.events[len(e.events)-50:]
	}
	return len(p), nil
}

func (e *eventLog) copy() []Event {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]Event{}, e.events...)
}

// daemon is what stays the same when the configuration is reloaded.
type daemon struct {
	token   string // authorises the control endpoints
	stop    context.CancelFunc
	history *history
	events  eventLog
}

func run(ctx context.Context) error {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	token, err := createControlToken()
	if err != nil {
		return err
	}
	past, err := loadHistory()
	if err != nil {
		return err
	}
	d := &daemon{token: token, stop: stop, history: past}
	log.SetOutput(io.MultiWriter(os.Stderr, &d.events))
	log.Printf("limitd %s started", version)
	first := true
	for ctx.Err() == nil {
		err := d.runOnce(ctx)
		if err != nil && first {
			return err // a broken start should be visible, not retried
		}
		if err != nil {
			log.Print(err)
			sleep(ctx, checkEvery)
		}
		first = false
	}
	return nil
}

// runOnce works with one configuration and returns when a file changes, or when
// an account signs in or out.
func (d *daemon) runOnce(parent context.Context) error {
	files, err := fileTimes()
	if err != nil {
		return err
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	accounts := cfg.activeAccounts()
	claude, err := newClaudeCLI(cfg.ClaudePath)
	if err != nil {
		return err
	}
	dev, err := loadDevice()
	if err != nil {
		return err
	}

	ctx, cancel := context.WithCancel(parent)
	var workers sync.WaitGroup
	defer workers.Wait()
	defer cancel()

	e := &engine{daemon: d, collector: newCollector(cfg, accounts, claude), wake: make(chan struct{}, 1)}
	if dev != nil {
		e.link = newLink(*dev)
		defer e.link.close()
	} else {
		log.Print("no board paired yet")
	}
	if cfg.Listen != "off" {
		srv := &http.Server{Addr: cfg.Listen, Handler: e.handler(), ReadHeaderTimeout: 5 * time.Second}
		workers.Add(1)
		go func() {
			defer workers.Done()
			if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
				log.Printf("local endpoint: %v", err)
			}
		}()
		defer srv.Close()
	}

	ready := make(chan struct{}) // closed after the first reading, so the board never gets an empty one
	workers.Add(1)
	go func() {
		defer workers.Done()
		e.pollLoop(ctx, ready)
	}()
	if len(cfg.Credits) > 0 {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for ctx.Err() == nil {
				e.collector.pollCredits(ctx)
				sleep(ctx, creditInterval)
			}
		}()
	}
	if e.link != nil {
		workers.Add(1)
		go func() {
			defer workers.Done()
			select {
			case <-ready:
				e.pushLoop(ctx)
			case <-ctx.Done():
			}
		}()
	}

	for {
		sleep(ctx, checkEvery)
		if ctx.Err() != nil {
			return nil
		}
		now, err := fileTimes()
		if err != nil {
			return err
		}
		if now != files {
			log.Print("configuration changed, reloading")
			return nil
		}
		if current := cfg.activeAccounts(); !reflect.DeepEqual(current, accounts) {
			log.Printf("accounts are now %s", accountNames(current))
			return nil
		}
	}
}

// engine is the work done with one configuration.
type engine struct {
	daemon    *daemon
	collector *collector
	link      *link // nil when no board is paired
	wake      chan struct{}
}

// pollLoop reads every account once, then one account per interval. A wake-up
// reads them all again.
func (e *engine) pollLoop(ctx context.Context, ready chan struct{}) {
	interval := e.collector.cfg.pollInterval()
	turns := make(turns, len(e.collector.active))
	check := func(i int) { turns.done(i, e.collector.check(ctx, i), time.Now(), interval) }
	everyone := true
	for first := true; ctx.Err() == nil; first = false {
		if everyone {
			for i := range turns {
				check(i)
			}
		} else if i := turns.next(time.Now()); i >= 0 {
			check(i)
		}
		e.daemon.history.add(e.collector.snapshot())
		if first {
			close(ready)
		}
		timer := time.NewTimer(interval)
		select {
		case <-ctx.Done():
		case <-e.wake:
			everyone = true
		case <-timer.C:
			everyone = false
		}
		timer.Stop()
	}
}

func backoff(interval time.Duration, failures int) time.Duration {
	wait := interval
	for i := 0; i < failures && wait < maxBackoff; i++ {
		wait *= 2
	}
	if wait > maxBackoff && interval < maxBackoff {
		return maxBackoff
	}
	return wait
}

func (e *engine) pushLoop(ctx context.Context) {
	var last Snapshot
	var pushed time.Time
	for ctx.Err() == nil {
		s := e.collector.snapshot()
		if !sameReadings(s, last) || time.Since(pushed) >= pushEvery {
			// A failed push waits for the next regular update, so an absent
			// board costs little. The link has already logged the error.
			_ = e.link.push(ctx, s)
			last, pushed = s, time.Now()
		}
		sleep(ctx, checkEvery)
	}
}

// sameReadings ignores when the readings were taken.
func sameReadings(a, b Snapshot) bool {
	if len(a.Accounts) != len(b.Accounts) || !reflect.DeepEqual(a.Credits, b.Credits) {
		return false
	}
	for i := range a.Accounts {
		x, y := a.Accounts[i], b.Accounts[i]
		x.AsOf, y.AsOf = 0, 0
		if !reflect.DeepEqual(x, y) {
			return false
		}
	}
	return true
}

func sleep(ctx context.Context, d time.Duration) {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-timer.C:
	}
}

// fileTimes changes whenever one of the two configuration files does.
func fileTimes() ([2]time.Time, error) {
	var times [2]time.Time
	config, err := configPath()
	if err != nil {
		return times, err
	}
	device, err := devicePath()
	if err != nil {
		return times, err
	}
	for i, path := range []string{config, device} {
		if info, err := os.Stat(path); err == nil {
			times[i] = info.ModTime()
		} else if !os.IsNotExist(err) {
			return times, err
		}
	}
	return times, nil
}
