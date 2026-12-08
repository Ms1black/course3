ALTER TABLE availability_rules DROP CONSTRAINT availability_rules_type_check;
UPDATE availability_rules SET type='busy' WHERE type IN ('work','study');
ALTER TABLE availability_rules ADD CONSTRAINT availability_rules_type_check
 CHECK (type IN ('available','sleep','sport','travel','busy'));
