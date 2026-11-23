package postgres

import (
	"context"
	"course3/apps/api/internal/tasks"
)

func (r *Repository) Record(ctx context.Context, owner string, version int64, w tasks.Work) (tasks.WorkResult, error) {
	var result tasks.WorkResult
	tx, e := r.db.Begin(ctx)
	if e != nil {
		return result, safe(e)
	}
	defer tx.Rollback(ctx)
	var parent string
	e = tx.QueryRow(ctx, "SELECT task_id::text FROM subtasks WHERE id=$1 AND user_id=$2 AND deleted_at IS NULL", w.Subtask, owner).Scan(&parent)
	if e != nil {
		return result, safe(e)
	}
	task, e := load(ctx, tx, owner, parent, true)
	if e != nil {
		return result, e
	}
	if task.Version != version {
		return result, tasks.ErrConflict
	}
	sub, e := tasks.ApplyWork(&task, w)
	if e != nil {
		return result, e
	}
	e = tx.QueryRow(ctx, "INSERT INTO work_logs(user_id,subtask_id,duration_minutes,context) VALUES($1,$2,$3,$4) RETURNING id::text", owner, sub.ID, w.Minutes, w.Note).Scan(&result.ID)
	if e != nil {
		return result, safe(e)
	}
	_, e = tx.Exec(ctx, "UPDATE subtasks SET status=$3,remaining_minutes=$4 WHERE id=$1 AND user_id=$2", sub.ID, owner, sub.Status, sub.Remaining)
	if e != nil {
		return result, safe(e)
	}
	e = tx.QueryRow(ctx, "UPDATE tasks SET version=version+1,updated_at=now() WHERE id=$1 AND user_id=$2 RETURNING version", parent, owner).Scan(&result.Version)
	if e != nil {
		return result, safe(e)
	}
	rows, e := tx.Query(ctx, `SELECT sum(w.duration_minutes)::float8/s.estimated_minutes FROM work_logs w JOIN subtasks s ON s.id=w.subtask_id AND s.user_id=w.user_id WHERE w.user_id=$1 AND s.status='done' GROUP BY s.id ORDER BY max(w.created_at) DESC,s.id LIMIT 21`, owner)
	if e != nil {
		return result, safe(e)
	}
	var ratios []float64
	for rows.Next() {
		var ratio float64
		if e = rows.Scan(&ratio); e != nil {
			rows.Close()
			return result, safe(e)
		}
		ratios = append(ratios, ratio)
	}
	if e = rows.Err(); e != nil {
		return result, safe(e)
	}
	result.Status = sub.Status
	result.Remaining = sub.Remaining
	result.Forecast = tasks.Forecast(sub.Remaining, ratios)
	return result, safe(tx.Commit(ctx))
}
