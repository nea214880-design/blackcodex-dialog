-- Legacy accounts have unknown registration dates, not the migration date.
ALTER TABLE users ADD COLUMN created_at timestamptz, ADD COLUMN avatar_key text;
ALTER TABLE users ALTER COLUMN created_at SET DEFAULT clock_timestamp();
CREATE VIEW public_profiles AS SELECT id,name,username,bio,created_at,
 coalesce('/api/files/'||avatar_key,'') AS avatar FROM users;
-- Keep contact keys: older messages reference the original pair.
ALTER TABLE contacts ADD COLUMN inactive boolean NOT NULL DEFAULT false,
 ADD CONSTRAINT active_only CHECK (NOT (inactive AND accepted));
CREATE TABLE blocked_users (
 account bigint REFERENCES users(id), target bigint REFERENCES users(id),
 PRIMARY KEY(account,target), CHECK(account<>target)
);
ALTER TABLE messages ADD COLUMN file_key text, ADD COLUMN reply_to bigint REFERENCES messages(id),
 ADD COLUMN edited_at timestamptz, ADD COLUMN deleted boolean NOT NULL DEFAULT false,
 ADD COLUMN poll jsonb;
ALTER TABLE group_messages ADD COLUMN file_key text, ADD COLUMN reply_to bigint REFERENCES group_messages(id),
 ADD COLUMN edited_at timestamptz, ADD COLUMN deleted boolean NOT NULL DEFAULT false,
 ADD COLUMN poll jsonb;
CREATE INDEX dm_file ON messages(file_key) WHERE file_key IS NOT NULL;
CREATE INDEX group_file ON group_messages(file_key) WHERE file_key IS NOT NULL;
CREATE INDEX account_avatar ON users(avatar_key) WHERE avatar_key IS NOT NULL;
CREATE TABLE schedules(
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 sender bigint NOT NULL REFERENCES users(id),
 is_group boolean NOT NULL,
 target bigint NOT NULL CHECK(target>0),
 body text NOT NULL CHECK(char_length(body) BETWEEN 1 AND 4000),
 due timestamptz NOT NULL
);
CREATE INDEX schedules_next ON schedules(due,id);
CREATE INDEX schedules_owner ON schedules(sender,is_group,target);
