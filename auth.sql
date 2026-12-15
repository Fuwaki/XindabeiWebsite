CREATE TABLE IF NOT EXISTS sessions (
 token_hash bytea PRIMARY KEY,
 user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 expires_at timestamptz NOT NULL
);
CREATE INDEX IF NOT EXISTS sessions_user ON sessions(user_id);
CREATE INDEX IF NOT EXISTS sessions_expire ON sessions(expires_at);
CREATE TABLE IF NOT EXISTS mail_settings(
 singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
 enabled boolean NOT NULL DEFAULT false,
 verify boolean NOT NULL DEFAULT false,
 host text NOT NULL DEFAULT '',
 port integer NOT NULL DEFAULT 465,
 mode text NOT NULL DEFAULT 'tls',
 sender text NOT NULL DEFAULT '',
 username text NOT NULL DEFAULT '',
 secret bytea NOT NULL DEFAULT ''::bytea
);
INSERT INTO mail_settings(singleton) VALUES(true) ON CONFLICT DO NOTHING;

CREATE TABLE IF NOT EXISTS mail_queue(
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 recipient text NOT NULL,
 subject text NOT NULL,
 body text NOT NULL,
 due timestamptz NOT NULL DEFAULT now(),
 attempts integer NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS mail_due ON mail_queue(due) WHERE attempts < 24;
