package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// claudeCLI runs the Claude Code binary. limitd never reads the login token;
// the CLI does its own authentication.
type claudeCLI struct {
	path    string
	workDir string // an empty folder, so no project settings apply
}

func newClaudeCLI(path string) (*claudeCLI, error) {
	if path == "" {
		path = findClaude()
	}
	if path == "" {
		return nil, errors.New("claude not found: install Claude Code or set claude_path in config.json")
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(cache, appName, "cwd")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	return &claudeCLI{path: path, workDir: dir}, nil
}

// findClaude also looks in the usual folders, because background services often
// start with a short PATH.
func findClaude() string {
	if p, err := exec.LookPath("claude"); err == nil {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	candidates := []string{
		filepath.Join(home, ".local", "bin", "claude"),
		filepath.Join(home, ".claude", "local", "claude"),
		"/opt/homebrew/bin/claude",
		"/usr/local/bin/claude",
	}
	if runtime.GOOS == "windows" {
		candidates = []string{
			filepath.Join(home, ".local", "bin", "claude.exe"),
			filepath.Join(os.Getenv("APPDATA"), "npm", "claude.cmd"),
		}
	}
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

// accountEnv is the environment for one account. Each of the variables left out
// would make the CLI answer for something else: an API key, or whichever account
// the terminal that started limitd was set to.
func accountEnv(configDir string) []string {
	var env []string
next:
	for _, kv := range os.Environ() {
		for _, name := range []string{"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN", "CLAUDE_CONFIG_DIR"} {
			if strings.HasPrefix(kv, name+"=") {
				continue next
			}
		}
		env = append(env, kv)
	}
	if configDir != "" {
		env = append(env, "CLAUDE_CONFIG_DIR="+configDir)
	}
	return env
}

func (c *claudeCLI) run(ctx context.Context, configDir string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, c.path, args...)
	cmd.Dir = c.workDir
	hideWindow(cmd)
	cmd.Env = accountEnv(configDir)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("claude %s: %w: %s", args[0], err, firstLine(stderr.String()+string(out)))
	}
	return out, nil
}

// usage reads the limits. /usage is a local command: no model call, no cost.
// The flags skip plugins, hooks and MCP servers, which keeps it quick and small.
func (c *claudeCLI) usage(ctx context.Context, configDir string) ([]Limit, error) {
	out, err := c.run(ctx, configDir, "-p", "/usage",
		"--no-session-persistence", "--strict-mcp-config", "--setting-sources", "local")
	if err != nil {
		return nil, err
	}
	return parseUsage(string(out), time.Now())
}

// plan returns the subscription name, such as "Pro", or "" when unknown.
func (c *claudeCLI) plan(ctx context.Context, configDir string) (string, error) {
	out, err := c.run(ctx, configDir, "auth", "status")
	if err != nil {
		return "", err
	}
	var status struct {
		SubscriptionType string `json:"subscriptionType"`
	}
	if err := json.Unmarshal(out, &status); err != nil {
		return "", fmt.Errorf("claude auth status: %w", err)
	}
	if s := status.SubscriptionType; s != "" {
		return strings.ToUpper(s[:1]) + s[1:], nil
	}
	return "", nil
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return s
}
