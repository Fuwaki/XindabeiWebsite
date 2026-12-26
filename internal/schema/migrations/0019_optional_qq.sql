CREATE UNIQUE INDEX users_bound_qq ON users(qq) WHERE qq <> '';
ALTER TABLE users DROP CONSTRAINT users_qq_key;
