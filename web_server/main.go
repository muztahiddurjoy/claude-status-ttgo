// Command limitd reads Claude usage limits and sends them to a TTGO T-Display.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
)

// version is the release, also sent as the User-Agent. Release builds set it.
var version = "0.3.0-dev"

const help = `limitd shows Claude usage limits on a TTGO T-Display.

Usage:
  limitd                     open the terminal app
  limitd start               run in the background, now and at every login
  limitd stop                stop, and no longer start at login
  limitd pair [--port PORT]  link a board that is plugged in over USB
  limitd status              read the limits once and print them as JSON
  limitd run                 run in this terminal (the background service does this)
  limitd statusline          Claude Code status line command, for instant updates
  limitd version             print the version
`

func main() {
	log.SetFlags(0)
	cmd := "tui"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var err error
	switch cmd {
	case "tui":
		err = runTUI()
	case "run":
		if len(os.Args) > 2 && os.Args[2] == "--background" {
			err = startDetached()
		} else {
			err = run(ctx)
		}
	case "start":
		if err = startService(); err == nil {
			fmt.Println("limitd is running, and starts at every login.")
		}
	case "stop":
		if err = stopService(); err == nil {
			fmt.Println("limitd is stopped, and no longer starts at login.")
		}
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

func printStatus(ctx context.Context) error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	claude, err := newClaudeCLI(cfg.ClaudePath)
	if err != nil {
		return err
	}
	c := newCollector(cfg, cfg.activeAccounts(), claude)
	c.poll(ctx)
	c.pollCredits(ctx)
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(c.snapshot())
}
