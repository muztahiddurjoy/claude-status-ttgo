package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const creditInterval = 30 * time.Minute // cost data refreshes every few hours

var (
	apiClient     = &http.Client{Timeout: 20 * time.Second}
	anthropicBase = "https://api.anthropic.com"
	openRouterURL = "https://openrouter.ai/api/v1/credits"
)

// pollCredits refreshes spend and credit. Failures keep the last reading.
func (c *collector) pollCredits(ctx context.Context) {
	for i, p := range c.cfg.Credits {
		credit, err := fetchCredit(ctx, p, time.Now())
		if err != nil {
			log.Printf("credit %q: %v", p.Type, err)
			continue
		}
		c.mu.Lock()
		c.credits[i] = credit
		c.mu.Unlock()
	}
}

func fetchCredit(ctx context.Context, p ProviderConfig, now time.Time) (Credit, error) {
	key, err := readKey(p.KeyFile)
	if err != nil {
		return Credit{}, err
	}
	if p.Type == "openrouter" {
		return fetchOpenRouter(ctx, p, key)
	}
	return fetchAnthropic(ctx, p, key, now)
}

// readKey refuses key files that other users on the machine could read.
func readKey(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if runtime.GOOS != "windows" && info.Mode().Perm()&0o077 != 0 { // Windows has no such bits
		return "", fmt.Errorf("%s is readable by other users, run: chmod 600 %s", path, path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	key := strings.TrimSpace(string(data))
	if key == "" {
		return "", fmt.Errorf("%s is empty", path)
	}
	return key, nil
}

// fetchAnthropic returns this month's Claude API spend. There is no API for the
// prepaid balance, so the configured budget is used as the total.
// https://platform.claude.com/docs/en/manage-claude/usage-cost-analytics-api
func fetchAnthropic(ctx context.Context, p ProviderConfig, key string, now time.Time) (Credit, error) {
	now = now.UTC()
	start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	query := url.Values{"starting_at": {start.Format(time.RFC3339)}}
	var body struct {
		Data []struct {
			Cost struct {
				Amount string `json:"amount"` // cents
			} `json:"cost"`
		} `json:"data"`
	}
	err := getJSON(ctx, anthropicBase+"/v1/organizations/analytics/cost?"+query.Encode(), map[string]string{
		"x-api-key":         key,
		"anthropic-version": "2026-10-21",
		"anthropic-beta":    "analytics-usage-cost-2026-08-24",
	}, &body)
	if err != nil {
		return Credit{}, err
	}
	credit := Credit{Name: nameOr(p.Name, "Claude API"), Total: p.Budget}
	for _, row := range body.Data { // one row without grouping, none without spend
		cents, err := strconv.ParseFloat(row.Cost.Amount, 64)
		if err != nil {
			return Credit{}, fmt.Errorf("cost amount %q: %w", row.Cost.Amount, err)
		}
		credit.Used += cents / 100
	}
	return credit, nil
}

// fetchOpenRouter needs a management key.
// https://openrouter.ai/docs/api/api-reference/credits/get-credits
func fetchOpenRouter(ctx context.Context, p ProviderConfig, key string) (Credit, error) {
	var body struct {
		Data struct {
			Total float64 `json:"total_credits"`
			Used  float64 `json:"total_usage"`
		} `json:"data"`
	}
	err := getJSON(ctx, openRouterURL, map[string]string{"Authorization": "Bearer " + key}, &body)
	if err != nil {
		return Credit{}, err
	}
	return Credit{Name: nameOr(p.Name, "OpenRouter"), Used: body.Data.Used, Total: body.Data.Total}, nil
}

func getJSON(ctx context.Context, rawURL string, headers map[string]string, out interface{}) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "claude-status-ttgo/"+version)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := apiClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d: %.200s", resp.StatusCode, firstLine(string(data)))
	}
	return json.Unmarshal(data, out)
}

func nameOr(name, fallback string) string {
	if name != "" {
		return name
	}
	return fallback
}
