// Package httpapi adapts application services to the HTTP contract.
package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"sync/atomic"
	"time"
)

type ReadinessChecker interface {
	Check(context.Context) error
}

type Options struct {
	// LocalPortOnly permits container traffic; the host port must bind to loopback.
	LocalPortOnly  bool
	Identity       Identity
	Documents      Documents
	WebOrigin      string
	RequestTimeout time.Duration
	MaxUploadBytes int64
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
	if options.Identity != nil {
		mux.HandleFunc("POST /v1/setup/owner", a.sensitive(a.localOnly(a.setup)))
		mux.HandleFunc("POST /v1/auth/login", a.sensitive(a.login))
		mux.HandleFunc("POST /v1/auth/logout", a.guard(a.logout))
		mux.HandleFunc("POST /v1/auth/refresh", a.guard(a.refresh))
		mux.HandleFunc("GET /v1/me", a.guard(a.me))
		if options.Documents != nil {
			mux.HandleFunc("POST /v1/tasks/{task}/documents", a.guard(a.upload))
			mux.HandleFunc("GET /v1/documents/{document}", a.guard(a.download))
			mux.HandleFunc("GET /v1/consent/ai", a.guard(a.consent))
			mux.HandleFunc("PUT /v1/consent/ai", a.guard(a.consent))
		}
	}
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		failure(w, r, http.StatusNotFound, "NOT_FOUND", "Endpoint not found")
	})
	return a.observe(mux)
}
