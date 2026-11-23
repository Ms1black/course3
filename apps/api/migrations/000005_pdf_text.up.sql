ALTER TABLE documents ADD COLUMN extracted_text text NOT NULL DEFAULT '' CHECK (octet_length(extracted_text)<=1048576);
