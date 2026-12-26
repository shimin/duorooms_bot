ALTER TABLE chat_updates ALTER COLUMN user_id SET NOT NULL;

ALTER TABLE chat_updates
    DROP COLUMN id;

ALTER TABLE chat_updates
  RENAME COLUMN update_id TO id;
