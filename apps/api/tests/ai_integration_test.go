package tests

import (
	"context"
	"course3/apps/api/internal/ai"
	pg "course3/apps/api/internal/ai/postgres"
	"errors"
	"testing"
	"time"
)

type draftProvider struct{ calls int }

func (f *draftProvider) Generate(_ context.Context, source string, consent func() error) (string, error) {
	if e := consent(); e != nil {
		return "", e
	}
	f.calls++
	return source, nil
}
func TestAIAnalysisStorage(t *testing.T) {
	db := database(t)
	ctx := context.Background()
	var owner, task string
	if e := db.QueryRow(ctx, "INSERT INTO users(email,password_hash) VALUES('analysis@example.test','fixture') RETURNING id::text").Scan(&owner); e != nil {
		t.Fatal(e)
	}
	if e := db.QueryRow(ctx, "INSERT INTO tasks(user_id,title) VALUES($1,'Read chapter') RETURNING id::text", owner).Scan(&task); e != nil {
		t.Fatal(e)
	}
	provider := &draftProvider{}
	s := ai.New(pg.New(db), provider, "fixture")
	if _, _, e := s.Analyze(ctx, owner, task, ""); !errors.Is(e, ai.ErrConsent) || provider.calls != 0 {
		t.Fatal("consent bypass")
	}
	if _, e := db.Exec(ctx, "INSERT INTO ai_consents(user_id,granted_at) VALUES($1,$2)", owner, time.Now()); e != nil {
		t.Fatal(e)
	}
	id, draft, e := s.Analyze(ctx, owner, task, "")
	if e != nil || draft != "Read chapter" || id == "" {
		t.Fatal(e)
	}
	var status string
	if e = db.QueryRow(ctx, "SELECT status FROM ai_analyses WHERE id=$1 AND user_id=$2", id, owner).Scan(&status); e != nil || status != "review" {
		t.Fatal(status, e)
	}

	repo := pg.New(db)
	if _, e = repo.Approve(ctx, owner, id, 1, 1); !errors.Is(e, ai.ErrInvalid) {
		t.Fatal("invalid draft approved", e)
	}
	if _, e = repo.Read(ctx, task, id); !errors.Is(e, ai.ErrMissing) {
		t.Fatal("foreign review visible", e)
	}
	proposal := ai.Proposal{Subtasks: []ai.Suggestion{{Title: "Read with notes", Minutes: 35}}}
	edited, e := repo.Edit(ctx, owner, id, 1, proposal)
	if e != nil || edited.Version != 2 {
		t.Fatal(edited, e)
	}
	reread, e := repo.Read(ctx, owner, id)
	if e != nil || reread.Raw != edited.Raw {
		t.Fatal("edit lost", e)
	}
	if _, e = repo.Approve(ctx, owner, id, 1, 1); !errors.Is(e, ai.ErrConflict) {
		t.Fatal("stale analysis", e)
	}
	if _, e = repo.Approve(ctx, owner, id, 2, 2); !errors.Is(e, ai.ErrConflict) {
		t.Fatal("stale task", e)
	}
	approved, e := repo.Approve(ctx, owner, id, 2, 1)
	if e != nil || approved.Status != "approved" || approved.TaskVersion != 2 {
		t.Fatal(approved, e)
	}
	if _, e = repo.Approve(ctx, owner, id, 3, 2); !errors.Is(e, ai.ErrConflict) {
		t.Fatal("duplicate approval", e)
	}
	var count int
	if e = db.QueryRow(ctx, "SELECT count(*) FROM subtasks WHERE task_id=$1 AND user_id=$2 AND title='Read with notes' AND estimated_minutes=35", task, owner).Scan(&count); e != nil || count != 1 {
		t.Fatal(count, e)
	}
}
