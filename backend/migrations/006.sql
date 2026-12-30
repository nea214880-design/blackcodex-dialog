-- R3 has no reaction timestamps. Select one prior emoji by bytewise C order;
-- do not pretend to know which was added last. Messages and other users survive.
DELETE FROM dm_reactions a USING dm_reactions b
 WHERE a.message_id=b.message_id AND a.account=b.account AND a.emoji COLLATE "C">b.emoji COLLATE "C";
DELETE FROM group_reactions a USING group_reactions b
 WHERE a.message_id=b.message_id AND a.account=b.account AND a.emoji COLLATE "C">b.emoji COLLATE "C";
ALTER TABLE dm_reactions DROP CONSTRAINT dm_reactions_pkey, ADD PRIMARY KEY(message_id,account);
ALTER TABLE group_reactions DROP CONSTRAINT group_reactions_pkey, ADD PRIMARY KEY(message_id,account);
CREATE TABLE reaction_requests (
 account bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 key text NOT NULL CHECK(char_length(key) BETWEEN 16 AND 80),
 is_group boolean NOT NULL,
 message_id bigint NOT NULL,
 emoji text NOT NULL,
 action text NOT NULL,
 made timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(account,key)
);
CREATE INDEX reaction_requests_recent ON reaction_requests(account,made DESC);
CREATE INDEX voice_history_group ON voice_calls (((data->>'targetId')::bigint),created DESC)
 WHERE data->>'kind'='group' AND closed;
