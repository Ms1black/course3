// Package httpapi adapts application services to the HTTP contract.
package httpapi

import (
	"context"
	"course3/apps/api/internal/ai"
	"course3/apps/api/internal/availability"
	"course3/apps/api/internal/calendar"
	"course3/apps/api/internal/documents"
	"course3/apps/api/internal/pet"
	"course3/apps/api/internal/planner"
	"course3/apps/api/internal/tasks"
	"log/slog"
	"net/http"
	"sync/atomic"
	"time"
)

type ReadinessChecker interface {
	Check(context.Context) error
}

type Options struct {
	Pet          *pet.Service
	Calendar     calendar.Store
	Reviews      ai.Reviews
	AI           *ai.Service
	Text         *documents.TextService
	Work         *tasks.WorkService
	Planner      planner.Store
	Availability *availability.Service
	// LocalPortOnly permits container traffic; the host port must bind to loopback.
	LocalPortOnly  bool
	Identity       Identity
	Documents      Documents
	Tasks          Tasks
	WebOrigin      string
	RequestTimeout time.Duration
	MaxUploadBytes int64
}

type api struct {
	readiness                                             ReadinessChecker
	logger                                                *slog.Logger
	spec                                                  []byte
	options                                               Options
	requests                                              atomic.Uint64
	failures                                              atomic.Uint64
	timings                                               requestHistogram
	clientErrors, serverErrors, completed, durationMicros atomic.Uint64
}

func New(readiness ReadinessChecker, logger *slog.Logger, spec []byte, options Options) http.Handler {
	a := &api{readiness: readiness, logger: logger, spec: spec, options: options}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", a.liveness)
	mux.HandleFunc("GET /readyz", a.ready)
	mux.HandleFunc("GET /openapi.yaml", a.localOnly(a.openapi))
	mux.HandleFunc("GET /swagger/", a.localOnly(a.swagger))
	mux.HandleFunc("GET /metrics/prometheus", a.localOnly(a.prometheusMetrics))
	mux.HandleFunc("GET /metrics", a.localOnly(a.metrics))
	if options.Identity != nil {
		if options.Reviews != nil {
			mux.HandleFunc("GET /v1/tasks/{task}/analyses/latest", a.guard(a.review))
			mux.HandleFunc("GET /v1/analyses/{analysis}", a.guard(a.review))
			mux.HandleFunc("PATCH /v1/analyses/{analysis}", a.guard(a.review))
			mux.HandleFunc("POST /v1/analyses/{analysis}/approve", a.guard(a.review))
		}
		if options.AI != nil {
			mux.HandleFunc("POST /v1/tasks/{task}/analyses", a.guard(a.analyze))
		}
		if options.Pet != nil {
			mux.HandleFunc("GET /v1/pet", a.guard(a.pet))
			mux.HandleFunc("POST /v1/pet/actions", a.guard(a.pet))
		}
		if options.Work != nil {
			mux.HandleFunc("POST /v1/work-logs", a.guard(a.recordWork))
		}
		if options.Calendar != nil {
			mux.HandleFunc("POST /v1/calendar-exports", a.guard(a.calendar))
			mux.HandleFunc("POST /v1/calendar-sync-results", a.guard(a.calendar))
		}
		if options.Planner != nil {
			mux.HandleFunc("POST /v1/tasks/{task}/schedule-preview", a.guard(a.plan))
			for _, route := range []string{"POST /v1/plans/proposals", "GET /v1/plans/proposals/{id}", "POST /v1/plans/proposals/{id}/approve", "GET /v1/plans/current", "POST /v1/replans/proposals", "POST /v1/replans/proposals/{id}/approve"} {
				mux.HandleFunc(route, a.guard(a.plan))
			}
		}
		if options.Availability != nil {
			mux.HandleFunc("GET /v1/preferences", a.guard(a.preferences))
			mux.HandleFunc("PUT /v1/preferences", a.guard(a.preferences))
			mux.HandleFunc("DELETE /v1/availability-rules/{weekly}", a.guard(a.removeInterval))
			mux.HandleFunc("DELETE /v1/busy-blocks/{block}", a.guard(a.removeInterval))
			mux.HandleFunc("GET /v1/availability-rules", a.guard(a.weekly))
			mux.HandleFunc("POST /v1/availability-rules", a.guard(a.weekly))
			mux.HandleFunc("GET /v1/busy-blocks", a.guard(a.busy))
			mux.HandleFunc("POST /v1/busy-blocks", a.guard(a.busy))
		}

		mux.HandleFunc("POST /v1/setup/owner", a.sensitive(a.localOnly(a.setup)))
		mux.HandleFunc("POST /v1/auth/login", a.sensitive(a.login))
		mux.HandleFunc("POST /v1/auth/logout", a.guard(a.logout))
		mux.HandleFunc("POST /v1/auth/refresh", a.guard(a.refresh))
		mux.HandleFunc("POST /v1/users", a.guard(a.createMember))
		mux.HandleFunc("GET /v1/me", a.guard(a.me))
		if options.Tasks != nil {
			mux.HandleFunc("POST /v1/tasks", a.guard(a.createTask))
			mux.HandleFunc("GET /v1/tasks/archived", a.guard(a.listTasks))
			mux.HandleFunc("GET /v1/tasks", a.guard(a.listTasks))
			mux.HandleFunc("GET /v1/tasks/{task}", a.guard(a.getTask))
			mux.HandleFunc("PATCH /v1/tasks/{task}", a.guard(a.updateTask))
			mux.HandleFunc("DELETE /v1/tasks/{task}", a.guard(a.deleteTask))
			mux.HandleFunc("POST /v1/tasks/{task}/discard", a.guard(a.discardTask))
			mux.HandleFunc("POST /v1/tasks/{task}/restore", a.guard(a.restoreTask))
			mux.HandleFunc("POST /v1/tasks/{task}/subtasks", a.guard(a.addSubtask))
			mux.HandleFunc("GET /v1/tasks/{task}/subtasks", a.guard(a.listSubtasks))
			mux.HandleFunc("GET /v1/subtasks/{subtask}", a.guard(a.getSubtask))
			mux.HandleFunc("PATCH /v1/subtasks/{subtask}", a.guard(a.updateSubtask))
			mux.HandleFunc("DELETE /v1/subtasks/{subtask}", a.guard(a.deleteSubtask))
		}
		if options.Text != nil {
			mux.HandleFunc("POST /v1/documents/{document}/parse", a.guard(a.parsePDF))
		}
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
