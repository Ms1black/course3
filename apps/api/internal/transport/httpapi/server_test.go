package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"course3/apps/api/internal/health"
)

type fakeDB struct{ err error }

func (f fakeDB) Ping(context.Context) error { return f.err }
func TestEndpoints(t *testing.T) {
	for _, tc := range []struct {
		name, path, remote string
		dbErr              error
		want               int
	}{
		{"live", "/healthz", "127.0.0.1:1234", nil, 200},
		{"ready", "/readyz", "127.0.0.1:1234", nil, 200},
		{"db down", "/readyz", "127.0.0.1:1234", errors.New("secret db URL"), 503},
		{"live without db", "/healthz", "127.0.0.1:1234", errors.New("offline"), 200},
		{"swagger local", "/swagger/", "127.0.0.1:1234", nil, 200},
		{"swagger remote", "/swagger/", "192.168.1.2:1234", nil, 403},
		{"spec remote", "/openapi.yaml", "192.168.1.2:1234", nil, 403},
		{"prometheus remote", "/metrics/prometheus", "192.168.1.2:1234", nil, 403},
		{"prometheus local", "/metrics/prometheus", "127.0.0.1:1234", nil, 200},
		{"metrics remote", "/metrics", "192.168.1.2:1234", nil, 403},
		{"missing", "/missing", "127.0.0.1:1234", nil, 404},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := New(health.New(fakeDB{tc.dbErr}, time.Second), slog.New(slog.NewTextHandler(io.Discard, nil)), []byte("openapi: 3.0.3"), Options{})
			r := httptest.NewRequest("GET", tc.path, nil)
			r.RemoteAddr = tc.remote
			// Forwarded headers cannot bypass local-only protection.
			r.Header.Set("X-Forwarded-For", "127.0.0.1")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != tc.want {
				t.Fatalf("got %d want %d", w.Code, tc.want)
			}
			if w.Header().Get("X-Request-ID") == "" {
				t.Fatal("missing request id")
			}
			if tc.want >= 400 {
				var e Error
				if err := json.Unmarshal(w.Body.Bytes(), &e); err != nil || e.RequestID == "" || e.Code == "" {
					t.Fatalf("invalid error: %s", w.Body.String())
				}
			}
		})
	}
}

type panicChecker struct{}

func (panicChecker) Check(context.Context) error { panic("secret driver details") }

func TestRecoveryDoesNotExposeSecrets(t *testing.T) {
	var logs strings.Builder
	h := New(panicChecker{}, slog.New(slog.NewTextHandler(&logs, nil)), nil, Options{})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/readyz?token=secret", nil))
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("got %d", w.Code)
	}
	if strings.Contains(w.Body.String()+logs.String(), "secret") {
		t.Fatal("panic or request details leaked")
	}
	var e Error
	if err := json.Unmarshal(w.Body.Bytes(), &e); err != nil || e.RequestID != w.Header().Get("X-Request-ID") || e.Code != "INTERNAL" {
		t.Fatalf("invalid recovery response: %s", w.Body.String())
	}
}

func TestContainerLocalAccess(t *testing.T) {
	h := New(health.New(fakeDB{}, time.Second), slog.New(slog.NewTextHandler(io.Discard, nil)), nil, Options{LocalPortOnly: true})
	r := httptest.NewRequest("GET", "/swagger/", nil)
	r.RemoteAddr = "172.18.0.1:1234"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("container loopback-published access: got %d", w.Code)
	}
}

type waitingDB struct{}

func (waitingDB) Ping(ctx context.Context) error { <-ctx.Done(); return ctx.Err() }
func TestReadinessTimeout(t *testing.T) {
	h := New(health.New(waitingDB{}, time.Millisecond), slog.New(slog.NewTextHandler(io.Discard, nil)), nil, Options{})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/readyz", nil))
	if w.Code != 503 {
		t.Fatalf("got %d", w.Code)
	}
}

func TestErrorAndDurationMetrics(t *testing.T) {
	h := New(health.New(fakeDB{errors.New("unavailable")}, time.Second), slog.New(slog.NewTextHandler(io.Discard, nil)), nil, Options{})
	var w *httptest.ResponseRecorder
	for _, url := range []string{"/missing", "/readyz", "/metrics"} {
		w = httptest.NewRecorder()
		r := httptest.NewRequest("GET", url, nil)
		r.RemoteAddr = "127.0.0.1:1234"
		h.ServeHTTP(w, r)
	}
	var metrics map[string]uint64
	if json.Unmarshal(w.Body.Bytes(), &metrics) != nil || metrics["completed"] != 2 || metrics["server_errors"] != 1 || metrics["client_errors"] != 1 {
		t.Fatal(w.Body.String())
	}
	if _, ok := metrics["duration_us_total"]; !ok {
		t.Fatal("missing duration")
	}
}
