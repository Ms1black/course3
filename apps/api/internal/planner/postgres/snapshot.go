package postgres

import (
	"context"
	a "course3/apps/api/internal/availability"
	ap "course3/apps/api/internal/availability/postgres"
	p "course3/apps/api/internal/planner"
	"github.com/jackc/pgx/v5"
	"time"
)

func snapshot(ctx context.Context, tx pgx.Tx, o string, start time.Time) (p.Snapshot, error) {
	var s p.Snapshot
	repo := ap.New(tx)
	var err error
	s.Pref, err = repo.Preferences(ctx, o)
	if err != nil {
		return s, err
	}
	err = tx.QueryRow(ctx, `SELECT coalesce(sum(duration_minutes),0) FROM work_logs WHERE user_id=$1 AND (created_at AT TIME ZONE $2)::date=($3::timestamptz AT TIME ZONE $2)::date`, o, s.Pref.Zone, start).Scan(&s.LoggedToday)
	if err != nil {
		return s, err
	}
	weekly, err := repo.Rules(ctx, o)
	if err != nil {
		return s, err
	}
	for _, w := range weekly {
		r, e := a.NewRule(w.Kind, w.Zone, w.Days, w.Start, w.End)
		if e != nil {
			return s, e
		}
		s.Rules = append(s.Rules, r)
	}
	blocks, err := repo.Blocks(ctx, o)
	if err != nil {
		return s, err
	}
	for _, b := range blocks {
		s.Busy = append(s.Busy, b.BusyBlock)
	}
	rows, err := tx.Query(ctx, `SELECT s.id::text,t.id::text,s.remaining_minutes,t.priority,s.splittable,t.due_at,ARRAY(SELECT d.prerequisite_id::text FROM subtask_dependencies d JOIN subtasks pre ON pre.id=d.prerequisite_id WHERE d.subtask_id=s.id AND d.user_id=s.user_id AND pre.status <> 'done' ORDER BY d.prerequisite_id),t.category FROM subtasks s JOIN tasks t ON (t.id,t.user_id)=(s.task_id,s.user_id) WHERE s.user_id=$1 AND s.deleted_at IS NULL AND t.deleted_at IS NULL AND s.status IN ('todo','active') AND t.status IN ('todo','active') ORDER BY s.id`, o)
	if err != nil {
		return s, err
	}
	s.Jobs, err = pgx.CollectRows(rows, pgx.RowToStructByPos[p.Job])
	if err != nil {
		return s, err
	}
	err = tx.QueryRow(ctx, `SELECT coalesce(max(based_on_version+1),0) FROM plan_revisions WHERE user_id=$1 AND status='approved'`, o).Scan(&s.Base)
	if err != nil {
		return s, err
	}
	rows, err = tx.Query(ctx, `SELECT b.subtask_id::text,b.start_at,b.end_at FROM schedule_blocks b JOIN plan_revisions r ON r.id=b.revision_id WHERE b.user_id=$1 AND r.status='approved' AND b.status='scheduled' AND b.end_at>$2::timestamptz-interval '2 days' AND NOT EXISTS (SELECT 1 FROM plan_revisions n WHERE n.user_id=r.user_id AND n.status='approved' AND n.based_on_version>r.based_on_version AND (n.proposal->>'from')::timestamptz<=b.start_at) ORDER BY b.start_at,b.id`, o, start)
	if err != nil {
		return s, err
	}
	s.Previous, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (p.Block, error) {
		var b p.Block
		e := row.Scan(&b.Job, &b.Start, &b.End)
		b.Start = b.Start.UTC()
		b.End = b.End.UTC()
		return b, e
	})
	return s, err
}
