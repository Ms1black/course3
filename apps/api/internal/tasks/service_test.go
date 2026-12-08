package tasks

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

const taskID = "de7518a2-bfac-4a06-b5d8-c0a012a9a6f1"

type memory struct {
	mu sync.Mutex
	t  Task
}

func clone(t Task) Task {
	t.Subtasks = append([]Subtask{}, t.Subtasks...)
	for i := range t.Subtasks {
		t.Subtasks[i].Prerequisites = append([]string{}, t.Subtasks[i].Prerequisites...)
	}
	return t
}
func (m *memory) ChangeArchive(context.Context, string, string, int64, bool) error { panic("unused") }
func (m *memory) Create(_ context.Context, t Task, _ ...time.Time) (Task, error) {
	t.ID = taskID
	t.Version = 1
	m.t = clone(t)
	return t, nil
}
func (m *memory) Get(_ context.Context, owner, id string) (Task, error) {
	if m.t.Owner != owner || m.t.ID != id || m.t.Deleted {
		return Task{}, ErrNotFound
	}
	return clone(m.t), nil
}
func (m *memory) List(_ context.Context, owner string, f Filter) ([]Task, error) {
	return []Task{clone(m.t)}, nil
}
func (m *memory) Parent(_ context.Context, owner, id string) (string, error) {
	if m.t.Owner == owner && !m.t.Deleted {
		for _, s := range m.t.Subtasks {
			if s.ID == id {
				return m.t.ID, nil
			}
		}
	}
	return "", ErrNotFound
}
func (m *memory) Mutate(ctx context.Context, owner, id string, v int64, fn func(*Task) error) (Task, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, e := m.Get(ctx, owner, id)
	if e != nil {
		return t, e
	}
	if t.Version != v {
		return Task{}, ErrConflict
	}
	if e = fn(&t); e != nil {
		return Task{}, e
	}
	t.Version++
	m.t = clone(t)
	return t, nil
}
func ptr[T any](v T) *T { return &v }
func TestLifecycleAndVersions(t *testing.T) {
	ctx := context.Background()
	m := &memory{}
	s := New(m)
	due := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	task, e := s.Create(ctx, "owner", Fields{Title: "  Essay  ", Category: "study", Priority: 3, DueAt: &due})
	if e != nil || task.Title != "Essay" || task.Version != 1 {
		t.Fatal(task, e)
	}
	task, e = s.AddSubtask(ctx, "owner", task.ID, 1, SubtaskInput{Title: "Read", Estimated: 30, Splittable: true})
	if e != nil || task.Version != 2 {
		t.Fatal(e)
	}
	a := task.Subtasks[0].ID
	if _, e = s.Update(ctx, "owner", task.ID, 1, Patch{Title: ptr("stale")}); !errors.Is(e, ErrConflict) {
		t.Fatal(e)
	}
	if _, e = s.Update(ctx, "other", task.ID, 2, Patch{Title: ptr("foreign")}); !errors.Is(e, ErrNotFound) {
		t.Fatal(e)
	}
	if _, e = s.Update(ctx, "owner", task.ID, 2, Patch{Status: ptr("done")}); !errors.Is(e, ErrInvalid) {
		t.Fatal("unfinished task completed", e)
	}
	task, e = s.AddSubtask(ctx, "owner", task.ID, 2, SubtaskInput{Title: "Write", Estimated: 45, Prerequisites: []string{a}})
	if e != nil {
		t.Fatal(e)
	}
	b := task.Subtasks[1].ID
	if _, e = s.UpdateSubtask(ctx, "owner", a, 3, SubtaskPatch{Prerequisites: ptr([]string{b})}); !errors.Is(e, ErrInvalid) {
		t.Fatal("cycle accepted", e)
	}
	if _, e = s.UpdateSubtask(ctx, "owner", b, 3, SubtaskPatch{Status: ptr("active")}); !errors.Is(e, ErrInvalid) {
		t.Fatal("prerequisite ignored", e)
	}
	task, e = s.UpdateSubtask(ctx, "owner", a, 3, SubtaskPatch{Status: ptr("done")})
	if e != nil || task.Subtasks[0].Remaining != 0 {
		t.Fatal(e)
	}
	task, e = s.UpdateSubtask(ctx, "owner", b, 4, SubtaskPatch{Status: ptr("done")})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.UpdateSubtask(ctx, "owner", a, 5, SubtaskPatch{Status: ptr("todo")}); !errors.Is(e, ErrInvalid) {
		t.Fatal("reopened used prerequisite", e)
	}
	task, e = s.Update(ctx, "owner", task.ID, 5, Patch{Status: ptr("done"), DueSet: true})
	if e != nil || task.DueAt != nil {
		t.Fatal(e)
	}
	if _, e = s.AddSubtask(ctx, "owner", task.ID, 6, SubtaskInput{Title: "Late", Estimated: 5}); !errors.Is(e, ErrConflict) {
		t.Fatal(e)
	}
	task, e = s.Update(ctx, "owner", task.ID, 6, Patch{Status: ptr("todo")})
	if e != nil {
		t.Fatal(e)
	}
	task, e = s.DeleteSubtask(ctx, "owner", a, 7)
	if e != nil || len(task.Subtasks) != 1 || len(task.Subtasks[0].Prerequisites) != 0 {
		t.Fatal(task, e)
	}
	if e = s.Delete(ctx, "owner", task.ID, 8); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Get(ctx, "owner", task.ID); !errors.Is(e, ErrNotFound) {
		t.Fatal(e)
	}
}
func TestValidation(t *testing.T) {
	ctx := context.Background()
	s := New(&memory{})
	for _, f := range []Fields{{Title: " "}, {Title: "ok", Priority: 6}, {Title: "bad\x00"}, {Title: "ok", Category: string(make([]byte, 101))}} {
		if _, e := s.Create(ctx, "owner", f); !errors.Is(e, ErrInvalid) {
			t.Fatal(f, e)
		}
	}
	if _, e := s.List(ctx, "owner", Filter{Limit: 101}); !errors.Is(e, ErrInvalid) {
		t.Fatal(e)
	}
	s = New(&memory{})
	task, _ := s.Create(ctx, "owner", Fields{Title: "Valid"})
	for _, in := range []SubtaskInput{{Title: "bad", Estimated: 4}, {Title: "bad", Estimated: 5, Position: -1}, {Title: "bad", Estimated: 5, Prerequisites: []string{taskID}}} {
		if _, e := s.AddSubtask(ctx, "owner", task.ID, 1, in); !errors.Is(e, ErrInvalid) {
			t.Fatal(in, e)
		}
	}
	if _, e := s.Update(ctx, "owner", task.ID, 1, Patch{}); !errors.Is(e, ErrInvalid) {
		t.Fatal(e)
	}
}
func TestConcurrentRevision(t *testing.T) {
	ctx := context.Background()
	s := New(&memory{})
	task, _ := s.Create(ctx, "owner", Fields{Title: "Initial"})
	results := make(chan error, 2)
	var wg sync.WaitGroup
	for _, title := range []string{"first", "second"} {
		wg.Add(1)
		go func(title string) {
			defer wg.Done()
			_, e := s.Update(ctx, "owner", task.ID, 1, Patch{Title: &title})
			results <- e
		}(title)
	}
	wg.Wait()
	close(results)
	ok, conflict := 0, 0
	for e := range results {
		if e == nil {
			ok++
		} else if errors.Is(e, ErrConflict) {
			conflict++
		} else {
			t.Fatal(e)
		}
	}
	if ok != 1 || conflict != 1 {
		t.Fatal(ok, conflict)
	}
}
