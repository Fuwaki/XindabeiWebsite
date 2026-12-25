-- An assignment may be revoked. A decision must outlive the video and team.
CREATE TABLE race_review_tracks (
    user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    track_id bigint NOT NULL REFERENCES race_tracks(id) ON DELETE CASCADE,
    assigned boolean NOT NULL DEFAULT false,
    reviewed boolean NOT NULL DEFAULT false,
    PRIMARY KEY (user_id, track_id)
);

INSERT INTO race_review_tracks(user_id,track_id,reviewed)
SELECT DISTINCT x.reviewed_by,g.track_id,true
FROM race_submissions x JOIN race_teams g ON g.id=x.team_id
WHERE x.reviewed_by IS NOT NULL;

-- Keep prior grants for existing tracks, not future competitions.
INSERT INTO race_review_tracks(user_id,track_id,assigned)
SELECT p.user_id,t.id,true FROM user_permissions p CROSS JOIN race_tracks t
WHERE p.permission='race.review' AND p.allowed
ON CONFLICT (user_id,track_id) DO UPDATE SET assigned=true;

CREATE FUNCTION can_review_track(uid bigint, tid bigint) RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT NOT EXISTS (SELECT FROM race_members WHERE user_id=uid AND track_id=tid)
 AND (EXISTS (SELECT FROM users WHERE id=uid AND role='root')
      OR EXISTS (SELECT FROM race_review_tracks WHERE user_id=uid AND track_id=tid AND assigned))
$$;

-- Preserve existing scoring operators' delete capability on upgrade only.
INSERT INTO permission_defaults(permission,allowed) VALUES('race.delete',false) ON CONFLICT DO NOTHING;
INSERT INTO user_permissions(user_id,permission,allowed)
SELECT user_id,'race.delete',true FROM user_permissions WHERE permission='race.score' AND allowed
ON CONFLICT DO NOTHING;
