ALTER TABLE plan_revisions ADD COLUMN proposal jsonb, ADD COLUMN request_json jsonb;
CREATE UNIQUE INDEX plan_approved_base ON plan_revisions(user_id,based_on_version) WHERE status='approved' AND proposal IS NOT NULL;
