ALTER TABLE pets ADD COLUMN name text NOT NULL DEFAULT 'Питомец'
 CHECK (char_length(name) BETWEEN 1 AND 24 AND name = btrim(name));
