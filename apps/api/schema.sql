BEGIN;
CREATE TABLE users (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 email text NOT NULL UNIQUE CHECK (length(email) BETWEEN 3 AND 254),
 password_hash text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);
-- Singleton row is locked in the owner bootstrap transaction.
CREATE TABLE owner_bootstrap (
 singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
 user_id uuid UNIQUE REFERENCES users(id)
);
INSERT INTO owner_bootstrap(singleton) VALUES (true);
CREATE TABLE user_preferences (
 user_id uuid PRIMARY KEY REFERENCES users(id),
 timezone text NOT NULL,
 day_max_minutes integer NOT NULL CHECK (day_max_minutes BETWEEN 5 AND 1440),
 buffer_minutes integer NOT NULL CHECK (buffer_minutes BETWEEN 0 AND 1435),
 default_min_block integer NOT NULL DEFAULT 5 CHECK (default_min_block >= 5),
 quiet_hours jsonb NOT NULL DEFAULT '[]',
 consent_ai boolean NOT NULL DEFAULT false,
 CHECK (buffer_minutes < day_max_minutes)
);
CREATE TABLE sessions (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 user_id uuid NOT NULL REFERENCES users(id),
 token_hash bytea NOT NULL UNIQUE,
 expires_at timestamptz NOT NULL,
 revoked_at timestamptz,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX sessions_user ON sessions(user_id, expires_at);
CREATE TABLE tasks (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 user_id uuid NOT NULL REFERENCES users(id),
 title text NOT NULL CHECK (length(title) BETWEEN 1 AND 500),
 description text NOT NULL DEFAULT '',
 category text NOT NULL DEFAULT '',
 due_at timestamptz,
 priority integer NOT NULL DEFAULT 0 CHECK (priority BETWEEN 0 AND 5),
 status text NOT NULL DEFAULT 'todo' CHECK (status IN ('todo','active','done','cancelled')),
 version bigint NOT NULL DEFAULT 1 CHECK (version > 0),
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE (id,user_id)
);
CREATE INDEX tasks_user_due ON tasks(user_id,due_at);
CREATE TABLE subtasks (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 user_id uuid NOT NULL REFERENCES users(id),
 task_id uuid NOT NULL,
 title text NOT NULL CHECK (length(title) BETWEEN 1 AND 500),
 estimated_minutes integer NOT NULL CHECK (estimated_minutes >= 5),
 remaining_minutes integer NOT NULL CHECK (remaining_minutes >= 0),
 splittable boolean NOT NULL DEFAULT true,
 status text NOT NULL DEFAULT 'todo' CHECK (status IN ('todo','active','done','cancelled')),
 position integer NOT NULL DEFAULT 0,
 UNIQUE (id,user_id),
 FOREIGN KEY (task_id,user_id) REFERENCES tasks(id,user_id) ON DELETE CASCADE
);
CREATE INDEX subtasks_user_task ON subtasks(user_id,task_id);
CREATE TABLE subtask_dependencies (
 user_id uuid NOT NULL REFERENCES users(id),
 subtask_id uuid NOT NULL,
 prerequisite_id uuid NOT NULL,
 PRIMARY KEY (subtask_id,prerequisite_id),
 CHECK (subtask_id <> prerequisite_id),
 FOREIGN KEY (subtask_id,user_id) REFERENCES subtasks(id,user_id) ON DELETE CASCADE,
 FOREIGN KEY (prerequisite_id,user_id) REFERENCES subtasks(id,user_id) ON DELETE CASCADE
);
CREATE INDEX dependencies_user ON subtask_dependencies(user_id);
CREATE TABLE documents (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 user_id uuid NOT NULL REFERENCES users(id),
 task_id uuid NOT NULL,
 filename_display text NOT NULL,
 storage_key uuid NOT NULL UNIQUE DEFAULT gen_random_uuid(),
 media_type text NOT NULL,
 size_bytes bigint NOT NULL CHECK (size_bytes > 0),
 sha256 bytea NOT NULL CHECK (octet_length(sha256)=32),
 parse_status text NOT NULL DEFAULT 'pending' CHECK (parse_status IN ('pending','ready','unsupported','failed')),
 UNIQUE (id,user_id),
 FOREIGN KEY (task_id,user_id) REFERENCES tasks(id,user_id) ON DELETE CASCADE
);
CREATE INDEX documents_user_task ON documents(user_id,task_id);
CREATE TABLE ai_analyses (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 user_id uuid NOT NULL REFERENCES users(id),
 task_id uuid NOT NULL,
 model_id text NOT NULL,
 schema_version integer NOT NULL CHECK (schema_version > 0),
 status text NOT NULL CHECK (status IN ('pending','review','approved','failed')),
 result_json jsonb,
 consent_at timestamptz NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 FOREIGN KEY (task_id,user_id) REFERENCES tasks(id,user_id) ON DELETE CASCADE
);
CREATE INDEX analyses_user_task ON ai_analyses(user_id,task_id);
CREATE TABLE availability_rules (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 user_id uuid NOT NULL REFERENCES users(id),
 recurrence_rule text NOT NULL,
 start_local time NOT NULL,
 end_local time NOT NULL,
 timezone text NOT NULL,
 type text NOT NULL CHECK (type IN ('available','work','study','sleep','sport','travel','busy')),
 CHECK (start_local <> end_local)
);
CREATE INDEX availability_user ON availability_rules(user_id);
CREATE TABLE busy_blocks (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 user_id uuid NOT NULL REFERENCES users(id),
 start_at timestamptz NOT NULL,
 end_at timestamptz NOT NULL,
 type text NOT NULL,
 protected boolean NOT NULL DEFAULT true,
 CHECK (end_at > start_at)
);
CREATE INDEX busy_user_time ON busy_blocks(user_id,start_at,end_at);
CREATE TABLE plan_revisions (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 user_id uuid NOT NULL REFERENCES users(id),
 status text NOT NULL DEFAULT 'proposal' CHECK (status IN ('proposal','approved','rejected','infeasible')),
 based_on_version bigint NOT NULL DEFAULT 0,
 created_at timestamptz NOT NULL DEFAULT now(),
 approved_at timestamptz,
 idempotency_key text,
 UNIQUE (id,user_id),
 UNIQUE (user_id,idempotency_key),
 CHECK ((status = 'approved') = (approved_at IS NOT NULL))
);
CREATE INDEX revisions_user_time ON plan_revisions(user_id,created_at);
CREATE TABLE schedule_blocks (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 user_id uuid NOT NULL REFERENCES users(id),
 revision_id uuid NOT NULL,
 subtask_id uuid NOT NULL,
 start_at timestamptz NOT NULL,
 end_at timestamptz NOT NULL,
 status text NOT NULL DEFAULT 'scheduled' CHECK (status IN ('scheduled','done','cancelled')),
 UNIQUE (id,user_id),
 CHECK (end_at >= start_at + interval '5 minutes'),
 FOREIGN KEY (revision_id,user_id) REFERENCES plan_revisions(id,user_id),
 FOREIGN KEY (subtask_id,user_id) REFERENCES subtasks(id,user_id)
);
CREATE INDEX schedule_user_time ON schedule_blocks(user_id,start_at,end_at);
CREATE TABLE work_logs (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 user_id uuid NOT NULL REFERENCES users(id),
 subtask_id uuid NOT NULL,
 duration_minutes integer NOT NULL CHECK (duration_minutes BETWEEN 1 AND 1440),
 created_at timestamptz NOT NULL DEFAULT now(),
 context text NOT NULL DEFAULT '',
 FOREIGN KEY (subtask_id,user_id) REFERENCES subtasks(id,user_id)
);
CREATE INDEX work_logs_user_time ON work_logs(user_id,created_at);
CREATE TABLE calendar_links (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 user_id uuid NOT NULL REFERENCES users(id),
 schedule_block_id uuid NOT NULL,
 event_identifier text NOT NULL,
 calendar_identifier text NOT NULL,
 sync_status text NOT NULL CHECK (sync_status IN ('pending','synced','failed')),
 last_applied_hash text,
 UNIQUE (user_id,schedule_block_id),
 FOREIGN KEY (schedule_block_id,user_id) REFERENCES schedule_blocks(id,user_id)
);
CREATE TABLE backup_runs (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 created_at timestamptz NOT NULL DEFAULT now(),
 completed_at timestamptz,
 status text NOT NULL CHECK (status IN ('running','complete','failed')),
 manifest_key text NOT NULL
);
COMMIT;

BEGIN;
ALTER TABLE sessions ADD COLUMN kind text NOT NULL DEFAULT 'web' CHECK (kind IN ('web','native'));
CREATE TABLE ai_consents (
 user_id uuid PRIMARY KEY REFERENCES users(id),
 granted_at timestamptz
);
INSERT INTO ai_consents(user_id,granted_at) SELECT user_id,now() FROM user_preferences WHERE consent_ai;
-- Consent is available before the full preferences/onboarding module exists.
ALTER TABLE user_preferences DROP COLUMN consent_ai;
COMMIT;

BEGIN;
ALTER TABLE tasks ADD COLUMN deleted_at timestamptz;
ALTER TABLE subtasks ADD COLUMN deleted_at timestamptz;
CREATE INDEX tasks_active_owner ON tasks(user_id,created_at,id) WHERE deleted_at IS NULL;
COMMIT;
ALTER TABLE user_preferences ADD COLUMN version bigint NOT NULL DEFAULT 1 CHECK(version > 0);
ALTER TABLE documents ADD COLUMN extracted_text text NOT NULL DEFAULT '' CHECK (octet_length(extracted_text)<=1048576);
ALTER TABLE ai_analyses ADD COLUMN version bigint NOT NULL DEFAULT 1 CHECK(version>0);

ALTER TABLE tasks ADD COLUMN discarded boolean NOT NULL DEFAULT false CHECK (NOT discarded OR deleted_at IS NOT NULL);
