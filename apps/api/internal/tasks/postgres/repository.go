package postgres

import (
	"context"
	"course3/apps/api/internal/tasks"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"time"
)

type Repository struct{ db *pgxpool.Pool }

func New(db *pgxpool.Pool) *Repository { return &Repository{db} }
func safe(e error) error {
	if e == nil {
		return nil
	}
	if errors.Is(e, pgx.ErrNoRows) {
		return tasks.ErrNotFound
	}
	return errors.New("task storage unavailable")
}

const columns = "id::text,user_id::text,title,description,category,due_at,priority,status,version,created_at,updated_at"

const insertTask = `INSERT INTO tasks(user_id,title,description,category,due_at,priority) VALUES($1,$2,$3,$4,$5,$6) RETURNING ` + columns

func scan(row pgx.Row) (tasks.Task, error) {
	var t tasks.Task
	e := row.Scan(&t.ID, &t.Owner, &t.Title, &t.Description, &t.Category, &t.DueAt, &t.Priority, &t.Status, &t.Version, &t.CreatedAt, &t.UpdatedAt)
	t.Subtasks = []tasks.Subtask{}
	return t, safe(e)
}
func (r *Repository) Create(ctx context.Context, t tasks.Task, repeats ...time.Time) (tasks.Task, error) {
	if len(repeats) > 0 {
		tx, err := r.db.Begin(ctx)
		if err != nil {
			return tasks.Task{}, safe(err)
		}
		defer tx.Rollback(ctx)
		first, err := scan(tx.QueryRow(ctx, insertTask, t.Owner, t.Title, t.Description, t.Category, t.DueAt, t.Priority))
		if err != nil {
			return tasks.Task{}, err
		}
		_, err = tx.Exec(ctx, `INSERT INTO tasks(user_id,title,description,category,due_at,priority) SELECT $1,$2,$3,$4,d,$5 FROM unnest($6::timestamptz[]) AS d`, t.Owner, t.Title, t.Description, t.Category, t.Priority, repeats)
		if err != nil {
			return tasks.Task{}, safe(err)
		}
		return first, safe(tx.Commit(ctx))
	}
	return scan(r.db.QueryRow(ctx, insertTask, t.Owner, t.Title, t.Description, t.Category, t.DueAt, t.Priority))
}
func load(ctx context.Context, tx pgx.Tx, owner, id string, lock bool) (tasks.Task, error) {
	query := "SELECT " + columns + " FROM tasks WHERE id=$1 AND user_id=$2 AND deleted_at IS NULL"
	if lock {
		query += " FOR UPDATE"
	}
	t, e := scan(tx.QueryRow(ctx, query, id, owner))
	if e != nil {
		return t, e
	}
	rows, e := tx.Query(ctx, `SELECT s.id::text,s.title,s.status,s.estimated_minutes,s.remaining_minutes,s.position,s.splittable,ARRAY(SELECT d.prerequisite_id::text FROM subtask_dependencies d WHERE d.subtask_id=s.id AND d.user_id=$2 ORDER BY d.prerequisite_id) FROM subtasks s WHERE s.task_id=$1 AND s.user_id=$2 AND s.deleted_at IS NULL ORDER BY s.position,s.id`, id, owner)
	if e != nil {
		return t, safe(e)
	}
	defer rows.Close()
	for rows.Next() {
		var a tasks.Subtask
		if e = rows.Scan(&a.ID, &a.Title, &a.Status, &a.Estimated, &a.Remaining, &a.Position, &a.Splittable, &a.Prerequisites); e != nil {
			return t, safe(e)
		}
		t.Subtasks = append(t.Subtasks, a)
	}
	return t, safe(rows.Err())
}
func (r *Repository) Get(ctx context.Context, owner, id string) (tasks.Task, error) {
	tx, e := r.db.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return tasks.Task{}, safe(e)
	}
	defer tx.Rollback(ctx)
	t, e := load(ctx, tx, owner, id, false)
	if e != nil {
		return t, e
	}
	return t, safe(tx.Commit(ctx))
}
func (r *Repository) List(ctx context.Context, owner string, f tasks.Filter) ([]tasks.Task, error) {
	rows, e := r.db.Query(ctx, "SELECT "+columns+" FROM tasks WHERE user_id=$1 AND (deleted_at IS NOT NULL)=$6 AND NOT discarded AND ($2='' OR status=$2) AND ($3='' OR category=$3) ORDER BY created_at DESC,id DESC LIMIT $4 OFFSET $5", owner, f.Status, f.Category, f.Limit, f.Offset, f.Archived)
	if e != nil {
		return nil, safe(e)
	}
	defer rows.Close()
	out := []tasks.Task{}
	for rows.Next() {
		t, e := scan(rows)
		if e != nil {
			return nil, e
		}
		out = append(out, t)
	}
	return out, safe(rows.Err())
}
func (r *Repository) ChangeArchive(ctx context.Context, owner, id string, v int64, restore bool) error {
	tx, e := r.db.Begin(ctx)
	if e != nil {
		return safe(e)
	}
	defer tx.Rollback(ctx)
	var version int64
	e = tx.QueryRow(ctx, `SELECT version FROM tasks WHERE user_id=$1 AND id=$2 AND NOT discarded AND (deleted_at IS NOT NULL)=$3 FOR UPDATE`, owner, id, restore).Scan(&version)
	if e != nil {
		return safe(e)
	}
	if version != v {
		return tasks.ErrConflict
	}
	_, e = tx.Exec(ctx, `UPDATE tasks SET discarded=NOT $3::boolean,deleted_at=CASE WHEN $3 THEN NULL ELSE now() END,updated_at=now(),version=version+1 WHERE user_id=$1 AND id=$2`, owner, id, restore)
	if e != nil {
		return safe(e)
	}
	return safe(tx.Commit(ctx))
}
func (r *Repository) Parent(ctx context.Context, owner, id string) (string, error) {
	var parent string
	e := r.db.QueryRow(ctx, `SELECT s.task_id::text FROM subtasks s JOIN tasks t ON t.id=s.task_id AND t.user_id=s.user_id WHERE s.id=$1 AND s.user_id=$2 AND s.deleted_at IS NULL AND t.deleted_at IS NULL`, id, owner).Scan(&parent)
	return parent, safe(e)
}
func (r *Repository) Mutate(ctx context.Context, owner, id string, version int64, fn func(*tasks.Task) error) (tasks.Task, error) {
	tx, e := r.db.Begin(ctx)
	if e != nil {
		return tasks.Task{}, safe(e)
	}
	defer tx.Rollback(ctx)
	t, e := load(ctx, tx, owner, id, true)
	if e != nil {
		return t, e
	}
	if t.Version != version {
		return tasks.Task{}, tasks.ErrConflict
	}
	if e = fn(&t); e != nil {
		return tasks.Task{}, e
	}
	e = tx.QueryRow(ctx, `UPDATE tasks SET title=$3,description=$4,category=$5,due_at=$6,priority=$7,status=$8,version=version+1,updated_at=now(),deleted_at=CASE WHEN $9 THEN now() ELSE NULL END WHERE id=$1 AND user_id=$2 RETURNING version,updated_at`, id, owner, t.Title, t.Description, t.Category, t.DueAt, t.Priority, t.Status, t.Deleted).Scan(&t.Version, &t.UpdatedAt)
	if e != nil {
		return tasks.Task{}, safe(e)
	}
	if !t.Deleted {
		// Soft deletion preserves historical FK references. Only active aggregate members
		// are reactivated; IDs are generated by the service, never supplied on creation.
		_, e = tx.Exec(ctx, "UPDATE subtasks SET deleted_at=COALESCE(deleted_at,now()) WHERE task_id=$1 AND user_id=$2", id, owner)
		if e != nil {
			return tasks.Task{}, safe(e)
		}
		for _, a := range t.Subtasks {
			tag, e := tx.Exec(ctx, `INSERT INTO subtasks(id,user_id,task_id,title,estimated_minutes,remaining_minutes,splittable,status,position) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) ON CONFLICT(id) DO UPDATE SET title=EXCLUDED.title,estimated_minutes=EXCLUDED.estimated_minutes,remaining_minutes=EXCLUDED.remaining_minutes,splittable=EXCLUDED.splittable,status=EXCLUDED.status,position=EXCLUDED.position,deleted_at=NULL WHERE subtasks.user_id=EXCLUDED.user_id AND subtasks.task_id=EXCLUDED.task_id`, a.ID, owner, id, a.Title, a.Estimated, a.Remaining, a.Splittable, a.Status, a.Position)
			if e != nil {
				return tasks.Task{}, safe(e)
			}
			if tag.RowsAffected() != 1 {
				return tasks.Task{}, tasks.ErrConflict
			}
		}
		_, e = tx.Exec(ctx, `DELETE FROM subtask_dependencies WHERE user_id=$2 AND subtask_id IN(SELECT id FROM subtasks WHERE task_id=$1 AND user_id=$2)`, id, owner)
		if e != nil {
			return tasks.Task{}, safe(e)
		}
		for _, a := range t.Subtasks {
			for _, pre := range a.Prerequisites {
				if _, e = tx.Exec(ctx, "INSERT INTO subtask_dependencies(user_id,subtask_id,prerequisite_id) VALUES($1,$2,$3)", owner, a.ID, pre); e != nil {
					return tasks.Task{}, safe(e)
				}
			}
		}
	}
	if e = tx.Commit(ctx); e != nil {
		return tasks.Task{}, safe(e)
	}
	return t, nil
}

// AppendReviewed joins the analysis approval transaction. Its caller holds the parent task lock.
func AppendReviewed(ctx context.Context, tx pgx.Tx, owner, id string, inputs []tasks.SubtaskInput) ([]string, error) {
	var ids []string
	task, e := load(ctx, tx, owner, id, true)
	if e != nil {
		return nil, e
	}
	if task.Status == "done" || task.Status == "cancelled" || len(task.Subtasks)+len(inputs) > 200 {
		return nil, tasks.ErrConflict
	}
	for _, in := range inputs {
		var subID string
		e = tx.QueryRow(ctx, "INSERT INTO subtasks(user_id,task_id,title,estimated_minutes,remaining_minutes,splittable,position) VALUES($1,$2,$3,$4,$4,$5,$6) RETURNING id::text", owner, id, in.Title, in.Estimated, in.Splittable, len(task.Subtasks)).Scan(&subID)
		if e != nil {
			return nil, safe(e)
		}
		ids = append(ids, subID)
		task.Subtasks = append(task.Subtasks, tasks.Subtask{})
	}
	_, e = tx.Exec(ctx, "UPDATE tasks SET version=version+1,updated_at=now() WHERE id=$1 AND user_id=$2", id, owner)
	return ids, safe(e)
}
