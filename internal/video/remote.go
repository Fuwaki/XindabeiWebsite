package video

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/aws/signer/v4"
	"smartcar/internal/web"
)

var storeClient = &http.Client{Timeout: 12 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func objectRequest(ctx context.Context, s web.ObjectStore, id, method string, body io.ReadSeeker) (*http.Request, error) {
	if s.Endpoint == "" || !idPattern.MatchString(id) {
		return nil, errors.New("对象存储未配置或视频编号错误")
	}
	base := s.Endpoint
	if !s.VirtualHost {
		base += "/" + s.Bucket
	}
	req, err := http.NewRequestWithContext(ctx, method, base+"/smartcar/videos/"+id+".mp4", nil)
	if err != nil {
		return nil, err
	}
	hash := sha256.New()
	if body != nil {
		n, e := io.Copy(hash, body)
		if e != nil {
			return nil, e
		}
		if _, e = body.Seek(0, io.SeekStart); e != nil {
			return nil, e
		}
		req.Body = io.NopCloser(body)
		req.ContentLength = n
		req.Header.Set("Content-Type", "video/mp4")
	}
	digest := hex.EncodeToString(hash.Sum(nil))
	signer := v4.NewSigner()
	cred := aws.Credentials{AccessKeyID: s.AccessKey, SecretAccessKey: s.SecretKey}
	if method == http.MethodGet {
		req.URL.RawQuery = "X-Amz-Expires=600"
		uri, _, e := signer.PresignHTTP(ctx, cred, req, "UNSIGNED-PAYLOAD", "s3", s.Region, time.Now())
		if e != nil {
			return nil, e
		}
		return http.NewRequestWithContext(ctx, method, uri, nil)
	}
	req.Header.Set("X-Amz-Content-Sha256", digest)
	return req, signer.SignHTTP(ctx, cred, req, digest, "s3", s.Region, time.Now())
}

func remoteAction(ctx context.Context, a *web.App, id, method string, src io.ReadSeeker) error {
	req, err := objectRequest(ctx, a.S3, id, method, src)
	if err != nil {
		return err
	}
	res, err := storeClient.Do(req)
	if err != nil {
		return errors.New("对象存储连接失败")
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("对象存储返回 %d", res.StatusCode)
	}
	if method == http.MethodGet {
		b, e := io.ReadAll(io.LimitReader(res.Body, 16))
		if e != nil || string(b) != "smartcar" {
			return errors.New("对象存储校验失败")
		}
	}
	return nil
}

func testStorage(ctx context.Context, a *web.App) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	id := rand.Text()
	if err := remoteAction(ctx, a, id, "PUT", strings.NewReader("smartcar")); err != nil {
		return err
	}
	err := remoteAction(ctx, a, id, "GET", nil)
	if de := deleteRemote(ctx, a, id); de != nil {
		return de
	}
	return err
}

func storeVideo(ctx context.Context, a *web.App, id, localPath string) (string, error) {
	v, err := limits(ctx, a)
	if err != nil {
		return "", errors.New("无法读取存储设置")
	}
	if v.Storage == "local" {
		return "local", nil
	}
	f, err := os.Open(localPath)
	if err != nil {
		return "", errors.New("无法读取转码结果")
	}
	defer f.Close()
	if err = remoteAction(ctx, a, id, "PUT", f); err != nil {
		return "", errors.New("视频保存至对象存储失败，请联系管理员")
	}
	return "s3", nil
}

func serveRemote(w http.ResponseWriter, r *http.Request, a *web.App, id string) {
	req, err := objectRequest(r.Context(), a.S3, id, "GET", nil)
	if err != nil {
		web.Fail(w, r, 503, "视频存储暂不可用")
		return
	}
	w.Header().Set("Cache-Control", "private,no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	http.Redirect(w, r, req.URL.String(), http.StatusTemporaryRedirect)
}

func deleteRemote(ctx context.Context, a *web.App, id string) error {
	return remoteAction(ctx, a, id, "DELETE", nil)
}

// The trigger also enqueues removals caused by deleting a team.
func CleanRemote(ctx context.Context, a *web.App) {
	if a.S3.Endpoint == "" {
		return
	}
	for ctx.Err() == nil {
		var id string
		err := a.DB.QueryRow(ctx, `UPDATE video_remote_deletes SET retry_at=now()+interval '10 minutes'
 WHERE video_id=(SELECT video_id FROM video_remote_deletes WHERE retry_at<=now() ORDER BY retry_at LIMIT 1 FOR UPDATE SKIP LOCKED) RETURNING video_id`).Scan(&id)
		if err == nil && deleteRemote(ctx, a, id) == nil {
			if _, err = a.DB.Exec(ctx, "DELETE FROM video_remote_deletes WHERE video_id=$1", id); err == nil {
				continue
			}
		}
		select {
		case <-time.After(time.Minute):
		case <-ctx.Done():
			return
		}
	}
}
