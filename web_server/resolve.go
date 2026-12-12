package main

import (
	"context"
	"net"
	"os/exec"
	"runtime"
	"strings"
)

// resolveHost finds the board on the network. Go's own resolver does not speak
// mDNS on Linux, so ".local" names go through the system there.
func resolveHost(ctx context.Context, host string) (string, error) {
	if net.ParseIP(host) != nil {
		return host, nil
	}
	if runtime.GOOS == "linux" && strings.HasSuffix(host, ".local") {
		if out, err := exec.CommandContext(ctx, "getent", "ahostsv4", host).Output(); err == nil {
			if fields := strings.Fields(string(out)); len(fields) > 0 {
				return fields[0], nil
			}
		}
	}
	addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return "", err
	}
	for _, a := range addrs {
		if v4 := a.IP.To4(); v4 != nil {
			return v4.String(), nil
		}
	}
	return "", &net.DNSError{Err: "no IPv4 address", Name: host}
}
