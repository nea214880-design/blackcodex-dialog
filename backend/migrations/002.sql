-- Additive migration. Preserve all v1 identities, sessions, friendships and DMs.
CREATE TABLE dm_reads (
 account bigint NOT NULL REFERENCES users(id),
 peer bigint NOT NULL REFERENCES users(id),
 seen bigint NOT NULL CHECK(seen > 0),
 PRIMARY KEY(account,peer), CHECK(account <> peer)
);
-- No reliable read receipts exist in v1. Don't turn the entire archive into alerts.
INSERT INTO dm_reads(account,peer,seen)
 SELECT recipient,sender,max(id) FROM messages GROUP BY recipient,sender;

CREATE TABLE dialog_groups (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 name text NOT NULL CHECK(char_length(name) BETWEEN 1 AND 64),
 owner_id bigint REFERENCES users(id),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 archived_at timestamptz,
 CHECK ((archived_at IS NULL) = (owner_id IS NOT NULL))
);
CREATE TABLE group_members (
 group_id bigint NOT NULL REFERENCES dialog_groups(id),
 account bigint NOT NULL REFERENCES users(id),
 joined_after bigint NOT NULL DEFAULT 0 CHECK(joined_after >= 0),
 seen bigint NOT NULL DEFAULT 0 CHECK(seen >= joined_after),
 PRIMARY KEY(group_id,account)
);
CREATE INDEX member_groups ON group_members(account,group_id);
-- Every active group's sole owner must actually be a member at commit.
ALTER TABLE dialog_groups ADD CONSTRAINT active_owner
 FOREIGN KEY(id,owner_id) REFERENCES group_members(group_id,account)
 DEFERRABLE INITIALLY DEFERRED;
CREATE TABLE group_messages (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 group_id bigint NOT NULL REFERENCES dialog_groups(id),
 sender bigint NOT NULL REFERENCES users(id),
 body text NOT NULL CHECK(char_length(body) BETWEEN 1 AND 4000),
 sent timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX group_history ON group_messages(group_id,id DESC);
