ALTER TABLE ai_analyses ADD COLUMN original_response text;
CREATE TABLE analysis_steps (
 analysis_id uuid NOT NULL REFERENCES ai_analyses(id) ON DELETE CASCADE,
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 original_index integer,
 original_title text,
 original_minutes integer,
 approved_title text,
 approved_minutes integer,
 subtask_id uuid UNIQUE REFERENCES subtasks(id) ON DELETE CASCADE,
 UNIQUE(analysis_id, original_index)
);
CREATE VIEW analysis_duration_dataset AS
SELECT a.user_id,a.id AS analysis_id,a.model_id,f.id AS step_id,f.subtask_id,
 f.original_minutes,f.approved_minutes,s.estimated_minutes AS current_minutes,s.status,
 CASE WHEN f.subtask_id IS NULL THEN 'omitted' WHEN f.original_index IS NULL THEN 'unlinked'
 WHEN (f.original_title,f.original_minutes) IS DISTINCT FROM (f.approved_title,f.approved_minutes)
 THEN 'edited' ELSE 'accepted' END AS decision,
 (SELECT sum(w.duration_minutes) FROM work_logs w WHERE w.user_id=a.user_id AND w.subtask_id=s.id) AS logged_minutes
FROM analysis_steps f JOIN ai_analyses a ON a.id=f.analysis_id
LEFT JOIN subtasks s ON s.id=f.subtask_id AND s.user_id=a.user_id
WHERE a.status='approved' AND a.original_response IS NOT NULL;
