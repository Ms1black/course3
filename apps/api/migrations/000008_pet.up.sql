CREATE TABLE pets (
 user_id uuid PRIMARY KEY REFERENCES users(id),
 earned integer NOT NULL DEFAULT 0 CHECK (earned >= 0),
 fed integer NOT NULL DEFAULT 0 CHECK (fed BETWEEN 0 AND earned),
 outfit text NOT NULL DEFAULT 'none',
 version bigint NOT NULL DEFAULT 1
);
CREATE TABLE pet_rewards (
 subtask_id uuid PRIMARY KEY,
 user_id uuid NOT NULL,
 FOREIGN KEY(subtask_id,user_id) REFERENCES subtasks(id,user_id)
);
INSERT INTO pet_rewards SELECT id,user_id FROM subtasks WHERE status='done';
INSERT INTO pets(user_id,earned) SELECT user_id,count(*) FROM pet_rewards GROUP BY user_id;

CREATE FUNCTION reward_finished_subtask() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 INSERT INTO pet_rewards(subtask_id,user_id) VALUES(NEW.id,NEW.user_id) ON CONFLICT DO NOTHING;
 IF FOUND THEN
  INSERT INTO pets(user_id,earned,version) VALUES(NEW.user_id,1,2)
  ON CONFLICT(user_id) DO UPDATE SET earned=pets.earned+1, version=pets.version+1;
 END IF;
 RETURN NEW;
END;
$$;
CREATE TRIGGER reward_finished_subtask AFTER INSERT OR UPDATE OF status ON subtasks
FOR EACH ROW WHEN (NEW.status='done') EXECUTE FUNCTION reward_finished_subtask();
