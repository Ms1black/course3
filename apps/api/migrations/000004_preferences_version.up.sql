ALTER TABLE user_preferences ADD COLUMN version bigint NOT NULL DEFAULT 1 CHECK(version > 0);
