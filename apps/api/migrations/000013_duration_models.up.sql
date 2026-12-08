CREATE TABLE duration_models (
 user_id uuid PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
 sample_count bigint NOT NULL CHECK (sample_count >= 2),
 slope double precision NOT NULL,
 intercept double precision NOT NULL,
 trained_at timestamptz NOT NULL
);
