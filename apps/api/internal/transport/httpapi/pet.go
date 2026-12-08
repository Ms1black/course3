package httpapi

import (
	"course3/apps/api/internal/pet"
	"errors"
	"net/http"
)

func (a *api) pet(w http.ResponseWriter, r *http.Request, p principal) {
	s := a.options.Pet
	o := p.session.User.ID
	var state pet.State
	var err error
	if r.Method == "GET" {
		state, err = s.Read(r.Context(), o)
	} else {
		var input struct {
			Name    string `json:"name"`
			Action  string `json:"action"`
			Outfit  string `json:"outfit"`
			Version int64  `json:"version"`
		}
		if err = decode(w, r, &input); err == nil {
			if input.Action == "rename" {
				state, err = s.Rename(r.Context(), o, input.Version, input.Name)
			} else {
				state, err = s.Act(r.Context(), o, input.Version, input.Action, input.Outfit)
			}
		}
	}
	switch {
	case err == nil:
		writeJSON(w, 200, state)
	case errors.Is(err, pet.ErrConflict):
		failure(w, r, 409, "VERSION_CONFLICT", "Refresh pet rewards")
	case errors.Is(err, pet.ErrInvalid):
		failure(w, r, 422, "INVALID_INPUT", "Invalid pet action")
	default:
		a.businessError(w, r, err)
	}
}
