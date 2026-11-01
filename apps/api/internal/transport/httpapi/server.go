// Package httpapi adapts application services to the HTTP contract.
package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"sync/atomic"
)

type ReadinessChecker interface {
	Check(context.Context) error
}

type Options struct {
	// LocalPortOnly permits container traffic; the host port must bind to loopback.
	LocalPortOnly bool
}

type api struct {
	readiness ReadinessChecker
	logger    *slog.Logger
	spec      []byte
	options   Options
	requests  atomic.Uint64
	failures  atomic.Uint64
}

func New(readiness ReadinessChecker, logger *slog.Logger, spec []byte, options Options) http.Handler {
	a := &api{readiness: readiness, logger: logger, spec: spec, options: options}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", a.liveness)
	mux.HandleFunc("GET /readyz", a.ready)
	mux.HandleFunc("GET /openapi.yaml", a.localOnly(a.openapi))
	mux.HandleFunc("GET /swagger/", a.localOnly(a.swagger))
	mux.HandleFunc("GET /metrics", a.localOnly(a.metrics))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		failure(w, r, http.StatusNotFound, "NOT_FOUND", "Endpoint not found")
	})
	return a.observe(mux)
}
