CREATE INDEX chat_updates__chat_id__idx ON chat_updates USING HASH (chat_id);

CREATE INDEX chat_updates__date__idx ON chat_updates USING BTREE (date);
