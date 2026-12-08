package httpapi

import (
	a "course3/apps/api/internal/availability"
	"errors"
	"net/http"
	"time"
)

type prefsDTO struct {
	Zone    string `json:"timezone"`
	Daily   int    `json:"day_max_minutes"`
	Buffer  int    `json:"buffer_minutes"`
	Minimum int    `json:"default_min_block"`
	Version int64  `json:"version"`
}
type weeklyDTO struct {
	Kind  string         `json:"type"`
	Zone  string         `json:"timezone"`
	Days  []time.Weekday `json:"weekdays"`
	Start *int           `json:"start_minute"`
	End   *int           `json:"end_minute"`
}
type blockDTO struct {
	Kind  string    `json:"type"`
	Start time.Time `json:"start_at"`
	End   time.Time `json:"end_at"`
}

func (api *api) availabilityError(w http.ResponseWriter, r *http.Request, e error) {
	switch {
	case errors.Is(e, a.ErrConflict):
		failure(w, r, 409, "VERSION_CONFLICT", "Preferences have changed")
	case errors.Is(e, a.ErrMissing):
		failure(w, r, 404, "NOT_FOUND", "Preferences not configured")
	case errors.Is(e, a.ErrInvalid):
		failure(w, r, 422, "INVALID_INPUT", "Invalid availability")
	default:
		api.businessError(w, r, e)
	}
}
func (api *api) preferences(w http.ResponseWriter, r *http.Request, p principal) {
	s := api.options.Availability
	var value a.Preferences
	var e error
	if r.Method == "PUT" {
		var d prefsDTO
		if e = decode(w, r, &d); e == nil {
			value, e = s.Save(r.Context(), p.session.User.ID, a.Preferences(d))
		}
	} else {
		value, e = s.Preferences(r.Context(), p.session.User.ID)
	}
	if e != nil {
		api.availabilityError(w, r, e)
		return
	}
	writeJSON(w, 200, prefsDTO(value))
}
func weeklyOutput(v a.Weekly) any {
	return struct {
		ID string `json:"id"`
		weeklyDTO
	}{v.ID, weeklyDTO{v.Kind, v.Zone, v.Days, &v.Start, &v.End}}
}
func (api *api) weekly(w http.ResponseWriter, r *http.Request, p principal) {
	s := api.options.Availability
	o := p.session.User.ID
	if r.Method == "POST" {
		var d weeklyDTO
		if e := decode(w, r, &d); e != nil || d.Start == nil || d.End == nil {
			api.availabilityError(w, r, a.ErrInvalid)
			return
		}
		v, e := s.AddRule(r.Context(), o, a.Weekly{Kind: d.Kind, Zone: d.Zone, Days: d.Days, Start: *d.Start, End: *d.End})
		if e != nil {
			api.availabilityError(w, r, e)
			return
		}
		writeJSON(w, 201, weeklyOutput(v))
		return
	}
	vs, e := s.Rules(r.Context(), o)
	if e != nil {
		api.availabilityError(w, r, e)
		return
	}
	out := []any{}
	for _, v := range vs {
		out = append(out, weeklyOutput(v))
	}
	writeJSON(w, 200, out)
}
func blockOutput(v a.Block) any {
	return struct {
		ID string `json:"id"`
		blockDTO
	}{v.ID, blockDTO{v.Kind, v.Start.UTC(), v.End.UTC()}}
}
func (api *api) busy(w http.ResponseWriter, r *http.Request, p principal) {
	s := api.options.Availability
	o := p.session.User.ID
	if r.Method == "POST" {
		var d blockDTO
		if e := decode(w, r, &d); e != nil {
			api.availabilityError(w, r, e)
			return
		}
		v, e := s.AddBlock(r.Context(), o, a.Block{Kind: d.Kind, BusyBlock: a.BusyBlock{Start: d.Start, End: d.End}})
		if e != nil {
			api.availabilityError(w, r, e)
			return
		}
		writeJSON(w, 201, blockOutput(v))
		return
	}
	vs, e := s.Blocks(r.Context(), o)
	if e != nil {
		api.availabilityError(w, r, e)
		return
	}
	out := []any{}
	for _, v := range vs {
		out = append(out, blockOutput(v))
	}
	writeJSON(w, 200, out)
}

func (api *api) removeInterval(w http.ResponseWriter, r *http.Request, p principal) {
	id := r.PathValue("weekly")
	weekly := id != ""
	if !weekly {
		id = r.PathValue("block")
	}
	err := api.options.Availability.RemoveInterval(r.Context(), p.session.User.ID, id, weekly)
	if errors.Is(err, a.ErrMissing) {
		failure(w, r, 404, "NOT_FOUND", "Interval not found")
		return
	}
	if err != nil {
		api.availabilityError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
