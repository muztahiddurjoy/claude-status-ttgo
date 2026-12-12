package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// command runs a system tool and includes what it printed in the error.
func command(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	hideWindow(cmd)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%s: %w: %s", name, err, firstLine(string(out)))
	}
	return nil
}

func daemonRunning() bool { return callDaemon("GET", "/api/state", nil, nil) == nil }

// startService runs the daemon in the background, now and at every login.
func startService() error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	if _, err := newClaudeCLI(cfg.ClaudePath); err != nil { // better said now than in a log
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return err
	}
	if err := callDaemon("GET", "/api/state", nil, nil); errors.Is(err, errOldDaemon) {
		return err
	}
	if err := stopDaemon(); err != nil { // one started by hand would hold the port
		return err
	}
	if err := enableService(exe); err != nil {
		return err
	}
	for i := 0; i < 50; i++ {
		if daemonRunning() {
			return nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	return errors.New("the service started but does not answer, run `limitd run` to see why")
}

// stopService stops the daemon and no longer starts it at login.
func stopService() error {
	if err := disableService(); err != nil {
		return err
	}
	return stopDaemon()
}

// stopDaemon ends a running daemon, however it was started.
func stopDaemon() error {
	if !daemonRunning() {
		return nil
	}
	if err := callDaemon("POST", "/api/stop", nil, nil); err != nil {
		return err
	}
	for i := 0; i < 50; i++ {
		if !daemonRunning() {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return errors.New("the running daemon did not stop")
}
