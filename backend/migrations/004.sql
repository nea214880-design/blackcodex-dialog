-- Existing rows remain ordinary messages. No rewrite of old attachments.
ALTER TABLE messages ADD COLUMN sticker text CHECK(sticker IS NULL OR
 (NOT deleted AND file_key IS NULL AND poll IS NULL AND sticker ~ '^line-[a-z]{2,20}$'));
ALTER TABLE group_messages ADD COLUMN sticker text CHECK(sticker IS NULL OR
 (NOT deleted AND file_key IS NULL AND poll IS NULL AND sticker ~ '^line-[a-z]{2,20}$'));
CREATE TABLE dm_reactions(
 message_id bigint NOT NULL REFERENCES messages(id) ON DELETE CASCADE,
 account bigint NOT NULL REFERENCES users(id),
 emoji text NOT NULL CHECK(char_length(emoji) BETWEEN 1 AND 32),
 PRIMARY KEY(message_id,account,emoji)
);
CREATE TABLE group_reactions(
 message_id bigint NOT NULL REFERENCES group_messages(id) ON DELETE CASCADE,
 account bigint NOT NULL REFERENCES users(id),
 emoji text NOT NULL CHECK(char_length(emoji) BETWEEN 1 AND 32),
 PRIMARY KEY(message_id,account,emoji)
);
