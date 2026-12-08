package tests

import (
	"context"
	"course3/apps/api/internal/ai"
	pg "course3/apps/api/internal/ai/postgres"
	trainingpg "course3/apps/api/internal/training/postgres"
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
	original := `{"subtasks":[{"title":"First","estimated_minutes":20},{"title":"Second","estimated_minutes":15}]}`
	tracked, err := repo.Save(ctx, owner, task, "fixture", original, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	idx := 1
	revision, err := repo.Edit(ctx, owner, tracked, 1, ai.Proposal{Subtasks: []ai.Suggestion{{OriginalIndex: &idx, Title: "Second revised", Minutes: 25}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = repo.Approve(ctx, owner, tracked, revision.Version, revision.TaskVersion); err != nil {
		t.Fatal(err)
	}
	var sub string
	if err = db.QueryRow(ctx, `SELECT subtask_id::text FROM analysis_duration_dataset WHERE analysis_id=$1 AND decision='edited' AND original_minutes=15 AND approved_minutes=25`, tracked).Scan(&sub); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(ctx, `INSERT INTO work_logs(user_id,subtask_id,duration_minutes) VALUES($1,$2,27)`, owner, sub); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow(ctx, `SELECT count(*) FROM analysis_duration_dataset WHERE analysis_id=$1 AND (decision='edited' AND logged_minutes=27 OR decision='omitted' AND original_minutes=20)`, tracked).Scan(&count); err != nil || count != 2 {
		t.Fatal(count, err)
	}
	var raw string
	if err = db.QueryRow(ctx, "SELECT original_response FROM ai_analyses WHERE id=$1", tracked).Scan(&raw); err != nil || raw != original {
		t.Fatal(err)
	}

	trainer := trainingpg.Repository{DB: db}
	if err = trainer.Train(ctx); err != nil {
		t.Fatal(err)
	}
	second, err := repo.Save(ctx, owner, task, "fixture", `{"subtasks":[{"title":"Another","estimated_minutes":20}]}`, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = repo.Approve(ctx, owner, second, 1, revision.TaskVersion+1); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(ctx, `INSERT INTO work_logs(user_id,subtask_id,duration_minutes)
		SELECT user_id,subtask_id,37 FROM analysis_duration_dataset WHERE analysis_id=$1`, second); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(ctx, `UPDATE subtasks SET status='done', remaining_minutes=0
		WHERE id IN (SELECT subtask_id FROM analysis_duration_dataset WHERE analysis_id IN ($1,$2))`, tracked, second); err != nil {
		t.Fatal(err)
	}
	if err = trainer.Train(ctx); err != nil {
		t.Fatal(err)
	}
	var slope, intercept float64
	if err = db.QueryRow(ctx, "SELECT sample_count,slope,intercept FROM duration_models WHERE user_id=$1", owner).Scan(&count, &slope, &intercept); err != nil || count != 2 || slope != 2 || intercept != -3 {
		t.Fatal(count, slope, intercept, err)
	}
}
