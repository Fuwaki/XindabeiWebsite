package video

import (
	"context"
	"errors"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"smartcar/internal/web"
)

// Cleanup runs a single durable worker. Jobs survive browser disconnects and
// restarts. A lease avoids holding a connection across FFmpeg and object I/O.
func Cleanup(ctx context.Context, a *web.App) {
	if a.VideoDir == "" {
		return
	}
	if err := os.MkdirAll(a.VideoDir, 0700); err != nil {
		log.Printf("无法创建视频目录: %v", err)
		return
	}
	next := time.Time{}
	for ctx.Err() == nil {
		if now := time.Now(); now.After(next) {
			if err := prune(ctx, a); err != nil && ctx.Err() == nil {
				log.Printf("视频清理失败: %v", err)
			}
			next = now.Add(time.Hour)
		}
		busy, err := processNext(ctx, a, transcode)
		if err != nil && ctx.Err() == nil {
			log.Printf("处理视频任务失败: %v", err)
		}
		if busy && err == nil {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
}

func processNext(ctx context.Context, a *web.App, encode func(context.Context, *web.App, string, string) error) (bool, error) {
	var id string
	err := a.DB.QueryRow(ctx, `UPDATE race_videos SET lease_until=now()+interval '32 minutes'
 WHERE id=(SELECT id FROM race_videos WHERE error='' AND NOT complete AND received=total
 AND (lease_until IS NULL OR lease_until<now()) ORDER BY updated_at LIMIT 1 FOR UPDATE SKIP LOCKED)
 RETURNING id`).Scan(&id)
	if err == pgx.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !idPattern.MatchString(id) {
		return false, errors.New("无效的视频编号")
	}
	src := filepath.Join(a.VideoDir, id+".raw")
	tmp := filepath.Join(a.VideoDir, id+".tmp.mp4")
	dst := filepath.Join(a.VideoDir, id+".mp4")
	defer os.Remove(tmp)
	job, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	// A previous process may have stopped after the rename and before commit.
	_ = os.Remove(tmp)
	_ = os.Remove(dst)
	err = encode(job, a, src, tmp)
	message := ""
	storage := "local"
	var size int64
	if err != nil {
		message = err.Error()
	} else if stat, e := os.Stat(tmp); e != nil || stat.Size() == 0 || stat.Size() > maxOutput {
		message = "压缩后的视频大小异常，请缩短视频后重试"
	} else if err = os.Rename(tmp, dst); err != nil {
		message = "无法写入视频文件，请联系管理员"
	} else {
		size = stat.Size()
		if storage, err = storeVideo(job, a, id, dst); err != nil {
			message = "无法保存压缩视频，请稍后重新上传"
		}
	}
	if ctx.Err() != nil {
		release, c := context.WithTimeout(context.Background(), 2*time.Second)
		defer c()
		_, _ = a.DB.Exec(release, "UPDATE race_videos SET lease_until=NULL WHERE id=$1", id)
		return false, ctx.Err()
	}
	if job.Err() != nil {
		message = "视频处理超时，请缩短视频后重试"
	}
	if message != "" {
		size = 0
		storage = "local"
	}
	result, err := a.DB.Exec(ctx, `UPDATE race_videos SET complete=$2,storage=$3,output_bytes=$4,error=$5,
 lease_until=NULL,updated_at=now() WHERE id=$1`, id, message == "", storage, size, message)
	if err != nil {
		return false, err
	}
	_ = os.Remove(src)
	if message != "" || storage == "s3" || result.RowsAffected() == 0 {
		_ = os.Remove(dst)
	}
	if result.RowsAffected() == 0 && storage == "s3" {
		return true, deleteRemote(ctx, a, id)
	}
	return true, nil
}

// RemoveFiles removes local video files after the database deletion commits.
// The database trigger queues S3 deletion and prune retries orphaned files.
func RemoveFiles(dir, id string) {
	if dir == "" || !idPattern.MatchString(id) {
		return
	}
	for _, ext := range []string{".mp4", ".raw", ".tmp.mp4"} {
		_ = os.Remove(filepath.Join(dir, id+ext))
	}
}

func prune(ctx context.Context, a *web.App) error {
	// A linked submission keeps its evidence, even when a newer score wins.
	for {
		rows, err := a.DB.Query(ctx, `DELETE FROM race_videos WHERE id IN (
 SELECT v.id FROM race_videos v WHERE updated_at<now()-interval '24 hours'
 AND (lease_until IS NULL OR lease_until<now())
 AND NOT EXISTS (SELECT 1 FROM race_submissions WHERE video_id=v.id)
 LIMIT 100 FOR UPDATE SKIP LOCKED) RETURNING id`)
		if err != nil {
			return err
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		for _, id := range ids {
			RemoveFiles(a.VideoDir, id)
		}
		if len(ids) < 100 {
			break
		}
	}
	// Team deletion cascades in SQL. Recover leftover local files in bounded
	// batches; ignore all files outside the generated naming convention.
	dir, err := os.Open(a.VideoDir)
	if err != nil {
		return err
	}
	defer dir.Close()
	cutoff := time.Now().Add(-24 * time.Hour)
	for {
		batch, err := dir.ReadDir(128)
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		var ids []string
		stale := map[string]string{}
		for _, entry := range batch {
			name := entry.Name()
			id, suffix, ok := strings.Cut(name, ".")
			if !ok || !idPattern.MatchString(id) || (suffix != "raw" && suffix != "mp4" && suffix != "tmp.mp4") || !entry.Type().IsRegular() {
				continue
			}
			if info, e := entry.Info(); e != nil || info.ModTime().After(cutoff) {
				continue
			}
			ids = append(ids, id)
			stale[name] = id
		}
		if len(ids) == 0 {
			continue
		}
		rows, err := a.DB.Query(ctx, "SELECT id,complete,storage FROM race_videos WHERE id=ANY($1::text[])", ids)
		if err != nil {
			return err
		}
		type fileRow struct {
			ID       string
			Complete bool
			Storage  string
		}
		keep, err := pgx.CollectRows(rows, pgx.RowToStructByPos[fileRow])
		if err != nil {
			return err
		}
		exists := map[string]fileRow{}
		for _, row := range keep {
			exists[row.ID] = row
		}
		for file, id := range stale {
			row, ok := exists[id]
			if !ok || row.Complete && (row.Storage == "s3" || file != id+".mp4") {
				_ = os.Remove(filepath.Join(a.VideoDir, file))
			}
		}
	}
}
