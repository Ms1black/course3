BEGIN;
ALTER TABLE tasks ADD COLUMN deleted_at timestamptz;
ALTER TABLE subtasks ADD COLUMN deleted_at timestamptz;
CREATE INDEX tasks_active_owner ON tasks(user_id,created_at,id) WHERE deleted_at IS NULL;
COMMIT;
