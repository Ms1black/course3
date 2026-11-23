package httpapi

import (
	"course3/apps/api/internal/tasks"
	"net/http"
	"strconv"
)

func (a *api) recordWork(w http.ResponseWriter, r *http.Request, p principal) {
	v, e := revision(r)
	if e != nil {
		a.businessError(w, r, e)
		return
	}
	var in struct {
		Subtask  string `json:"subtask_id"`
		Minutes  int    `json:"duration_minutes"`
		Complete bool   `json:"complete"`
		Note     string `json:"context"`
	}
	if e = decode(w, r, &in); e != nil {
		a.businessError(w, r, e)
		return
	}
	result, e := a.options.Work.Record(r.Context(), p.session.User.ID, v, tasks.Work{Subtask: in.Subtask, Minutes: in.Minutes, Complete: in.Complete, Note: in.Note})
	if e != nil {
		a.businessError(w, r, e)
		return
	}
	w.Header().Set("ETag", strconv.Quote(strconv.FormatInt(result.Version, 10)))
	writeJSON(w, 201, map[string]any{"id": result.ID, "task_version": result.Version, "remaining_minutes": result.Remaining, "forecast_minutes": result.Forecast, "status": result.Status})
}
