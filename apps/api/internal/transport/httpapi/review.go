package httpapi

import (
	"course3/apps/api/internal/ai"
	"course3/apps/api/internal/documents"
	"course3/apps/api/internal/tasks"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
)

func (a *api) review(w http.ResponseWriter, r *http.Request, p principal) {
	id := r.PathValue("analysis")
	task := r.PathValue("task")
	if task != "" {
		id = task
	}
	if !documents.ValidID(id) {
		failure(w, r, 404, "NOT_FOUND", "Analysis not found")
		return
	}
	owner := p.session.User.ID
	store := a.options.Reviews
	var v ai.Review
	var e error
	if task != "" {
		v, e = store.Latest(r.Context(), owner, task)
	} else if r.Method == "GET" {
		v, e = store.Read(r.Context(), owner, id)
	} else {
		version, err := revision(r)
		if err != nil {
			a.businessError(w, r, err)
			return
		}
		if r.Method == "PATCH" {
			var raw json.RawMessage
			if e = decodeLimit(w, r, &raw, 65536); e == nil {
				var proposal ai.Proposal
				proposal, e = ai.ParseProposal(string(raw))
				if e == nil {
					v, e = store.Edit(r.Context(), owner, id, version, proposal)
				}
			}
		} else {
			var body struct {
				TaskVersion int64 `json:"task_version"`
			}
			if e = decode(w, r, &body); e == nil {
				if body.TaskVersion < 1 {
					e = ai.ErrInvalid
				} else {
					v, e = store.Approve(r.Context(), owner, id, version, body.TaskVersion)
				}
			}
		}
	}
	if e != nil {
		switch {
		case errors.Is(e, ai.ErrMissing):
			failure(w, r, 404, "NOT_FOUND", "Analysis not found")
		case errors.Is(e, ai.ErrInvalid):
			failure(w, r, 422, "INVALID_PROPOSAL", "Invalid subtask proposal")
		case errors.Is(e, ai.ErrConflict), errors.Is(e, tasks.ErrConflict):
			failure(w, r, 409, "VERSION_CONFLICT", "Analysis or task changed")
		default:
			a.businessError(w, r, e)
		}
		return
	}
	proposal, invalid := ai.ParseProposal(v.Raw)
	out := map[string]any{"id": v.ID, "task_id": v.Task, "status": v.Status, "version": v.Version, "task_version": v.TaskVersion, "valid": invalid == nil, "draft": v.Raw}
	if invalid == nil {
		out["proposal"] = proposal
	}
	w.Header().Set("ETag", strconv.Quote(strconv.FormatInt(v.Version, 10)))
	writeJSON(w, 200, out)
}
