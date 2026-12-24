-- Only replace a selected attempt with a newer eligible one at the same score.
WITH latest AS (
    SELECT g.id, max(x.id) AS submission
    FROM race_teams g
    JOIN race_tracks t ON t.id = g.track_id
    JOIN races r ON r.id = t.race_id
    JOIN race_submissions x ON x.team_id = g.id
    WHERE r.xinda AND x.valid AND x.submitted_at >= g.manual_at
      AND x.score = g.score AND x.id > g.current_submission
    GROUP BY g.id
), changed AS (
    UPDATE race_teams g SET current_submission = latest.submission
    FROM latest WHERE g.id = latest.id
    RETURNING g.track_id
)
UPDATE race_tracks SET revision = revision + 1
WHERE id IN (SELECT track_id FROM changed);
