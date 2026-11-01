BEGIN;
DROP TABLE backup_runs, calendar_links, work_logs, schedule_blocks, plan_revisions,
 busy_blocks, availability_rules, ai_analyses, documents, subtask_dependencies,
 subtasks, tasks, sessions, user_preferences, owner_bootstrap, users;
COMMIT;
