-- Existing topics remain regular posts on upgrade.
ALTER TABLE forum_posts ADD COLUMN IF NOT EXISTS announcement boolean NOT NULL DEFAULT false
    CHECK (NOT announcement OR (board = 'docs' AND parent_id IS NULL));
CREATE INDEX IF NOT EXISTS forum_announcements ON forum_posts(created_at DESC, id DESC)
    WHERE announcement AND NOT pending;
