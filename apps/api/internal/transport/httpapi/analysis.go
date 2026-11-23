package httpapi

import (
	"course3/apps/api/internal/ai"
	"course3/apps/api/internal/documents"
	"errors"
	"net/http"
)

func (a *api) analyze(w http.ResponseWriter, r *http.Request, p principal) {
	var in struct {
		Document string `json:"document_id"`
	}
	task := r.PathValue("task")
	if e := decode(w, r, &in); e != nil || !documents.ValidID(task) || (in.Document != "" && !documents.ValidID(in.Document)) {
		failure(w, r, 422, "INVALID_INPUT", "Invalid analysis request")
		return
	}
	id, draft, e := a.options.AI.Analyze(r.Context(), p.session.User.ID, task, in.Document)
	switch {
	case e == nil:
		writeJSON(w, 201, map[string]string{"id": id, "status": "review", "draft": draft})
	case errors.Is(e, ai.ErrConsent):
		failure(w, r, 403, "CONSENT_REQUIRED", "AI consent required")
	case errors.Is(e, ai.ErrLimited):
		failure(w, r, 429, "RATE_LIMITED", "AI request limit reached")
	case errors.Is(e, ai.ErrInvalid):
		failure(w, r, 422, "INVALID_SOURCE", "Source must be ready and within the text limit")
	case errors.Is(e, ai.ErrMissing):
		failure(w, r, 404, "NOT_FOUND", "Source not found")
	default:
		failure(w, r, 503, "AI_UNAVAILABLE", "AI unavailable")
	}
}
