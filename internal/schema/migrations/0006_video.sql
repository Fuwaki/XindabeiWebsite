-- One random, server-generated ID names a source, a transcode and its final MP4.
-- Only complete=true rows may be attached to a submitted score.
CREATE TABLE race_videos (
 id text PRIMARY KEY,
 storage text NOT NULL DEFAULT 'local',
 team_id bigint NOT NULL REFERENCES race_teams(id) ON DELETE CASCADE,
 total bigint NOT NULL CHECK (total BETWEEN 1 AND 524288000),
 received bigint NOT NULL DEFAULT 0 CHECK (received BETWEEN 0 AND total),
 fingerprint text NOT NULL,
 complete boolean NOT NULL DEFAULT false CHECK (NOT complete OR received=total),
 output_bytes bigint NOT NULL DEFAULT 0 CHECK (output_bytes >= 0),
 error text NOT NULL DEFAULT '',
 lease_until timestamptz,
 updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX race_videos_team ON race_videos(team_id);
CREATE INDEX race_videos_queue ON race_videos(updated_at)
 WHERE NOT complete AND received=total AND error='';
