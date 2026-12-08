package postgres

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	DB *pgxpool.Pool
}

func (r Repository) Train(ctx context.Context) error {
	_, err := r.DB.Exec(ctx, `
 WITH models AS (
   SELECT user_id, count(*) AS sample_count,
          regr_slope(logged_minutes::double precision, original_minutes::double precision) AS slope,
          regr_intercept(logged_minutes::double precision, original_minutes::double precision) AS intercept
   FROM analysis_duration_dataset
   WHERE status = 'done' AND original_minutes > 0 AND logged_minutes > 0
   GROUP BY user_id
   HAVING min(original_minutes) < max(original_minutes)
 ), removed AS (
   DELETE FROM duration_models AS stored
   WHERE NOT EXISTS (SELECT 1 FROM models WHERE models.user_id = stored.user_id)
 )
 INSERT INTO duration_models (user_id, sample_count, slope, intercept, trained_at)
 SELECT user_id, sample_count, slope, intercept, statement_timestamp() FROM models
 ON CONFLICT (user_id) DO UPDATE SET
   sample_count = excluded.sample_count, slope = excluded.slope,
   intercept = excluded.intercept, trained_at = excluded.trained_at
 WHERE duration_models.trained_at <= excluded.trained_at
   AND (duration_models.sample_count, duration_models.slope, duration_models.intercept)
    IS DISTINCT FROM (excluded.sample_count, excluded.slope, excluded.intercept)`)
	return err
}
