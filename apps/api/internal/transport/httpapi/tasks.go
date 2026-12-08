package httpapi

import (
	"bytes"
	"context"
	"course3/apps/api/internal/tasks"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type Tasks interface {
	ChangeArchive(context.Context, string, string, int64, bool) error
	Create(context.Context, string, tasks.Fields) (tasks.Task, error)
	List(context.Context, string, tasks.Filter) ([]tasks.Task, error)
	Get(context.Context, string, string) (tasks.Task, error)
	Update(context.Context, string, string, int64, tasks.Patch) (tasks.Task, error)
	Delete(context.Context, string, string, int64) error
	AddSubtask(context.Context, string, string, int64, tasks.SubtaskInput) (tasks.Task, error)
	Subtask(context.Context, string, string) (tasks.Task, error)
	UpdateSubtask(context.Context, string, string, int64, tasks.SubtaskPatch) (tasks.Task, error)
	DeleteSubtask(context.Context, string, string, int64) (tasks.Task, error)
}

// A present JSON null is invalid for ordinary fields; due_at alone is nullable.
type field[T any] struct {
	value   T
	present bool
}

func (f *field[T]) UnmarshalJSON(b []byte) error {
	if bytes.Equal(bytes.TrimSpace(b), []byte("null")) {
		return tasks.ErrInvalid
	}
	f.present = true
	return json.Unmarshal(b, &f.value)
}
func (f field[T]) ptr() *T {
	if !f.present {
		return nil
	}
	return &f.value
}

type taskInput struct {
	Title       field[string]   `json:"title"`
	Description field[string]   `json:"description"`
	Category    field[string]   `json:"category"`
	Priority    field[int]      `json:"priority"`
	DueAt       json.RawMessage `json:"due_at"`
}
type taskPatchInput struct {
	taskInput
	Status field[string] `json:"status"`
}

func due(raw json.RawMessage) (*time.Time, bool, error) {
	if raw == nil {
		return nil, false, nil
	}
	var t *time.Time
	if e := json.Unmarshal(raw, &t); e != nil {
		return nil, true, tasks.ErrInvalid
	}
	if t != nil {
		utc := t.UTC()
		t = &utc
	}
	return t, true, nil
}

type subtaskInput struct {
	Title         field[string]   `json:"title"`
	Estimated     field[int]      `json:"estimated_minutes"`
	Splittable    field[bool]     `json:"splittable"`
	Position      field[int]      `json:"position"`
	Prerequisites field[[]string] `json:"prerequisite_ids"`
}
type subtaskPatchInput struct {
	subtaskInput
	Status    field[string] `json:"status"`
	Remaining field[int]    `json:"remaining_minutes"`
}
type subtaskDTO struct {
	ID            string   `json:"id"`
	Title         string   `json:"title"`
	Status        string   `json:"status"`
	Estimated     int      `json:"estimated_minutes"`
	Remaining     int      `json:"remaining_minutes"`
	Position      int      `json:"position"`
	Splittable    bool     `json:"splittable"`
	Prerequisites []string `json:"prerequisite_ids"`
}
type taskDTO struct {
	ID          string        `json:"id"`
	Title       string        `json:"title"`
	Description string        `json:"description"`
	Category    string        `json:"category"`
	Status      string        `json:"status"`
	Priority    int           `json:"priority"`
	DueAt       *time.Time    `json:"due_at"`
	Version     int64         `json:"version"`
	CreatedAt   time.Time     `json:"created_at"`
	UpdatedAt   time.Time     `json:"updated_at"`
	Subtasks    *[]subtaskDTO `json:"subtasks,omitempty"`
}

func subDTO(s tasks.Subtask) subtaskDTO {
	deps := s.Prerequisites
	if deps == nil {
		deps = []string{}
	}
	return subtaskDTO{s.ID, s.Title, s.Status, s.Estimated, s.Remaining, s.Position, s.Splittable, deps}
}
func taskResponse(t tasks.Task, detail bool) taskDTO {
	out := taskDTO{ID: t.ID, Title: t.Title, Description: t.Description, Category: t.Category, Status: t.Status, Priority: t.Priority, DueAt: t.DueAt, Version: t.Version, CreatedAt: t.CreatedAt.UTC(), UpdatedAt: t.UpdatedAt.UTC()}
	if out.DueAt != nil {
		utc := out.DueAt.UTC()
		out.DueAt = &utc
	}
	if detail {
		subs := []subtaskDTO{}
		for _, s := range t.Subtasks {
			subs = append(subs, subDTO(s))
		}
		out.Subtasks = &subs
	}
	return out
}
func revision(r *http.Request) (int64, error) {
	v := r.Header.Get("If-Match")
	if len(v) < 3 || v[0] != '"' || v[len(v)-1] != '"' {
		return 0, tasks.ErrInvalid
	}
	v = v[1 : len(v)-1]
	for _, c := range v {
		if c < '0' || c > '9' {
			return 0, tasks.ErrInvalid
		}
	}
	n, e := strconv.ParseInt(v, 10, 64)
	if e != nil || n < 1 {
		return 0, tasks.ErrInvalid
	}
	return n, nil
}
func (a *api) taskResult(w http.ResponseWriter, r *http.Request, t tasks.Task, e error, status int) {
	if e != nil {
		a.businessError(w, r, e)
		return
	}
	w.Header().Set("ETag", strconv.Quote(strconv.FormatInt(t.Version, 10)))
	writeJSON(w, status, taskResponse(t, true))
}
func (a *api) createTask(w http.ResponseWriter, r *http.Request, p principal) {
	var in struct {
		taskInput
		DailyCount int    `json:"daily_count"`
		Timezone   string `json:"timezone"`
	}
	if e := decodeLimit(w, r, &in, 65536); e != nil {
		a.businessError(w, r, e)
		return
	}
	d, _, e := due(in.DueAt)
	if e != nil {
		a.businessError(w, r, e)
		return
	}
	t, e := a.options.Tasks.Create(r.Context(), p.session.User.ID, tasks.Fields{Title: in.Title.value, Description: in.Description.value, Category: in.Category.value, Priority: in.Priority.value, DueAt: d, DailyCount: in.DailyCount, Timezone: in.Timezone})
	if e == nil {
		w.Header().Set("Location", "/v1/tasks/"+t.ID)
	}
	a.taskResult(w, r, t, e, 201)
}
func (a *api) listTasks(w http.ResponseWriter, r *http.Request, p principal) {
	q := r.URL.Query()
	for key, values := range q {
		if len(values) != 1 || (key != "limit" && key != "offset" && key != "status" && key != "category") {
			a.businessError(w, r, tasks.ErrInvalid)
			return
		}
	}
	f := tasks.Filter{Archived: r.URL.Path == "/v1/tasks/archived", Limit: 50, Status: q.Get("status"), Category: q.Get("category")}
	var e error
	if q.Has("limit") {
		f.Limit, e = strconv.Atoi(q.Get("limit"))
		if e != nil {
			a.businessError(w, r, tasks.ErrInvalid)
			return
		}
	}
	if q.Has("offset") {
		f.Offset, e = strconv.Atoi(q.Get("offset"))
		if e != nil {
			a.businessError(w, r, tasks.ErrInvalid)
			return
		}
	}
	all, e := a.options.Tasks.List(r.Context(), p.session.User.ID, f)
	if e != nil {
		a.businessError(w, r, e)
		return
	}
	items := []taskDTO{}
	for _, t := range all {
		items = append(items, taskResponse(t, false))
	}
	writeJSON(w, 200, map[string]any{"items": items, "limit": f.Limit, "offset": f.Offset})
}
func (a *api) getTask(w http.ResponseWriter, r *http.Request, p principal) {
	t, e := a.options.Tasks.Get(r.Context(), p.session.User.ID, r.PathValue("task"))
	a.taskResult(w, r, t, e, 200)
}
func (a *api) updateTask(w http.ResponseWriter, r *http.Request, p principal) {
	v, e := revision(r)
	if e != nil {
		a.businessError(w, r, e)
		return
	}
	var in taskPatchInput
	if e = decodeLimit(w, r, &in, 65536); e != nil {
		a.businessError(w, r, e)
		return
	}
	d, set, e := due(in.DueAt)
	if e != nil {
		a.businessError(w, r, e)
		return
	}
	t, e := a.options.Tasks.Update(r.Context(), p.session.User.ID, r.PathValue("task"), v, tasks.Patch{Title: in.Title.ptr(), Description: in.Description.ptr(), Category: in.Category.ptr(), Priority: in.Priority.ptr(), Status: in.Status.ptr(), DueAt: d, DueSet: set})
	a.taskResult(w, r, t, e, 200)
}
func (a *api) deleteTask(w http.ResponseWriter, r *http.Request, p principal) {
	v, e := revision(r)
	if e == nil {
		e = a.options.Tasks.Delete(r.Context(), p.session.User.ID, r.PathValue("task"), v)
	}
	if e != nil {
		a.businessError(w, r, e)
		return
	}
	w.WriteHeader(204)
}
func (a *api) addSubtask(w http.ResponseWriter, r *http.Request, p principal) {
	v, e := revision(r)
	if e != nil {
		a.businessError(w, r, e)
		return
	}
	var in subtaskInput
	if e = decodeLimit(w, r, &in, 65536); e != nil {
		a.businessError(w, r, e)
		return
	}
	split := true
	if in.Splittable.present {
		split = in.Splittable.value
	}
	t, e := a.options.Tasks.AddSubtask(r.Context(), p.session.User.ID, r.PathValue("task"), v, tasks.SubtaskInput{Title: in.Title.value, Estimated: in.Estimated.value, Splittable: split, Position: in.Position.value, Prerequisites: in.Prerequisites.value})
	a.taskResult(w, r, t, e, 201)
}
func (a *api) listSubtasks(w http.ResponseWriter, r *http.Request, p principal) {
	t, e := a.options.Tasks.Get(r.Context(), p.session.User.ID, r.PathValue("task"))
	if e != nil {
		a.businessError(w, r, e)
		return
	}
	out := taskResponse(t, true)
	w.Header().Set("ETag", strconv.Quote(strconv.FormatInt(t.Version, 10)))
	writeJSON(w, 200, map[string]any{"items": out.Subtasks, "task_id": t.ID, "task_version": t.Version})
}
func (a *api) getSubtask(w http.ResponseWriter, r *http.Request, p principal) {
	id := r.PathValue("subtask")
	t, e := a.options.Tasks.Subtask(r.Context(), p.session.User.ID, id)
	if e != nil {
		a.businessError(w, r, e)
		return
	}
	for _, s := range t.Subtasks {
		if strings.EqualFold(s.ID, id) {
			w.Header().Set("ETag", strconv.Quote(strconv.FormatInt(t.Version, 10)))
			writeJSON(w, 200, map[string]any{"subtask": subDTO(s), "task_id": t.ID, "task_version": t.Version})
			return
		}
	}
	a.businessError(w, r, tasks.ErrNotFound)
}
func (a *api) updateSubtask(w http.ResponseWriter, r *http.Request, p principal) {
	v, e := revision(r)
	if e != nil {
		a.businessError(w, r, e)
		return
	}
	var in subtaskPatchInput
	if e = decodeLimit(w, r, &in, 65536); e != nil {
		a.businessError(w, r, e)
		return
	}
	t, e := a.options.Tasks.UpdateSubtask(r.Context(), p.session.User.ID, r.PathValue("subtask"), v, tasks.SubtaskPatch{Title: in.Title.ptr(), Status: in.Status.ptr(), Estimated: in.Estimated.ptr(), Remaining: in.Remaining.ptr(), Position: in.Position.ptr(), Splittable: in.Splittable.ptr(), Prerequisites: in.Prerequisites.ptr()})
	a.taskResult(w, r, t, e, 200)
}
func (a *api) deleteSubtask(w http.ResponseWriter, r *http.Request, p principal) {
	v, e := revision(r)
	if e != nil {
		a.businessError(w, r, e)
		return
	}
	t, e := a.options.Tasks.DeleteSubtask(r.Context(), p.session.User.ID, r.PathValue("subtask"), v)
	a.taskResult(w, r, t, e, 200)
}

func (a *api) restoreTask(w http.ResponseWriter, r *http.Request, p principal) {
	v, e := revision(r)
	if e == nil {
		e = a.options.Tasks.ChangeArchive(r.Context(), p.session.User.ID, r.PathValue("task"), v, true)
	}
	if e != nil {
		a.businessError(w, r, e)
		return
	}
	w.WriteHeader(204)
}

func (a *api) discardTask(w http.ResponseWriter, r *http.Request, p principal) {
	v, e := revision(r)
	if e == nil {
		e = a.options.Tasks.ChangeArchive(r.Context(), p.session.User.ID, r.PathValue("task"), v, false)
	}
	if e != nil {
		a.businessError(w, r, e)
		return
	}
	w.WriteHeader(204)
}
