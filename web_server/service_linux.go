package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// enableService starts the daemon now and at every login.
func enableService(exe string) error {
	base, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	escape := strings.NewReplacer("%", "%%", `\`, `\\`, `"`, `\"`).Replace
	unit := fmt.Sprintf(`[Unit]
Description=Claude usage limits for a TTGO T-Display

[Service]
Environment="PATH=%s"
ExecStart="%s" run
Restart=on-failure
RestartSec=10

[Install]
WantedBy=default.target
`, escape(os.Getenv("PATH")), escape(exe)) // claude, or the node it needs, may be anywhere
	if err := writeFileAtomic(filepath.Join(base, "systemd", "user", "limitd.service"), []byte(unit)); err != nil {
		return err
	}
	for _, args := range [][]string{{"daemon-reload"}, {"enable", appName}, {"restart", appName}} {
		if err := command("systemctl", append([]string{"--user"}, args...)...); err != nil {
			return err
		}
	}
	return nil
}

func disableService() error { return command("systemctl", "--user", "disable", "--now", appName) }
