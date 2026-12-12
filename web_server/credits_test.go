package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func keyFile(t *testing.T, mode os.FileMode) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "key")
	if err := os.WriteFile(path, []byte("secret\n"), mode); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestFetchAnthropic(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != "secret" || r.URL.Query().Get("starting_at") != "2026-12-01T00:00:00Z" {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		w.Write([]byte(`{"data":[{"cost":{"currency":"USD","amount":"1250.500000"}}],"has_more":false}`))
	}))
	defer srv.Close()
	defer func(old string) { anthropicBase = old }(anthropicBase)
	anthropicBase = srv.URL

	p := ProviderConfig{Type: "anthropic", KeyFile: keyFile(t, 0o600), Budget: 50}
	got, err := fetchCredit(context.Background(), p, time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC))
	if err != nil || got != (Credit{"Claude API", 12.505, 50}) {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestFetchOpenRouter(t *testing.T) {
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		w.Write([]byte(`{"data":{"total_credits":100.5,"total_usage":25.75}}`))
	}))
	defer srv.Close()
	defer func(old string) { openRouterURL = old }(openRouterURL)
	openRouterURL = srv.URL

	p := ProviderConfig{Type: "openrouter", Name: "OR", KeyFile: keyFile(t, 0o600)}
	got, err := fetchCredit(context.Background(), p, time.Now())
	if err != nil || got != (Credit{"OR", 25.75, 100.5}) {
		t.Errorf("got %+v, %v", got, err)
	}
	status = http.StatusUnauthorized
	if _, err := fetchCredit(context.Background(), p, time.Now()); err == nil || strings.Contains(err.Error(), "secret") {
		t.Errorf("want an error without the key, got %v", err)
	}
}

func TestReadKeyRejectsSharedFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no such permission bits")
	}
	if _, err := readKey(keyFile(t, 0o644)); err == nil {
		t.Error("want an error for a world-readable key")
	}
}
