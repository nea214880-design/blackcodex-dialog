ALTER TABLE sessions ADD COLUMN public_id uuid NOT NULL DEFAULT gen_random_uuid();
ALTER TABLE sessions ADD COLUMN created_at timestamptz;
CREATE UNIQUE INDEX sessions_public_id ON sessions(public_id);
CREATE INDEX sessions_account_expiry ON sessions(account, expires);
ALTER TABLE sessions ALTER COLUMN created_at SET DEFAULT now();
