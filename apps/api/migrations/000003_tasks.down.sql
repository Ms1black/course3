BEGIN;
-- Refuse a rollback that would silently resurrect archived data.
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM tasks WHERE deleted_at IS NOT NULL)
 OR EXISTS(SELECT 1 FROM subtasks WHERE deleted_at IS NOT NULL) THEN
  RAISE EXCEPTION 'Cannot remove archive metadata while archived rows exist';
 END IF;
END $$;
DROP INDEX tasks_active_owner;
ALTER TABLE subtasks DROP COLUMN deleted_at;
ALTER TABLE tasks DROP COLUMN deleted_at;
COMMIT;
