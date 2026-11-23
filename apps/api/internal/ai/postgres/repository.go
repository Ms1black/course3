package postgres

import (
	"context"
	"course3/apps/api/internal/ai"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"time"
)

type Repository struct{ db *pgxpool.Pool }

func New(db *pgxpool.Pool) *Repository { return &Repository{db} }
func (r *Repository) Consent(ctx context.Context, o string) (bool, error) {
	var ok bool
	e := r.db.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM ai_consents WHERE user_id=$1 AND granted_at IS NOT NULL)", o).Scan(&ok)
	if e != nil {
		return false, ai.ErrUnavailable
	}
	return ok, nil
}
func (r *Repository) Source(ctx context.Context, o, t, d string) (string, error) {
	var text string
	var e error
	if d == "" {
		e = r.db.QueryRow(ctx, "SELECT title || E'\\n' || description FROM tasks WHERE user_id=$1 AND id=$2 AND deleted_at IS NULL", o, t).Scan(&text)
	} else {
		var status string
		e = r.db.QueryRow(ctx, "SELECT d.parse_status,d.extracted_text FROM documents d JOIN tasks t ON t.id=d.task_id AND t.user_id=d.user_id WHERE d.user_id=$1 AND t.id=$2 AND d.id=$3 AND t.deleted_at IS NULL", o, t, d).Scan(&status, &text)
		if e == nil && status != "ready" {
			return "", ai.ErrInvalid
		}
	}
	if errors.Is(e, pgx.ErrNoRows) {
		return "", ai.ErrMissing
	}
	if e != nil {
		return "", ai.ErrUnavailable
	}
	return text, nil
}
func (r *Repository) Save(ctx context.Context, o, t, model, draft string, checked time.Time) (string, error) {
	var id string
	e := r.db.QueryRow(ctx, `INSERT INTO ai_analyses(user_id,task_id,model_id,schema_version,status,result_json,consent_at) SELECT user_id,id,$3,1,'review',jsonb_build_object('draft',$4::text),$5 FROM tasks WHERE user_id=$1 AND id=$2 AND deleted_at IS NULL RETURNING id::text`, o, t, model, draft, checked).Scan(&id)
	if errors.Is(e, pgx.ErrNoRows) {
		return "", ai.ErrMissing
	}
	if e != nil {
		return "", ai.ErrUnavailable
	}
	return id, nil
}
