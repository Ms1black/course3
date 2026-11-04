BEGIN;
ALTER TABLE user_preferences ADD COLUMN consent_ai boolean NOT NULL DEFAULT false;
UPDATE user_preferences p SET consent_ai = true FROM ai_consents c WHERE c.user_id=p.user_id AND c.granted_at IS NOT NULL;
DROP TABLE ai_consents;
ALTER TABLE sessions DROP COLUMN kind;
COMMIT;
