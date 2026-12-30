-- A single undirected relationship per pair; requester identifies the direction.
CREATE TABLE users (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 name text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 64),
 username text NOT NULL UNIQUE CHECK (username ~ '^[a-z0-9_-]{3,32}$'),
 email text NOT NULL UNIQUE,
 bio text NOT NULL DEFAULT '' CHECK (char_length(bio)<=240),
 password_hash bytea NOT NULL
);
CREATE TABLE sessions (
 digest bytea PRIMARY KEY CHECK(octet_length(digest)=32),
 account bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 expires timestamptz NOT NULL
);
CREATE INDEX session_expiry ON sessions(expires);
CREATE TABLE contacts (
 a bigint NOT NULL REFERENCES users(id), b bigint NOT NULL REFERENCES users(id),
 requester bigint NOT NULL, accepted boolean NOT NULL DEFAULT false,
 PRIMARY KEY (a,b), CHECK (a<b AND requester IN(a,b))
);
CREATE INDEX contacts_by_b ON contacts(b);
CREATE TABLE messages (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 sender bigint NOT NULL, recipient bigint NOT NULL,
 a bigint GENERATED ALWAYS AS (least(sender,recipient)) STORED,
 b bigint GENERATED ALWAYS AS (greatest(sender,recipient)) STORED,
 body text NOT NULL CHECK(char_length(body) BETWEEN 1 AND 4000),
 sent timestamptz NOT NULL DEFAULT clock_timestamp(),
 FOREIGN KEY (a,b) REFERENCES contacts(a,b)
);
CREATE INDEX messages_pair ON messages(a,b,id DESC);
