ALTER TABLE tasks ADD COLUMN discarded boolean NOT NULL DEFAULT false CHECK (NOT discarded OR deleted_at IS NOT NULL);
