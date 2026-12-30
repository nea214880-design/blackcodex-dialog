-- Existing accounts retain access without falsely claiming email verification.
ALTER TABLE users ADD COLUMN email_verification_state text NOT NULL DEFAULT 'legacy';
ALTER TABLE users ALTER COLUMN email_verification_state DROP DEFAULT;
ALTER TABLE users ADD COLUMN email_verified_at timestamptz;
ALTER TABLE users ADD COLUMN password_changed_at timestamptz NOT NULL DEFAULT clock_timestamp();
ALTER TABLE users ADD CONSTRAINT users_email_verification_state_check CHECK (
 (email_verification_state IN ('legacy','operator') AND email_verified_at IS NULL)
 OR (email_verification_state='verified' AND email_verified_at IS NOT NULL)
);
CREATE TABLE pending_registrations (
 email text PRIMARY KEY CHECK(octet_length(email)<=254),
 username text NOT NULL UNIQUE CHECK(username ~ '^[a-z0-9_-]{3,32}$'),
 name text NOT NULL CHECK(char_length(name) BETWEEN 1 AND 64),
 password_hash bytea NOT NULL CHECK(octet_length(password_hash)=60),
 token_digest bytea NOT NULL UNIQUE CHECK(octet_length(token_digest)=32),
 token_expires timestamptz NOT NULL,
 expires timestamptz NOT NULL,
 last_sent timestamptz NOT NULL,
 CHECK(token_expires<=expires)
);
CREATE INDEX pending_registration_expiry ON pending_registrations(expires);
CREATE TABLE password_reset_tokens (
 account bigint PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
 token_digest bytea NOT NULL UNIQUE CHECK(octet_length(token_digest)=32),
 expires timestamptz NOT NULL,
 last_sent timestamptz NOT NULL
);
CREATE INDEX password_reset_expiry ON password_reset_tokens(expires);
CREATE TABLE auth_rate_limits (
 scope text NOT NULL CHECK(octet_length(scope)<=64),
 key_digest bytea NOT NULL CHECK(octet_length(key_digest)=32),
 expires timestamptz NOT NULL,
 used integer NOT NULL CHECK(used BETWEEN 1 AND 10000),
 PRIMARY KEY(scope,key_digest)
);
CREATE INDEX auth_rate_expiry ON auth_rate_limits(expires);
-- Every reserved attempt counts, even when delivery is ambiguous or fails.
CREATE TABLE auth_mail_attempts (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 attempted_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 claimed boolean NOT NULL DEFAULT false
);
CREATE INDEX auth_mail_attempt_time ON auth_mail_attempts(attempted_at);
