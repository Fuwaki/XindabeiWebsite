CREATE TABLE video_settings (
 singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton),
 kbps integer NOT NULL DEFAULT 5000 CHECK(kbps BETWEEN 300 AND 5000),
 seconds integer NOT NULL DEFAULT 300 CHECK(seconds BETWEEN 1 AND 300),
 storage text NOT NULL DEFAULT 'local' CHECK(storage IN ('local','s3'))
);
INSERT INTO video_settings(singleton) VALUES(true);
CREATE TABLE video_remote_deletes(
 video_id text PRIMARY KEY,
 retry_at timestamptz NOT NULL DEFAULT now()
);
CREATE FUNCTION queue_remote_delete() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF OLD.storage='s3' THEN
  INSERT INTO video_remote_deletes(video_id) VALUES(OLD.id) ON CONFLICT DO NOTHING;
 END IF;
 RETURN OLD;
END
$$;
CREATE TRIGGER remote_cleanup AFTER DELETE ON race_videos FOR EACH ROW EXECUTE FUNCTION queue_remote_delete();
