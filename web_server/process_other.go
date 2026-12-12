//go:build !windows

package main

import (
	"errors"
	"os/exec"
)

func hideWindow(*exec.Cmd) {}

func startDetached() error { return errors.New("--background is only for Windows") }
