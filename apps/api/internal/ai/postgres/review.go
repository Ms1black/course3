package postgres

import (
	"context"
	"course3/apps/api/internal/ai"
	"course3/apps/api/internal/tasks"
	taskpg "course3/apps/api/internal/tasks/postgres"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
)

const reviewSelect = `SELECT a.id::text,t.id::text,a.status,a.result_json->>'draft',a.version,t.version FROM ai_analyses a JOIN tasks t ON t.id=a.task_id AND t.user_id=a.user_id`
const reviewSQL = reviewSelect + ` WHERE a.id=$1 AND a.user_id=$2 AND t.deleted_at IS NULL`

func scanReview(row pgx.Row) (ai.Review, error) {
	var v ai.Review
	e := row.Scan(&v.ID, &v.Task, &v.Status, &v.Raw, &v.Version, &v.TaskVersion)
	if errors.Is(e, pgx.ErrNoRows) {
		return v, ai.ErrMissing
	}
	if e != nil {
		return v, ai.ErrUnavailable
	}
	return v, nil
}
func (r *Repository) Latest(c context.Context, owner, task string) (ai.Review, error) {
	return scanReview(r.db.QueryRow(c, reviewSelect+` WHERE t.id=$1 AND a.user_id=$2 AND t.deleted_at IS NULL ORDER BY a.created_at DESC,a.id DESC LIMIT 1`, task, owner))
}
func (r *Repository) Read(c context.Context, o, id string) (ai.Review, error) {
	return scanReview(r.db.QueryRow(c, reviewSQL, id, o))
}
func (r *Repository) Edit(c context.Context, o, id string, version int64, p ai.Proposal) (ai.Review, error) {
	raw, e := json.Marshal(p)
	if e != nil {
		return ai.Review{}, ai.ErrInvalid
	}
	_, e = ai.ParseProposal(string(raw))
	if e != nil {
		return ai.Review{}, e
	}
	return r.change(c, o, id, version, func(tx pgx.Tx, v *ai.Review) error {
		var count int
		if err := tx.QueryRow(c, "SELECT count(*) FROM analysis_steps WHERE analysis_id=$1 AND original_index IS NOT NULL", id).Scan(&count); err != nil {
			return err
		}
		seen := map[int]bool{}
		for _, step := range p.Subtasks {
			if step.OriginalIndex == nil {
				continue
			}
			idx := *step.OriginalIndex
			if idx < 0 || idx >= count || seen[idx] {
				return ai.ErrInvalid
			}
			seen[idx] = true
		}
		if existing, err := ai.ParseProposal(v.Raw); err == nil && existing.Difficulty != "" {
			p.Difficulty = existing.Difficulty
			raw, e = json.Marshal(p)
			if e != nil {
				return ai.ErrInvalid
			}
		}
		v.Raw = string(raw)
		v.Status = "review"
		return nil
	})
}
func (r *Repository) Approve(c context.Context, o, id string, version, taskVersion int64) (ai.Review, error) {
	return r.change(c, o, id, version, func(tx pgx.Tx, v *ai.Review) error {
		if v.TaskVersion != taskVersion {
			return ai.ErrConflict
		}
		p, e := ai.ParseProposal(v.Raw)
		if e != nil {
			return e
		}
		inputs := make([]tasks.SubtaskInput, len(p.Subtasks))
		for i, s := range p.Subtasks {
			inputs[i] = tasks.SubtaskInput{Title: s.Title, Estimated: s.Minutes, Splittable: true}
		}
		ids, e := taskpg.AppendReviewed(c, tx, o, v.Task, inputs)
		if e != nil {
			return e
		}
		for i, s := range p.Subtasks {
			if s.OriginalIndex != nil {
				tag, err := tx.Exec(c, `UPDATE analysis_steps SET approved_title=$3,approved_minutes=$4,subtask_id=$5 WHERE analysis_id=$1 AND original_index=$2 AND subtask_id IS NULL`, id, *s.OriginalIndex, s.Title, s.Minutes, ids[i])
				if err != nil {
					return err
				}
				if tag.RowsAffected() != 1 {
					return ai.ErrInvalid
				}
			} else {
				_, err := tx.Exec(c, `INSERT INTO analysis_steps(analysis_id,approved_title,approved_minutes,subtask_id) VALUES($1,$2,$3,$4)`, id, s.Title, s.Minutes, ids[i])
				if err != nil {
					return err
				}
			}
		}
		v.TaskVersion++
		v.Status = "approved"
		return nil
	})
}
func (r *Repository) change(c context.Context, o, id string, version int64, apply func(pgx.Tx, *ai.Review) error) (ai.Review, error) {
	tx, e := r.db.Begin(c)
	if e != nil {
		return ai.Review{}, ai.ErrUnavailable
	}
	defer tx.Rollback(c)
	v, e := scanReview(tx.QueryRow(c, reviewSQL+" FOR UPDATE OF t,a", id, o))
	if e != nil {
		return v, e
	}
	if v.Status != "review" || v.Version != version {
		return v, ai.ErrConflict
	}
	if e = apply(tx, &v); e != nil {
		return v, e
	}
	e = tx.QueryRow(c, "UPDATE ai_analyses SET version=version+1,schema_version=2,status=$3,result_json=jsonb_build_object('draft',$4::text) WHERE id=$1 AND user_id=$2 RETURNING version", id, o, v.Status, v.Raw).Scan(&v.Version)
	if e != nil || tx.Commit(c) != nil {
		return ai.Review{}, ai.ErrUnavailable
	}
	return v, nil
}
