package tasks

import (
	"context"
	"math"
	"sort"
	"strings"
)

type Work struct {
	Subtask  string
	Minutes  int
	Complete bool
	Note     string
}
type WorkResult struct {
	ID                  string
	Version             int64
	Remaining, Forecast int
	Status              string
}
type WorkStore interface {
	Record(context.Context, string, int64, Work) (WorkResult, error)
}
type WorkService struct{ store WorkStore }

func NewWorkService(store WorkStore) *WorkService { return &WorkService{store} }
func (s *WorkService) Record(ctx context.Context, owner string, version int64, w Work) (WorkResult, error) {
	if !uuid.MatchString(w.Subtask) || version < 1 || w.Minutes < 1 || w.Minutes > 1440 || !validText(w.Note, 0, 500) {
		return WorkResult{}, ErrInvalid
	}
	w.Subtask = strings.ToLower(w.Subtask)
	return s.store.Record(ctx, owner, version, w)
}

// ApplyWork keeps completion explicit even when a session exhausts the estimated budget.
func ApplyWork(t *Task, w Work) (Subtask, error) {
	if t.Status == "done" || t.Status == "cancelled" {
		return Subtask{}, ErrConflict
	}
	for i := range t.Subtasks {
		sub := &t.Subtasks[i]
		if sub.ID != w.Subtask {
			continue
		}
		if sub.Status == "done" || sub.Status == "cancelled" {
			return Subtask{}, ErrConflict
		}
		sub.Status = "active"
		sub.Remaining = max(0, sub.Remaining-w.Minutes)
		if w.Complete {
			sub.Status = "done"
			sub.Remaining = 0
		}
		if err := validate(*t); err != nil {
			return Subtask{}, err
		}
		return *sub, nil
	}
	return Subtask{}, ErrNotFound
}

// Forecast uses the median actual/estimated ratio of recently completed subtasks.
func Forecast(remaining int, ratios []float64) int {
	if len(ratios) < 3 {
		return remaining
	}
	ordered := append([]float64(nil), ratios...)
	sort.Float64s(ordered)
	mid := len(ordered) / 2
	median := ordered[mid]
	if len(ordered)%2 == 0 {
		median = (median + ordered[mid-1]) / 2
	}
	factor := 1 + 0.25*(max(0.5, min(2.0, median))-1)
	return int(math.Ceil(float64(remaining) * factor))
}
