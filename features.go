package main

import (
	"errors"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"smartcar/internal/web"
)

func configureFeatures(a *web.App) error {
	switch strings.ToLower(os.Getenv("FORUM_ENABLED")) {
	case "true":
		a.ForumEnabled = true
	case "false", "":
		a.ForumEnabled = false
	default:
		return errors.New("FORUM_ENABLED 必须为 true 或 false")
	}
	a.VideoDir = os.Getenv("VIDEO_DIR")
	if a.VideoDir == "" {
		if state := os.Getenv("STATE_DIRECTORY"); state != "" {
			a.VideoDir = filepath.Join(state, "videos")
		} else {
			a.VideoDir = filepath.Join(".local", "videos")
		}
	}
	a.VideoQuotaMiB = 10240
	if v := os.Getenv("VIDEO_QUOTA_MIB"); v != "" {
		n, e := strconv.ParseInt(v, 10, 64)
		if e != nil || n < 700 || n > 1<<30 {
			return errors.New("VIDEO_QUOTA_MIB 请填 700 到 1073741824 的整数")
		}
		a.VideoQuotaMiB = n
	}
	s := web.ObjectStore{Endpoint: strings.TrimSuffix(os.Getenv("S3_ENDPOINT"), "/"), Region: os.Getenv("S3_REGION"), Bucket: os.Getenv("S3_BUCKET"), AccessKey: os.Getenv("S3_ACCESS_KEY"), SecretKey: os.Getenv("S3_SECRET_KEY")}
	if s.Endpoint == "" && s.AccessKey == "" && s.SecretKey == "" && s.Bucket == "" {
		return nil
	}
	u, err := url.Parse(s.Endpoint)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || strings.ContainsAny(s.Endpoint, "; *'?#") ||
		(u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "localhost" || net.ParseIP(u.Hostname()).IsLoopback()))) {
		return errors.New("S3_ENDPOINT 请填写 HTTPS 服务地址，使用本机 MinIO 时可用 HTTP 回环地址")
	}
	if s.Region == "" {
		s.Region = "us-east-1"
	}
	if !regexp.MustCompile("^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$").MatchString(s.Bucket) || s.AccessKey == "" || s.SecretKey == "" {
		return errors.New("请配置有效的 S3_BUCKET、S3_ACCESS_KEY 和 S3_SECRET_KEY")
	}
	switch os.Getenv("S3_STYLE") {
	case "", "path":
	case "virtual":
		if net.ParseIP(u.Hostname()) != nil || u.Scheme != "https" || strings.Contains(s.Bucket, ".") {
			return errors.New("虚拟主机模式请使用 HTTPS 域名和不含点的桶名")
		}
		s.VirtualHost = true
		u.Host = s.Bucket + "." + u.Host
		s.Endpoint = u.String()
	default:
		return errors.New("S3_STYLE 应为 path 或 virtual")
	}
	a.S3 = s
	return nil
}
