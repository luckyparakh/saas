package server

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestServer(t *testing.T) {
	up := func(ctx context.Context) error { return nil }
	down := func(ctx context.Context) error { return errors.New("down") }
	tests := []struct {
		name       string
		path       string
		statusCode int
		body       string
		check      Check
	}{
		{name: "alive", path: "/healthz", statusCode: http.StatusOK, body: `{"status":"ok"}`, check: up},
		{name: "ready", path: "/readyz", statusCode: http.StatusOK, body: `{"postgres":"ok"}`, check: up},
		{name: "alive while dependent service failed", path: "/healthz", statusCode: http.StatusOK, body: `{"status":"ok"}`, check: down},
		{name: "not ready while dependent service failed", path: "/readyz", statusCode: http.StatusServiceUnavailable, body: `{"postgres":"down"}`, check: down},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := New(slog.New(slog.DiscardHandler))
			srv.AddCheck("postgres", tt.check)
			rec := httptest.NewRecorder()
			srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tt.path, nil))
			if body := strings.TrimSpace(rec.Body.String()); body != tt.body || rec.Code != tt.statusCode {
				t.Fatalf("got body %s, expected %s, got code %d, expected %d", body, tt.body, rec.Code, tt.statusCode)
			}
		})
	}
}

// TestRunStops starts a real server on a free port, cancels its context, and expects a clean stop.
func TestRunStops(t *testing.T) {
	srv := New(slog.New(slog.DiscardHandler))
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- srv.Run(ctx, "localhost:0", time.Second) }()
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("Run returned %v, want it clean", err)
	}
}
