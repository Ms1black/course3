package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net"
	"net/http"
	"time"
)

func (a *api) localOnly(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		isLocal := err == nil && net.ParseIP(host).IsLoopback()
		// Never trust forwarded headers for access decisions.
		if !isLocal && !a.options.LocalPortOnly {
			failure(w, r, http.StatusForbidden, "FORBIDDEN", "Local access only")
			return
		}
		next(w, r)
	}
}

type observedResponse struct {
	http.ResponseWriter
	status int
}

func (w *observedResponse) Unwrap() http.ResponseWriter { return w.ResponseWriter }
func (w *observedResponse) WriteHeader(code int) {
	if w.status != 0 {
		return
	}
	if code >= 200 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}
func (w *observedResponse) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(b)
}
func (a *api) observe(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		response := &observedResponse{ResponseWriter: w}
		w = response
		a.requests.Add(1)
		var raw [16]byte
		if _, err := rand.Read(raw[:]); err != nil {
			http.Error(w, "request unavailable", http.StatusServiceUnavailable)
			return
		}
		id := hex.EncodeToString(raw[:])
		w.Header().Set("X-Request-ID", id)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		r = r.WithContext(context.WithValue(r.Context(), requestKey{}, id))
		defer func() {
			if recover() != nil {
				a.failures.Add(1)
				failure(w, r, http.StatusInternalServerError, "INTERNAL", "Internal server error")
			}
			// Do not log URLs, bodies, credentials or driver errors.
			elapsed := time.Since(start)
			a.completed.Add(1)
			a.durationMicros.Add(uint64(elapsed.Microseconds()))
			status := response.status
			if status == 0 {
				status = 200
			}
			if r.URL.Path != "/metrics/prometheus" {
				a.timings.record(elapsed, status)
			}
			switch status / 100 {
			case 4:
				a.clientErrors.Add(1)
			case 5:
				a.serverErrors.Add(1)
			}
			a.logger.Info("http_request", "request_id", id, "duration_ms", elapsed.Milliseconds(), "status", status)
		}()
		next.ServeHTTP(w, r)
	})
}
