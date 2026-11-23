BEGIN;
UPDATE documents SET parse_status='pending';
ALTER TABLE documents DROP COLUMN extracted_text;
COMMIT;
