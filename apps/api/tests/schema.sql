-- Run against an empty, migrated test database; never retains test data.
BEGIN;
DO $$
DECLARE
 a uuid := gen_random_uuid();
 b uuid := gen_random_uuid();
 task uuid := gen_random_uuid();
BEGIN
 INSERT INTO users(id,email,password_hash) VALUES
 (a,a::text || '@test.invalid','not-an-auth-credential'),
 (b,b::text || '@test.invalid','not-an-auth-credential');
 INSERT INTO tasks(id,user_id,title) VALUES(task,a,'Schema integration fixture');
 BEGIN
  INSERT INTO subtasks(user_id,task_id,title,estimated_minutes,remaining_minutes)
  VALUES(b,task,'Cross-tenant child',5,5);
  RAISE EXCEPTION 'Cross-tenant foreign key was not enforced';
 EXCEPTION WHEN foreign_key_violation THEN NULL;
 END;
 BEGIN
  INSERT INTO subtasks(user_id,task_id,title,estimated_minutes,remaining_minutes)
  VALUES(a,task,'Negative estimate',-1,5);
  RAISE EXCEPTION 'Negative estimate was accepted';
 EXCEPTION WHEN check_violation THEN NULL;
 END;
 BEGIN
  INSERT INTO busy_blocks(user_id,start_at,end_at,type)
  VALUES(a,now(),now() - interval '1 minute','test');
  RAISE EXCEPTION 'Reversed interval was accepted';
 EXCEPTION WHEN check_violation THEN NULL;
 END;
 BEGIN
  INSERT INTO plan_revisions(user_id,status) VALUES(a,'approved');
  RAISE EXCEPTION 'Approval without timestamp was accepted';
 EXCEPTION WHEN check_violation THEN NULL;
 END;
END $$;
ROLLBACK;
