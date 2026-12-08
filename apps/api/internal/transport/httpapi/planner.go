package httpapi

import (
	a "course3/apps/api/internal/availability"
	"course3/apps/api/internal/planner"
	"errors"
	"net/http"
	"strings"
)

func (api *api) plan(w http.ResponseWriter, r *http.Request, p principal) {
	repo := api.options.Planner
	o := p.session.User.ID
	id := r.PathValue("id")
	var v planner.Revision
	var err error
	switch {
	case r.PathValue("task") != "":
		var input struct {
			Minutes []int `json:"minutes"`
		}
		if err = decode(w, r, &input); err != nil {
			api.businessError(w, r, err)
			return
		}
		var result planner.Result
		result, err = repo.Preview(r.Context(), o, r.PathValue("task"), input.Minutes)
		if err == nil {
			writeJSON(w, 200, map[string]any{"blocks": result.Blocks})
			return
		}
	case r.Method == "GET":
		v, err = repo.Get(r.Context(), o, id)
	case id != "":
		v, err = repo.Approve(r.Context(), o, id)
	default:
		var q planner.Request
		if r.ContentLength != 0 {
			if err = decode(w, r, &q); err != nil {
				api.businessError(w, r, err)
				return
			}
		}
		if strings.HasPrefix(r.URL.Path, "/v1/plans/") && q.Disruption != nil {
			err = planner.ErrInvalid
		} else {
			v, err = repo.Create(r.Context(), o, r.Header.Get("Idempotency-Key"), q)
		}
	}
	switch {
	case err == nil:
		writeJSON(w, 200, v)
	case errors.Is(err, a.ErrMissing):
		failure(w, r, 422, "PREFERENCES_REQUIRED", "Save scheduling preferences first")
	case errors.Is(err, planner.ErrInvalid):
		failure(w, r, 422, "INVALID_INPUT", "Check planning inputs and preferences")
	case errors.Is(err, planner.ErrMissing):
		failure(w, r, 404, "NOT_FOUND", "Plan not found")
	case errors.Is(err, planner.ErrConflict):
		failure(w, r, 409, "VERSION_CONFLICT", "Plan or scheduling constraints changed")
	default:
		api.businessError(w, r, err)
	}
}
