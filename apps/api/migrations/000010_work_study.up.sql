ALTER TABLE availability_rules DROP CONSTRAINT availability_rules_type_check;
ALTER TABLE availability_rules ADD CONSTRAINT availability_rules_type_check
 CHECK (type IN ('available','sleep','sport','travel','busy','work','study'));
