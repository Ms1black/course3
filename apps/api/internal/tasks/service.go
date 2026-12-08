// Package tasks owns task aggregates and their revision-checked mutations.
package tasks

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	ErrInvalid  = errors.New("invalid task")
	ErrNotFound = errors.New("task not found")
	ErrConflict = errors.New("task version or state conflict")
)
var uuid = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

type Task struct {
	ID, Owner, Title, Description, Category, Status string
	DueAt                                           *time.Time
	Priority                                        int
	Version                                         int64
	CreatedAt, UpdatedAt                            time.Time
	Deleted                                         bool
	Subtasks                                        []Subtask
}
type Subtask struct {
	ID, Title, Status              string
	Estimated, Remaining, Position int
	Splittable                     bool
	Prerequisites                  []string
}
type Fields struct {
	DailyCount                   int
	Timezone                     string
	Title, Description, Category string
	DueAt                        *time.Time
	Priority                     int
}
type Patch struct {
	Title, Description, Category, Status *string
	Priority                             *int
	DueSet                               bool
	DueAt                                *time.Time
}
type SubtaskInput struct {
	Title         string
	Estimated     int
	Splittable    bool
	Position      int
	Prerequisites []string
}
type SubtaskPatch struct {
	Title, Status                  *string
	Estimated, Remaining, Position *int
	Splittable                     *bool
	Prerequisites                  *[]string
}
type Filter struct {
	Archived         bool
	Status, Category string
	Limit, Offset    int
}

// Mutate loads and locks the owned aggregate, checks version, applies the callback,
// then persists all changes and increments the parent version in one transaction.
type Repository interface {
	ChangeArchive(context.Context, string, string, int64, bool) error
	Create(context.Context, Task, ...time.Time) (Task, error)
	Get(context.Context, string, string) (Task, error)
	List(context.Context, string, Filter) ([]Task, error)
	Parent(context.Context, string, string) (string, error)
	Mutate(context.Context, string, string, int64, func(*Task) error) (Task, error)
}
type Service struct{ repo Repository }

func New(repo Repository) *Service { return &Service{repo} }
func validText(s string, min, max int) bool {
	return utf8.ValidString(s) && !strings.ContainsRune(s, 0) && utf8.RuneCountInString(strings.TrimSpace(s)) >= min && utf8.RuneCountInString(s) <= max
}
func validStatus(s string) bool {
	return s == "todo" || s == "active" || s == "done" || s == "cancelled"
}
func validate(t Task) error {
	if !validText(t.Title, 1, 500) || !validText(t.Description, 0, 10000) || !validText(t.Category, 0, 100) || t.Priority < 0 || t.Priority > 5 || !validStatus(t.Status) {
		return ErrInvalid
	}
	if t.DueAt != nil && (t.DueAt.Year() < 1 || t.DueAt.Year() > 9999) {
		return ErrInvalid
	}
	if len(t.Subtasks) > 200 {
		return ErrInvalid
	}
	nodes := map[string]Subtask{}
	for _, sub := range t.Subtasks {
		if !validText(sub.Title, 1, 500) || !validStatus(sub.Status) || sub.Estimated < 5 || sub.Estimated > 525600 || sub.Remaining < 0 || sub.Remaining > 525600 || sub.Position < 0 || sub.Position > 1000000 || (sub.Status == "done" && sub.Remaining != 0) {
			return ErrInvalid
		}
		if t.Status == "done" && sub.Status != "done" && sub.Status != "cancelled" {
			return ErrInvalid
		}
		nodes[sub.ID] = sub
	}
	colors := map[string]int{}
	var visit func(string) bool
	visit = func(id string) bool {
		if colors[id] == 1 {
			return false
		}
		if colors[id] == 2 {
			return true
		}
		colors[id] = 1
		seen := map[string]bool{}
		for _, pre := range nodes[id].Prerequisites {
			p, ok := nodes[pre]
			if !ok || seen[pre] || pre == id {
				return false
			}
			seen[pre] = true
			if (nodes[id].Status == "active" || nodes[id].Status == "done") && p.Status != "done" {
				return false
			}
			if !visit(pre) {
				return false
			}
		}
		colors[id] = 2
		return true
	}
	for id := range nodes {
		if !visit(id) {
			return ErrInvalid
		}
	}
	return nil
}
func (s *Service) Create(ctx context.Context, owner string, f Fields) (Task, error) {
	t := Task{Owner: owner, Title: strings.TrimSpace(f.Title), Description: f.Description, Category: strings.TrimSpace(f.Category), DueAt: f.DueAt, Priority: f.Priority, Status: "todo", Subtasks: []Subtask{}}
	if e := validate(t); e != nil {
		return Task{}, e
	}
	var repeats []time.Time
	if f.DailyCount != 0 || f.Timezone != "" {
		zone, err := time.LoadLocation(f.Timezone)
		if err != nil || f.Timezone == "" || f.Timezone == "Local" || f.DailyCount < 2 || f.DailyCount > 366 || t.DueAt == nil {
			return Task{}, ErrInvalid
		}
		start := t.DueAt.In(zone)
		for day := 1; day < f.DailyCount; day++ {
			repeats = append(repeats, start.AddDate(0, 0, day))
		}
	}
	return s.repo.Create(ctx, t, repeats...)
}
func (s *Service) Get(ctx context.Context, owner, id string) (Task, error) {
	if !uuid.MatchString(id) {
		return Task{}, ErrNotFound
	}
	return s.repo.Get(ctx, owner, id)
}
func (s *Service) List(ctx context.Context, owner string, f Filter) ([]Task, error) {
	if f.Limit < 1 || f.Limit > 100 || f.Offset < 0 || f.Offset > 1000000 || f.Status != "" && !validStatus(f.Status) || !validText(f.Category, 0, 100) {
		return nil, ErrInvalid
	}
	return s.repo.List(ctx, owner, f)
}
func (s *Service) mutate(ctx context.Context, owner, id string, version int64, fn func(*Task) error) (Task, error) {
	if !uuid.MatchString(id) {
		return Task{}, ErrNotFound
	}
	if version < 1 {
		return Task{}, ErrInvalid
	}
	return s.repo.Mutate(ctx, owner, id, version, func(t *Task) error {
		if e := fn(t); e != nil {
			return e
		}
		return validate(*t)
	})
}
func (s *Service) Update(ctx context.Context, owner, id string, v int64, p Patch) (Task, error) {
	if p.Title == nil && p.Description == nil && p.Category == nil && p.Status == nil && p.Priority == nil && !p.DueSet {
		return Task{}, ErrInvalid
	}
	return s.mutate(ctx, owner, id, v, func(t *Task) error {
		if p.Title != nil {
			t.Title = strings.TrimSpace(*p.Title)
		}
		if p.Description != nil {
			t.Description = *p.Description
		}
		if p.Category != nil {
			t.Category = strings.TrimSpace(*p.Category)
		}
		if p.Status != nil {
			t.Status = *p.Status
		}
		if p.Priority != nil {
			t.Priority = *p.Priority
		}
		if p.DueSet {
			t.DueAt = p.DueAt
		}
		return nil
	})
}

// ChangeArchive restores an archived task or removes an active task from user-visible lists.
func (s *Service) ChangeArchive(ctx context.Context, owner, id string, v int64, restore bool) error {
	if !uuid.MatchString(id) {
		return ErrNotFound
	}
	if v < 1 {
		return ErrInvalid
	}
	return s.repo.ChangeArchive(ctx, owner, id, v, restore)
}
func (s *Service) Delete(ctx context.Context, owner, id string, v int64) error {
	_, e := s.mutate(ctx, owner, id, v, func(t *Task) error { t.Deleted = true; return nil })
	return e
}
func (s *Service) AddSubtask(ctx context.Context, owner, id string, v int64, in SubtaskInput) (Task, error) {
	b := make([]byte, 16)
	if _, e := rand.Read(b); e != nil {
		return Task{}, e
	}
	b[6] = b[6]&15 | 64
	b[8] = b[8]&63 | 128
	subID := fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
	return s.mutate(ctx, owner, id, v, func(t *Task) error {
		if t.Status == "done" || t.Status == "cancelled" {
			return ErrConflict
		}
		t.Subtasks = append(t.Subtasks, Subtask{ID: subID, Title: strings.TrimSpace(in.Title), Status: "todo", Estimated: in.Estimated, Remaining: in.Estimated, Position: in.Position, Splittable: in.Splittable, Prerequisites: canonicalIDs(in.Prerequisites)})
		return nil
	})
}
func (s *Service) Subtask(ctx context.Context, owner, id string) (Task, error) {
	id = strings.ToLower(id)
	if !uuid.MatchString(id) {
		return Task{}, ErrNotFound
	}
	parent, e := s.repo.Parent(ctx, owner, id)
	if e != nil {
		return Task{}, e
	}
	return s.Get(ctx, owner, parent)
}
func (s *Service) UpdateSubtask(ctx context.Context, owner, id string, v int64, p SubtaskPatch) (Task, error) {
	id = strings.ToLower(id)
	if !uuid.MatchString(id) {
		return Task{}, ErrNotFound
	}
	if p.Title == nil && p.Status == nil && p.Estimated == nil && p.Remaining == nil && p.Position == nil && p.Splittable == nil && p.Prerequisites == nil {
		return Task{}, ErrInvalid
	}
	parent, e := s.repo.Parent(ctx, owner, id)
	if e != nil {
		return Task{}, e
	}
	return s.mutate(ctx, owner, parent, v, func(t *Task) error {
		if t.Status == "done" || t.Status == "cancelled" {
			return ErrConflict
		}
		for i := range t.Subtasks {
			a := &t.Subtasks[i]
			if a.ID != id {
				continue
			}
			if p.Title != nil {
				a.Title = strings.TrimSpace(*p.Title)
			}
			if p.Status != nil {
				a.Status = *p.Status
			}
			if p.Estimated != nil {
				a.Estimated = *p.Estimated
			}
			if p.Remaining != nil {
				a.Remaining = *p.Remaining
			}
			if p.Position != nil {
				a.Position = *p.Position
			}
			if p.Splittable != nil {
				a.Splittable = *p.Splittable
			}
			if p.Prerequisites != nil {
				a.Prerequisites = canonicalIDs(*p.Prerequisites)
			}
			if a.Status == "done" {
				a.Remaining = 0
			}
			return nil
		}
		return ErrNotFound
	})
}
func (s *Service) DeleteSubtask(ctx context.Context, owner, id string, v int64) (Task, error) {
	id = strings.ToLower(id)
	if !uuid.MatchString(id) {
		return Task{}, ErrNotFound
	}
	parent, e := s.repo.Parent(ctx, owner, id)
	if e != nil {
		return Task{}, e
	}
	return s.mutate(ctx, owner, parent, v, func(t *Task) error {
		if t.Status == "done" || t.Status == "cancelled" {
			return ErrConflict
		}
		found := false
		for i := range t.Subtasks {
			if t.Subtasks[i].ID == id {
				t.Subtasks = append(t.Subtasks[:i], t.Subtasks[i+1:]...)
				found = true
				break
			}
		}
		if !found {
			return ErrNotFound
		}
		for i := range t.Subtasks {
			deps := []string{}
			for _, pre := range t.Subtasks[i].Prerequisites {
				if pre != id {
					deps = append(deps, pre)
				}
			}
			t.Subtasks[i].Prerequisites = deps
		}
		return nil
	})
}

func canonicalIDs(ids []string) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = strings.ToLower(id)
	}
	return out
}
