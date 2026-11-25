package httpapi

import (
	c "course3/apps/api/internal/calendar"
	"errors"
	"net/http"
)

func (a *api) calendar(w http.ResponseWriter, r *http.Request, p principal) {
	var in struct {
		Revision string     `json:"revision_id"`
		Results  []c.Result `json:"results"`
	}
	if e := decodeLimit(w, r, &in, 1<<20); e != nil {
		a.businessError(w, r, e)
		return
	}
	var e error
	if r.URL.Path == "/v1/calendar-exports" {
		var events []c.Event
		events, e = a.options.Calendar.Manifest(r.Context(), p.session.User.ID, in.Revision)
		if e == nil {
			writeJSON(w, 200, map[string]any{"events": events})
			return
		}
	} else {
		e = a.options.Calendar.Record(r.Context(), p.session.User.ID, in.Revision, in.Results)
		if e == nil {
			w.WriteHeader(204)
			return
		}
	}
	switch {
	case errors.Is(e, c.ErrInvalid):
		failure(w, r, 422, "INVALID_INPUT", "Invalid calendar result")
	case errors.Is(e, c.ErrConflict):
		failure(w, r, 409, "VERSION_CONFLICT", "Refresh approved schedule")
	default:
		a.businessError(w, r, e)
	}
}
