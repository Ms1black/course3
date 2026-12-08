package postgres

import (
	"context"
	"course3/apps/api/internal/auth"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"time"
)

type Repository struct{ db *pgxpool.Pool }

func New(db *pgxpool.Pool) *Repository { return &Repository{db} }
func safe(err error) error {
	if err != nil {
		return errors.New("authentication storage unavailable")
	}
	return nil
}
func (r *Repository) CreateOwner(ctx context.Context, email, hash string) (auth.User, error) {
	tx, e := r.db.Begin(ctx)
	if e != nil {
		return auth.User{}, safe(e)
	}
	defer tx.Rollback(ctx)
	var occupied bool
	e = tx.QueryRow(ctx, "SELECT user_id IS NOT NULL FROM owner_bootstrap WHERE singleton=true FOR UPDATE").Scan(&occupied)
	if e != nil {
		return auth.User{}, safe(e)
	}
	if occupied {
		return auth.User{}, auth.ErrExists
	}
	var u auth.User
	e = tx.QueryRow(ctx, "INSERT INTO users(email,password_hash) VALUES($1,$2) RETURNING id::text,email", email, hash).Scan(&u.ID, &u.Email)
	if e != nil {
		return auth.User{}, safe(e)
	}
	if _, e = tx.Exec(ctx, "UPDATE owner_bootstrap SET user_id=$1 WHERE singleton=true", u.ID); e != nil {
		return auth.User{}, safe(e)
	}
	return u, safe(tx.Commit(ctx))
}
func (r *Repository) Credentials(ctx context.Context, email string) (auth.User, string, error) {
	var u auth.User
	var hash string
	e := r.db.QueryRow(ctx, "SELECT id::text,email,password_hash FROM users WHERE email=$1", email).Scan(&u.ID, &u.Email, &hash)
	if errors.Is(e, pgx.ErrNoRows) {
		return u, "", auth.ErrUnauthorized
	}
	return u, hash, safe(e)
}
func (r *Repository) SaveSession(ctx context.Context, u auth.User, hash []byte, kind string, expires time.Time) error {
	_, e := r.db.Exec(ctx, "INSERT INTO sessions(user_id,token_hash,kind,expires_at) VALUES($1,$2,$3,$4)", u.ID, hash, kind, expires)
	return safe(e)
}
func (r *Repository) FindSession(ctx context.Context, hash []byte) (auth.Session, error) {
	var s auth.Session
	e := r.db.QueryRow(ctx, `SELECT u.id::text,u.email,s.kind,s.expires_at,EXISTS(SELECT 1 FROM owner_bootstrap WHERE user_id=u.id) FROM sessions s JOIN users u ON u.id=s.user_id WHERE s.token_hash=$1 AND s.revoked_at IS NULL AND s.expires_at>now()`, hash).Scan(&s.User.ID, &s.User.Email, &s.Kind, &s.Expires, &s.User.Owner)
	if errors.Is(e, pgx.ErrNoRows) {
		return s, auth.ErrUnauthorized
	}
	return s, safe(e)
}
func (r *Repository) Revoke(ctx context.Context, hash []byte) error {
	_, e := r.db.Exec(ctx, "UPDATE sessions SET revoked_at=now() WHERE token_hash=$1 AND revoked_at IS NULL", hash)
	return safe(e)
}
func (r *Repository) Rotate(ctx context.Context, old, next []byte, expires time.Time) error {
	tag, e := r.db.Exec(ctx, "UPDATE sessions SET token_hash=$2,expires_at=$3 WHERE token_hash=$1 AND revoked_at IS NULL AND expires_at>now()", old, next, expires)
	if e != nil {
		return safe(e)
	}
	if tag.RowsAffected() != 1 {
		return auth.ErrUnauthorized
	}
	return nil
}

func (r *Repository) CreateMember(ctx context.Context, owner, email, hash string) (auth.User, error) {
	var u auth.User
	err := r.db.QueryRow(ctx, `INSERT INTO users(email,password_hash)
 SELECT $2,$3 FROM owner_bootstrap WHERE user_id=$1
 ON CONFLICT(email) DO NOTHING RETURNING id::text,email`, owner, email, hash).Scan(&u.ID, &u.Email)
	if errors.Is(err, pgx.ErrNoRows) {
		return u, auth.ErrEmailTaken
	}
	return u, safe(err)
}
