package postgres

import (
	"context"
	"course3/apps/api/internal/documents"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct{ db *pgxpool.Pool }

func New(db *pgxpool.Pool) *Repository { return &Repository{db} }
func safe(e error) error {
	if e != nil {
		return errors.New("document storage unavailable")
	}
	return nil
}
func (r *Repository) TaskOwned(ctx context.Context, owner, task string) (bool, error) {
	var ok bool
	e := r.db.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM tasks WHERE id=$1 AND user_id=$2 AND deleted_at IS NULL)", task, owner).Scan(&ok)
	return ok, safe(e)
}
func (r *Repository) Insert(ctx context.Context, d documents.Document) (documents.Document, error) {
	e := r.db.QueryRow(ctx, `INSERT INTO documents(user_id,task_id,filename_display,storage_key,media_type,size_bytes,sha256) VALUES($1,$2,$3,$4,'application/pdf',$5,$6) RETURNING id::text`, d.Owner, d.TaskID, d.Name, d.Key, d.Size, d.SHA256).Scan(&d.ID)
	return d, safe(e)
}
func (r *Repository) Find(ctx context.Context, owner, id string) (documents.Document, error) {
	var d documents.Document
	e := r.db.QueryRow(ctx, "SELECT id::text,user_id::text,task_id::text,filename_display,storage_key::text,size_bytes FROM documents WHERE id=$1 AND user_id=$2 AND EXISTS(SELECT 1 FROM tasks t WHERE t.id=documents.task_id AND t.user_id=documents.user_id AND t.deleted_at IS NULL)", id, owner).Scan(&d.ID, &d.Owner, &d.TaskID, &d.Name, &d.Key, &d.Size)
	if errors.Is(e, pgx.ErrNoRows) {
		return d, documents.ErrNotFound
	}
	return d, safe(e)
}
func (r *Repository) SetConsent(ctx context.Context, owner string, allow bool) error {
	_, e := r.db.Exec(ctx, `INSERT INTO ai_consents(user_id,granted_at) VALUES($1,CASE WHEN $2 THEN now() ELSE NULL END) ON CONFLICT(user_id) DO UPDATE SET granted_at=EXCLUDED.granted_at`, owner, allow)
	return safe(e)
}
func (r *Repository) Consent(ctx context.Context, owner string) (bool, error) {
	var allow bool
	e := r.db.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM ai_consents WHERE user_id=$1 AND granted_at IS NOT NULL)", owner).Scan(&allow)
	return allow, safe(e)
}

const activeDocument = "id=$1 AND user_id=$2 AND EXISTS(SELECT 1 FROM tasks t WHERE t.id=documents.task_id AND t.user_id=documents.user_id AND t.deleted_at IS NULL)"

func (r *Repository) ReadText(ctx context.Context, owner, id string) (documents.TextResult, error) {
	var result documents.TextResult
	e := r.db.QueryRow(ctx, "SELECT parse_status,extracted_text FROM documents WHERE "+activeDocument, id, owner).Scan(&result.Status, &result.Text)
	if errors.Is(e, pgx.ErrNoRows) {
		return result, documents.ErrNotFound
	}
	return result, safe(e)
}
func (r *Repository) SaveText(ctx context.Context, owner, id string, result documents.TextResult) error {
	tag, e := r.db.Exec(ctx, "UPDATE documents SET parse_status=$3,extracted_text=$4 WHERE "+activeDocument, id, owner, result.Status, result.Text)
	if e != nil {
		return safe(e)
	}
	if tag.RowsAffected() == 0 {
		return documents.ErrNotFound
	}
	return nil
}
