package postgres

import (
	"context"
	"course3/apps/api/internal/pet"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct{ DB *pgxpool.Pool }

func (r Repository) Read(ctx context.Context, o string) (s pet.State, e error) {
	e = r.DB.QueryRow(ctx, `SELECT earned,fed,outfit,version FROM pets WHERE user_id=$1`, o).Scan(&s.Earned, &s.Fed, &s.Outfit, &s.Version)
	if errors.Is(e, pgx.ErrNoRows) {
		return pet.State{Outfit: "none", Version: 1}, nil
	}
	return
}
func (r Repository) Change(ctx context.Context, o string, v int64, feed int, outfit string, min int) (s pet.State, e error) {
	e = r.DB.QueryRow(ctx, `UPDATE pets SET fed=fed+$3,outfit=coalesce(nullif($4,''),outfit),version=version+1 WHERE user_id=$1 AND version=$2 AND earned-fed >= $3 AND earned >= $5 RETURNING earned,fed,outfit,version`, o, v, feed, outfit, min).Scan(&s.Earned, &s.Fed, &s.Outfit, &s.Version)
	if errors.Is(e, pgx.ErrNoRows) {
		e = pet.ErrConflict
	}
	return
}
