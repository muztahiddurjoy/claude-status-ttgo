package main

const runKey = `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`

// enableService starts the daemon now and at every login.
func enableService(exe string) error {
	if err := command("reg", "add", runKey, "/v", appName, "/t", "REG_SZ", "/d", `"`+exe+`" run --background`, "/f"); err != nil {
		return err
	}
	return startDetached()
}

func disableService() error {
	if command("reg", "query", runKey, "/v", appName) != nil {
		return nil // not registered
	}
	return command("reg", "delete", runKey, "/v", appName, "/f")
}
