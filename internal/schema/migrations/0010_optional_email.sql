-- Unbound accounts use the same empty address as a new administrator.
CREATE UNIQUE INDEX users_bound_email ON users(email) WHERE email <> '';
ALTER TABLE users DROP CONSTRAINT users_email_key;
ALTER TABLE users ALTER COLUMN email SET DEFAULT '';
