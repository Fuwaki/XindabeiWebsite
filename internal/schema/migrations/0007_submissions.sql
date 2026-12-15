ALTER TABLE races
    ADD COLUMN self_submit boolean NOT NULL DEFAULT false,
    ADD COLUMN submit_start timestamptz,
    ADD COLUMN submit_end timestamptz,
    ADD COLUMN submit_limit smallint NOT NULL DEFAULT 3 CHECK (submit_limit BETWEEN 1 AND 20),
    ADD CHECK (NOT self_submit OR (submit_start IS NOT NULL AND submit_end IS NOT NULL AND submit_end > submit_start));

-- Keep pre-migration results as manually recorded attempts.
ALTER TABLE race_teams ADD COLUMN manual_score numeric(12,3),
    ADD COLUMN manual_at timestamptz NOT NULL DEFAULT '-infinity',
    ADD COLUMN current_submission bigint;
UPDATE race_teams SET manual_score = score WHERE score IS NOT NULL;

CREATE TABLE race_submissions (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    team_id bigint NOT NULL REFERENCES race_teams(id) ON DELETE CASCADE,
    video_id text NOT NULL UNIQUE REFERENCES race_videos(id) DEFERRABLE INITIALLY DEFERRED,
    score numeric(12,3) NOT NULL CHECK (score >= 0),
    user_id bigint NOT NULL REFERENCES users(id),
    submitted_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    valid boolean NOT NULL DEFAULT true
);
CREATE INDEX race_submissions_by_team ON race_submissions(team_id, id DESC);
ALTER TABLE race_teams ADD FOREIGN KEY (current_submission) REFERENCES race_submissions(id)
    DEFERRABLE INITIALLY DEFERRED;
