ALTER TABLE chat_updates ALTER COLUMN user_id DROP NOT NULL;

ALTER TABLE chat_updates DROP CONSTRAINT chat_updates_pkey;

ALTER TABLE chat_updates
  RENAME COLUMN id TO update_id;

ALTER TABLE chat_updates
    ADD id bigserial PRIMARY KEY;
