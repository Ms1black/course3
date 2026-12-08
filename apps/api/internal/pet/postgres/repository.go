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
	e = r.DB.QueryRow(ctx, `SELECT name,earned,fed,outfit,version FROM pets WHERE user_id=$1`, o).Scan(&s.Name, &s.Earned, &s.Fed, &s.Outfit, &s.Version)
	if errors.Is(e, pgx.ErrNoRows) {
		s = pet.State{Name: "Питомец", Outfit: "none", Version: 1}
	} else if e != nil {
		return
	}
	var streak pet.Streak
	e = r.DB.QueryRow(ctx, `
 WITH prefs AS (
   SELECT coalesce((SELECT timezone FROM user_preferences WHERE user_id=$1),'UTC') AS zone
 ), local_day AS (SELECT (now() AT TIME ZONE zone)::date AS today FROM prefs),
 days AS (
   SELECT DISTINCT (created_at AT TIME ZONE zone)::date AS day
   FROM work_logs CROSS JOIN prefs WHERE user_id=$1
 ), runs AS (
   SELECT day, day + (row_number() OVER (ORDER BY day DESC))::int AS run
   FROM days, local_day WHERE day <= today
 )
 SELECT coalesce((SELECT count(*) FROM runs GROUP BY run HAVING max(day) >= today-1 LIMIT 1),0),
   ARRAY(SELECT EXISTS(SELECT 1 FROM days WHERE day=today-offset_days)
         FROM generate_series(6,0,-1) AS offset_days),
   to_char(today,'YYYY-MM-DD')
 FROM local_day`, o).Scan(&streak.Days, &streak.Week, &streak.Today)
	if e == nil {
		s.Streak = &streak
	}

	return
}
func (r Repository) Change(ctx context.Context, o string, v int64, feed int, outfit string, min int) (s pet.State, e error) {
	e = r.DB.QueryRow(ctx, `UPDATE pets SET fed=fed+$3,outfit=coalesce(nullif($4,''),outfit),version=version+1 WHERE user_id=$1 AND version=$2 AND earned-fed >= $3 AND earned >= $5 RETURNING name,earned,fed,outfit,version`, o, v, feed, outfit, min).Scan(&s.Name, &s.Earned, &s.Fed, &s.Outfit, &s.Version)
	if errors.Is(e, pgx.ErrNoRows) {
		e = pet.ErrConflict
	}
	return
}

func (r Repository) Rename(ctx context.Context, owner string, version int64, name string) (s pet.State, err error) {
	tx, err := r.DB.Begin(ctx)
	if err != nil {
		return s, err
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, `INSERT INTO pets(user_id) VALUES($1) ON CONFLICT(user_id) DO NOTHING`, owner)
	if err != nil {
		return s, err
	}
	err = tx.QueryRow(ctx, `UPDATE pets SET name=$3,version=version+1 WHERE user_id=$1 AND version=$2 RETURNING name,earned,fed,outfit,version`, owner, version, name).Scan(&s.Name, &s.Earned, &s.Fed, &s.Outfit, &s.Version)
	if errors.Is(err, pgx.ErrNoRows) {
		return s, pet.ErrConflict
	}
	if err != nil {
		return s, err
	}
	return s, tx.Commit(ctx)
}
