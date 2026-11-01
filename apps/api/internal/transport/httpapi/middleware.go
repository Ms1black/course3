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

func (a *api) observe(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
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
			a.logger.Info("http_request", "request_id", id, "duration_ms", time.Since(start).Milliseconds())
		}()
		next.ServeHTTP(w, r)
	})
}
