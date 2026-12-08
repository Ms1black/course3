package postgres

import (
	"context"
	c "course3/apps/api/internal/calendar"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct{ DB *pgxpool.Pool }

func manifest(ctx context.Context, tx pgx.Tx, o, revision string, recording bool) ([]c.Event, error) {
	var current bool
	err := tx.QueryRow(ctx, `SELECT coalesce((SELECT id::text=$2 FROM plan_revisions WHERE user_id=$1 AND status='approved' ORDER BY based_on_version DESC LIMIT 1),false)`, o, revision).Scan(&current)
	if err != nil {
		return nil, err
	}
	if !current {
		return nil, c.ErrConflict
	}
	rows, err := tx.Query(ctx, `SELECT b.id::text, CASE WHEN eligible.active THEN s.title ELSE '' END,
 b.start_at, b.end_at, NOT eligible.active, coalesce(l.event_identifier,'')
 FROM schedule_blocks b JOIN subtasks s ON (s.id,s.user_id)=(b.subtask_id,b.user_id)
 JOIN tasks t ON (t.id,t.user_id)=(s.task_id,s.user_id)
 LEFT JOIN calendar_links l ON (l.schedule_block_id,l.user_id)=(b.id,b.user_id)
 CROSS JOIN LATERAL (SELECT b.revision_id::text=$2 AND s.deleted_at IS NULL AND t.deleted_at IS NULL
   AND s.status NOT IN ('done','cancelled') AND t.status NOT IN ('done','cancelled') AS active,
   (s.deleted_at IS NOT NULL OR t.deleted_at IS NOT NULL OR s.status IN ('done','cancelled')
    OR t.status IN ('done','cancelled')) AS terminal) eligible
 WHERE b.user_id=$1 AND ((eligible.active AND (b.start_at>now() OR $3))
   OR (NOT eligible.active AND l.id IS NOT NULL AND (b.start_at>now() OR eligible.terminal)))
 ORDER BY b.start_at,b.id`, o, revision, recording)
	if err != nil {
		return nil, err
	}
	return pgx.AppendRows([]c.Event{}, rows, pgx.RowToStructByPos[c.Event])
}
func (r Repository) Manifest(ctx context.Context, o, id string) (events []c.Event, err error) {
	err = pgx.BeginTxFunc(ctx, r.DB, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error { var e error; events, e = manifest(ctx, tx, o, id, false); return e })
	return
}
func (r Repository) Record(ctx context.Context, o, id string, results []c.Result) error {
	return pgx.BeginTxFunc(ctx, r.DB, pgx.TxOptions{IsoLevel: pgx.Serializable}, func(tx pgx.Tx) error {
		events, e := manifest(ctx, tx, o, id, true)
		if e != nil {
			return e
		}
		valid := map[string]c.Event{}
		for _, b := range events {
			valid[b.Block] = b
		}
		for _, v := range results {
			b, ok := valid[v.Block]
			if !ok {
				return c.ErrConflict
			}
			delete(valid, v.Block)
			if len(v.Event) > 1024 || len(v.Calendar) > 1024 {
				return c.ErrInvalid
			}
			switch v.Status {
			case "removed":
				if !b.Remove {
					return c.ErrInvalid
				}
				_, e = tx.Exec(ctx, "DELETE FROM calendar_links WHERE user_id=$1 AND schedule_block_id=$2", o, v.Block)
			case "synced", "failed", "pending":
				if v.Status == "synced" && (b.Remove || v.Event == "" || v.Calendar == "") {
					return c.ErrInvalid
				}
				_, e = tx.Exec(ctx, `INSERT INTO calendar_links(user_id,schedule_block_id,event_identifier,calendar_identifier,sync_status) VALUES($1,$2,$3,$4,$5) ON CONFLICT(user_id,schedule_block_id) DO UPDATE SET event_identifier=CASE WHEN excluded.sync_status IN ('failed','pending') THEN calendar_links.event_identifier ELSE excluded.event_identifier END,calendar_identifier=CASE WHEN excluded.sync_status IN ('failed','pending') THEN calendar_links.calendar_identifier ELSE excluded.calendar_identifier END,sync_status=excluded.sync_status`, o, v.Block, v.Event, v.Calendar, v.Status)
			default:
				return c.ErrInvalid
			}
			if e != nil {
				return e
			}
		}
		return nil
	})
}
