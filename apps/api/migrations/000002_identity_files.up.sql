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
