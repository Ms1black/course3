package postgres

import (
	"context"
	p "course3/apps/api/internal/planner"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"reflect"
	"strconv"
	"strings"
	"time"
)

type Repository struct{ DB *pgxpool.Pool }

func transaction(ctx context.Context, db *pgxpool.Pool, fn func(pgx.Tx) error) error {
	for attempt := 0; attempt < 3; attempt++ {
		e := pgx.BeginTxFunc(ctx, db, pgx.TxOptions{IsoLevel: pgx.Serializable}, fn)
		var pe *pgconn.PgError
		if errors.As(e, &pe) && (pe.Code == "40001" || pe.Code == "23505") {
			continue
		}
		return e
	}
	return p.ErrConflict
}
func read(row pgx.Row) (v p.Revision, q p.Request, e error) {
	var body, req []byte
	var id, status string
	e = row.Scan(&id, &status, &body, &req)
	if errors.Is(e, pgx.ErrNoRows) {
		e = p.ErrMissing
	}
	if e != nil {
		return
	}
	if e = json.Unmarshal(body, &v); e != nil {
		return
	}
	e = json.Unmarshal(req, &q)
	v.ID = id
	v.Status = status
	return
}

const fields = `SELECT id::text,status,proposal,request_json FROM plan_revisions WHERE user_id=$1 AND proposal IS NOT NULL `

func (r Repository) Get(c context.Context, o, id string) (p.Revision, error) {
	sql := fields + `AND id::text=$2`
	args := []any{o, id}
	if id == "" {
		sql = fields + `AND status='approved' ORDER BY based_on_version DESC LIMIT 1`
		args = args[:1]
	}
	v, _, e := read(r.DB.QueryRow(c, sql, args...))
	return v, e
}
func (r Repository) Create(c context.Context, o, key string, q p.Request) (v p.Revision, e error) {
	if strings.TrimSpace(key) == "" || len(key) > 128 {
		return v, p.ErrInvalid
	}
	if q.Disruption != nil {
		q.Disruption.Start = q.Disruption.Start.UTC()
		q.Disruption.End = q.Disruption.End.UTC()
	}
	e = transaction(c, r.DB, func(tx pgx.Tx) error {
		old, req, err := read(tx.QueryRow(c, fields+`AND idempotency_key=$2`, o, key))
		if err == nil {
			if !reflect.DeepEqual(q, req) {
				return p.ErrConflict
			}
			v = old
			return nil
		}
		if !errors.Is(err, p.ErrMissing) {
			return err
		}
		start := time.Now().UTC().Truncate(time.Minute).Add(time.Minute)
		s, err := snapshot(c, tx, o, start)
		if err != nil {
			return err
		}
		v, err = p.Proposal(s, start, q)
		if err != nil {
			return err
		}
		return tx.QueryRow(c, `INSERT INTO plan_revisions(user_id,status,based_on_version,idempotency_key,proposal,request_json) VALUES($1,$2,$3,$4,$5,$6) RETURNING id::text`, o, v.Status, v.Base, key, v, q).Scan(&v.ID)
	})
	return
}
func (r Repository) Approve(c context.Context, o, id string) (v p.Revision, e error) {
	e = transaction(c, r.DB, func(tx pgx.Tx) error {
		var q p.Request
		var err error
		v, q, err = read(tx.QueryRow(c, fields+`AND id::text=$2 FOR UPDATE`, o, id))
		if err != nil {
			return err
		}
		if v.Status == "approved" {
			return nil
		}
		if v.Status != "proposal" || expired(v) {
			return p.ErrConflict
		}
		s, err := snapshot(c, tx, o, v.Start)
		if err != nil {
			return err
		}
		fresh, err := p.Proposal(s, v.Start, q)
		if err != nil {
			return err
		}
		fresh.ID = v.ID
		if !reflect.DeepEqual(v, fresh) {
			return p.ErrConflict
		}
		for _, b := range v.Blocks {
			if b.Start.Before(v.Start) {
				continue
			}
			_, err = tx.Exec(c, `INSERT INTO schedule_blocks(user_id,revision_id,subtask_id,start_at,end_at) VALUES($1,$2,$3,$4,$5)`, o, id, b.Job, b.Start, b.End)
			if err != nil {
				return err
			}
		}
		if d := q.Disruption; d != nil {
			if _, err = tx.Exec(c, `INSERT INTO busy_blocks(user_id,type,start_at,end_at) VALUES($1,'busy',$2,$3)`, o, d.Start, d.End); err != nil {
				return err
			}
		}
		_, err = tx.Exec(c, `UPDATE plan_revisions SET status='approved',approved_at=now() WHERE user_id=$1 AND id::text=$2`, o, id)
		v.Status = "approved"
		return err
	})
	return
}

func expired(v p.Revision) bool {
	now := time.Now()
	for _, blocks := range [][]p.Block{v.Blocks, v.Removed} {
		for _, b := range blocks {
			if !b.Start.Before(v.Start) && b.Start.Before(now) {
				return true
			}
		}
	}
	return false
}

func (r Repository) Preview(c context.Context, owner, task string, minutes []int) (result p.Result, err error) {
	if len(minutes) > 50 {
		return result, p.ErrInvalid
	}
	for _, n := range minutes {
		if n < 5 || n > 1440 {
			return result, p.ErrInvalid
		}
	}
	err = pgx.BeginTxFunc(c, r.DB, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		var due *time.Time
		var priority int
		var category string
		e := tx.QueryRow(c, "SELECT due_at,priority,category FROM tasks WHERE user_id=$1 AND id::text=$2 AND deleted_at IS NULL", owner, task).Scan(&due, &priority, &category)
		if errors.Is(e, pgx.ErrNoRows) {
			return p.ErrMissing
		}
		if e != nil {
			return e
		}
		start := time.Now().UTC().Truncate(time.Minute).Add(time.Minute)
		s, e := snapshot(c, tx, owner, start)
		if e != nil {
			return e
		}
		keys := map[string]bool{}
		for _, job := range s.Jobs {
			if job.Task == task {
				keys[job.ID] = true
			}
		}
		for i, n := range minutes {
			id := strconv.Itoa(i)
			keys[id] = true
			s.Jobs = append(s.Jobs, p.Job{ID: id, Task: task, Minutes: n, Priority: priority, Category: category, Split: true, Due: due})
		}
		v, e := p.Build(s, start)
		if e != nil {
			return e
		}
		result.Blocks = []p.Block{}
		for _, b := range v.Blocks {
			if keys[b.Job] {
				result.Blocks = append(result.Blocks, b)
			}
		}
		return nil
	})
	return
}
