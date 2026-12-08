package postgres

import (
	"context"
	a "course3/apps/api/internal/availability"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
)

type Database interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}
type Repository struct{ db Database }

func New(db Database) *Repository { return &Repository{db} }

var unavailable = errors.New("availability storage unavailable")

func (r *Repository) Preferences(c context.Context, o string) (a.Preferences, error) {
	var p a.Preferences
	e := r.db.QueryRow(c, "SELECT timezone,day_max_minutes,buffer_minutes,default_min_block,version FROM user_preferences WHERE user_id=$1", o).Scan(&p.Zone, &p.Daily, &p.Buffer, &p.Minimum, &p.Version)
	if errors.Is(e, pgx.ErrNoRows) {
		return p, a.ErrMissing
	}
	if e != nil {
		return p, unavailable
	}
	return p, nil
}
func (r *Repository) Save(c context.Context, o string, p a.Preferences) (a.Preferences, error) {
	var row pgx.Row
	if p.Version == 0 {
		row = r.db.QueryRow(c, "INSERT INTO user_preferences(user_id,timezone,day_max_minutes,buffer_minutes,default_min_block) VALUES($1,$2,$3,$4,$5) ON CONFLICT(user_id) DO NOTHING RETURNING version", o, p.Zone, p.Daily, p.Buffer, p.Minimum)
	} else {
		row = r.db.QueryRow(c, "UPDATE user_preferences SET timezone=$2,day_max_minutes=$3,buffer_minutes=$4,default_min_block=$5,version=version+1 WHERE user_id=$1 AND version=$6 RETURNING version", o, p.Zone, p.Daily, p.Buffer, p.Minimum, p.Version)
	}
	e := row.Scan(&p.Version)
	if errors.Is(e, pgx.ErrNoRows) {
		return p, a.ErrConflict
	}
	if e != nil {
		return p, unavailable
	}
	return p, nil
}
func (r *Repository) AddRule(c context.Context, o string, w a.Weekly) (a.Weekly, error) {
	days, _ := json.Marshal(w.Days)
	e := r.db.QueryRow(c, `INSERT INTO availability_rules(user_id,type,timezone,recurrence_rule,start_local,end_local) VALUES($1,$2,$3,$4,time '00:00'+$5::int*interval '1 minute',time '00:00'+$6::int*interval '1 minute') RETURNING id::text`, o, w.Kind, w.Zone, string(days), w.Start, w.End).Scan(&w.ID)
	if e != nil {
		return w, unavailable
	}
	return w, nil
}
func (r *Repository) Rules(c context.Context, o string) ([]a.Weekly, error) {
	rows, e := r.db.Query(c, `SELECT id::text,type,timezone,recurrence_rule,(extract(epoch from start_local)/60)::int,(extract(epoch from end_local)/60)::int FROM availability_rules WHERE user_id=$1 ORDER BY id`, o)
	if e != nil {
		return nil, unavailable
	}
	defer rows.Close()
	out := []a.Weekly{}
	for rows.Next() {
		var w a.Weekly
		var days string
		if rows.Scan(&w.ID, &w.Kind, &w.Zone, &days, &w.Start, &w.End) != nil || json.Unmarshal([]byte(days), &w.Days) != nil {
			return nil, unavailable
		}
		out = append(out, w)
	}
	if rows.Err() != nil {
		return nil, unavailable
	}
	return out, nil
}
func (r *Repository) AddBlock(c context.Context, o string, b a.Block) (a.Block, error) {
	e := r.db.QueryRow(c, "INSERT INTO busy_blocks(user_id,type,start_at,end_at) VALUES($1,$2,$3,$4) RETURNING id::text,start_at,end_at", o, b.Kind, b.Start, b.End).Scan(&b.ID, &b.Start, &b.End)
	if e != nil {
		return b, unavailable
	}
	return b, nil
}
func (r *Repository) Blocks(c context.Context, o string) ([]a.Block, error) {
	rows, e := r.db.Query(c, "SELECT id::text,type,start_at,end_at FROM busy_blocks WHERE user_id=$1 ORDER BY start_at,id", o)
	if e != nil {
		return nil, unavailable
	}
	defer rows.Close()
	out := []a.Block{}
	for rows.Next() {
		var b a.Block
		if rows.Scan(&b.ID, &b.Kind, &b.Start, &b.End) != nil {
			return nil, unavailable
		}
		out = append(out, b)
	}
	if rows.Err() != nil {
		return nil, unavailable
	}
	return out, nil
}

func (r *Repository) RemoveInterval(c context.Context, owner, id string, weekly bool) error {
	query := "DELETE FROM busy_blocks WHERE user_id=$1 AND id::text=$2 RETURNING id::text"
	if weekly {
		query = "DELETE FROM availability_rules WHERE user_id=$1 AND id::text=$2 RETURNING id::text"
	}
	var removed string
	e := r.db.QueryRow(c, query, owner, id).Scan(&removed)
	if errors.Is(e, pgx.ErrNoRows) {
		return a.ErrMissing
	}
	if e != nil {
		return unavailable
	}
	return nil
}
