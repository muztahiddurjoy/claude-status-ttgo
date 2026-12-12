package main

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
)

const launchLabel = "io.github.muztahiddurjoy.limitd"

func plistPath() (string, error) {
	home, err := os.UserHomeDir()
	return filepath.Join(home, "Library", "LaunchAgents", launchLabel+".plist"), err
}

func launchDomain() string { return fmt.Sprintf("gui/%d", os.Getuid()) }

// enableService starts the daemon now and at every login.
func enableService(exe string) error {
	path, err := plistPath()
	if err != nil {
		return err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	escape := func(s string) string {
		var b bytes.Buffer
		_ = xml.EscapeText(&b, []byte(s)) // a bytes.Buffer never fails
		return b.String()
	}
	plist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
  <key>Label</key><string>%s</string>
  <key>ProgramArguments</key><array><string>%s</string><string>run</string></array>
  <key>EnvironmentVariables</key><dict><key>PATH</key><string>%s</string></dict>
  <key>RunAtLoad</key><true/>
  <key>KeepAlive</key><dict><key>SuccessfulExit</key><false/></dict>
  <key>StandardErrorPath</key><string>%s</string>
</dict></plist>
`, launchLabel, escape(exe), escape(os.Getenv("PATH")), escape(filepath.Join(home, "Library", "Logs", "limitd.log")))
	if err := writeFileAtomic(path, []byte(plist)); err != nil {
		return err
	}
	_ = command("launchctl", "bootout", launchDomain()+"/"+launchLabel) // fails when not loaded
	return command("launchctl", "bootstrap", launchDomain(), path)
}

func disableService() error {
	path, err := plistPath()
	if err != nil {
		return err
	}
	_ = command("launchctl", "bootout", launchDomain()+"/"+launchLabel) // fails when not loaded
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
