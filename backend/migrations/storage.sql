CREATE TABLE files (
 key text PRIMARY KEY CHECK(key ~ '^[0-9a-f]{64}$'),
 owner_id bigint NOT NULL REFERENCES users(id),
 name text NOT NULL CHECK(char_length(name) BETWEEN 1 AND 180),
 mime text NOT NULL,
 size bigint NOT NULL CHECK(size > 0),
 voice boolean NOT NULL,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX files_owner_date ON files(owner_id,created_at);
