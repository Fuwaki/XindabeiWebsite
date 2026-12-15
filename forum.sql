CREATE TABLE IF NOT EXISTS forum_posts (
    id bigserial PRIMARY KEY,
    board text NOT NULL CHECK (board IN ('tech','docs')),
    author_id bigint NOT NULL REFERENCES users(id),
    parent_id bigint,
    title text NOT NULL,
    body text NOT NULL CHECK (char_length(body) BETWEEN 1 AND 20000),
    pending boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now(),
    bumped_at timestamptz NOT NULL DEFAULT now(),
    pin smallint CHECK (pin BETWEEN 1 AND 10),
    UNIQUE (board, pin),
    UNIQUE (board, id),
    FOREIGN KEY (board, parent_id) REFERENCES forum_posts(board, id) ON DELETE CASCADE,
    CHECK (pin IS NULL OR (parent_id IS NULL AND NOT pending)),
    CHECK ((parent_id IS NULL AND char_length(title) BETWEEN 1 AND 100)
       OR (parent_id IS NOT NULL AND title = '' AND char_length(body) <= 3000))
);
CREATE INDEX IF NOT EXISTS forum_recent ON forum_posts(board,bumped_at DESC,id DESC)
    WHERE parent_id IS NULL AND NOT pending AND pin IS NULL;
CREATE INDEX IF NOT EXISTS forum_pending ON forum_posts(board,id DESC) WHERE pending;
CREATE INDEX IF NOT EXISTS forum_author ON forum_posts(author_id,board,id DESC);
CREATE INDEX IF NOT EXISTS forum_replies ON forum_posts(parent_id,id);
CREATE TABLE IF NOT EXISTS forum_likes (
    post_id bigint NOT NULL REFERENCES forum_posts(id) ON DELETE CASCADE,
    user_id bigint NOT NULL REFERENCES users(id),
    PRIMARY KEY (post_id,user_id)
);
CREATE TABLE IF NOT EXISTS forum_images (
    post_id bigint NOT NULL REFERENCES forum_posts(id) ON DELETE CASCADE,
    ordinal smallint NOT NULL CHECK(ordinal BETWEEN 1 AND 3),
    data bytea NOT NULL CHECK (octet_length(data)<=786432),
    PRIMARY KEY (post_id,ordinal)
);
ALTER TABLE forum_images ADD COLUMN IF NOT EXISTS thumb bytea CHECK(octet_length(thumb)<=32768);
-- Retain upload usage after deletion to prevent repeated upload/delete cycles.
CREATE TABLE IF NOT EXISTS forum_usage (
    user_id bigint NOT NULL REFERENCES users(id),
    day date NOT NULL DEFAULT current_date,
    bytes integer NOT NULL,
    PRIMARY KEY (day,user_id)
);
CREATE TABLE IF NOT EXISTS forum_filter (
    singleton boolean PRIMARY KEY CHECK(singleton),
    words text NOT NULL
);
INSERT INTO forum_filter VALUES(true,E'刷单\n代考\n代写论文\n代写毕业设计\n赌博\n博彩\n裸聊\n招嫖\n色情\n高利贷\n办假证\n出售银行卡\n出售账号\n网络兼职\n日赚千元\n买卖学分\n代做比赛')
ON CONFLICT DO NOTHING;

