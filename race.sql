CREATE TABLE IF NOT EXISTS races (
    id bigserial PRIMARY KEY,
    title text NOT NULL,
    details text NOT NULL,
    reg_start timestamptz NOT NULL,
    reg_end timestamptz NOT NULL CHECK (reg_end > reg_start),
    minimum smallint NOT NULL CHECK (minimum BETWEEN 1 AND 30),
    maximum smallint NOT NULL CHECK (maximum BETWEEN minimum AND 30),
    fields text[] NOT NULL,
    board boolean NOT NULL
);

CREATE TABLE IF NOT EXISTS race_tracks (
    id bigserial PRIMARY KEY,
    race_id bigint NOT NULL REFERENCES races(id),
    name text NOT NULL,
    unit text NOT NULL,
    ascending boolean NOT NULL,
    revision bigint NOT NULL DEFAULT 0,
    UNIQUE (race_id, name)
);

CREATE TABLE IF NOT EXISTS race_teams (
    id bigserial PRIMARY KEY,
    track_id bigint NOT NULL REFERENCES race_tracks(id),
    name text NOT NULL,
    score numeric(12,3),
    registered_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (track_id, id),
    UNIQUE (track_id, name)
);

CREATE TABLE IF NOT EXISTS race_members (
    track_id bigint NOT NULL,
    team_id bigint NOT NULL,
    user_id bigint NOT NULL REFERENCES users(id),
    position smallint NOT NULL,
    answers text[] NOT NULL,
    withdrawal text NOT NULL DEFAULT '',
    PRIMARY KEY (track_id, user_id),
    UNIQUE (team_id, position),
    FOREIGN KEY (track_id, team_id) REFERENCES race_teams(track_id, id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS race_member_user ON race_members(user_id);
