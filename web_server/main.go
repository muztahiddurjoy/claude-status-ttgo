// Command limitd reads Claude usage limits and sends them to a TTGO T-Display.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"reflect"
	"sync"
	"syscall"
	"time"
)

// version is the daemon release, also sent as the User-Agent.
const version = "0.1.0"

const help = `limitd shows Claude usage limits on a TTGO T-Display.

Usage:
  limitd pair [--port PATH]  link a board that is plugged in over USB
  limitd run                 read limits and update the board (systemd runs this)
  limitd status              read the limits once and print them as JSON
  limitd statusline          Claude Code status line command, for live updates
  limitd version             print the version
`

const (
	checkEvery = 5 * time.Second  // how soon a changed reading reaches the board
	pushEvery  = 30 * time.Second // regular update, which also tells the board we are alive
)

func main() {
	log.SetFlags(0) // journald adds the time
	cmd := ""
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var err error
	switch cmd {
	case "run":
		err = run(ctx)
	case "pair":
		err = runPair(os.Args[2:])
	case "status":
		err = printStatus(ctx)
	case "statusline":
		err = runStatusline(os.Stdin, os.Stdout)
	case "version":
		fmt.Println(version)
	case "help", "-h", "--help":
		fmt.Print(help)
	default:
		fmt.Fprint(os.Stderr, help)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "limitd:", err)
		os.Exit(1)
	}
}

func setup() (*collector, error) {
	cfg, err := loadConfig()
	if err != nil {
		return nil, err
	}
	claude, err := newClaudeCLI(cfg.ClaudePath)
	if err != nil {
		return nil, err
	}
	return newCollector(cfg, claude), nil
}

func printStatus(ctx context.Context) error {
	c, err := setup()
	if err != nil {
		return err
	}
	c.poll(ctx)
	c.pollCredits(ctx)
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(c.snapshot())
}

func run(ctx context.Context) error {
	c, err := setup()
	if err != nil {
		return err
	}
	dev, err := loadDevice()
	if err != nil {
		return err
	}
	if c.cfg.Listen != "off" {
		srv := &http.Server{Addr: c.cfg.Listen, Handler: handler(c), ReadHeaderTimeout: 5 * time.Second}
		go func() {
			if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
				log.Printf("local endpoint: %v", err)
			}
		}()
		defer srv.Close()
	}
	ready := make(chan struct{}) // closed after the first reading, so the board never gets an empty one
	var once sync.Once
	go every(ctx, c.cfg.pollInterval(), func(ctx context.Context) {
		c.poll(ctx)
		once.Do(func() { close(ready) })
	})
	if len(c.cfg.Credits) > 0 {
		go every(ctx, creditInterval, c.pollCredits)
	}
	if dev == nil {
		log.Print("no board paired, run: limitd pair")
		<-ctx.Done()
		return nil
	}

	<-ready
	l := newLink(*dev)
	var last Snapshot
	var pushed time.Time
	every(ctx, checkEvery, func(ctx context.Context) {
		s := c.snapshot()
		if sameReadings(s, last) && time.Since(pushed) < pushEvery {
			return
		}
		// A failed push waits for the next regular update, so an absent board
		// costs little. The error is already logged.
		_ = l.push(ctx, s)
		last, pushed = s, time.Now()
	})
	return nil
}

// every calls fn now and then at each interval until ctx ends.
func every(ctx context.Context, interval time.Duration, fn func(context.Context)) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		fn(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func sameReadings(a, b Snapshot) bool {
	return reflect.DeepEqual(a.Accounts, b.Accounts) && reflect.DeepEqual(a.Credits, b.Credits)
}

// handler serves the current snapshot for scripts on this machine.
func handler(c *collector) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/status", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(c.snapshot()); err != nil {
			log.Printf("local endpoint: %v", err)
		}
	})
	return mux
}
