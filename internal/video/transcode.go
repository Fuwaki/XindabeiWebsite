package video

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"

	"smartcar/internal/web"
)

type metadata struct {
	Streams []struct {
		Codec         string `json:"codec_name"`
		Width, Height int
		Duration      string
	} `json:"streams"`
	Format struct{ Duration string }
}

// Only local ISO BMFF containers are accepted. External track references stay
// disabled. Keep credentials out of child processes and cap diagnostic output.
func mediaCommand(ctx context.Context, tool string, args ...string) *exec.Cmd {
	c := exec.CommandContext(ctx, tool, args...)
	c.Env = []string{"PATH=" + os.Getenv("PATH"), "LANG=C"}
	return c
}

func mediaInfo(parent context.Context, path string) (float64, error) {
	ctx, cancel := context.WithTimeout(parent, 20*time.Second)
	defer cancel()
	c := mediaCommand(ctx, "ffprobe", "-v", "error", "-max_alloc", "67108864", "-protocol_whitelist", "file", "-f", "mov", "-enable_drefs", "0", "-select_streams", "v:0", "-show_entries", "stream=width,height,codec_name,duration:format=duration", "-of", "json", path)
	var data bytes.Buffer
	c.Stdout = &data
	var m metadata
	if c.Run() != nil || json.Unmarshal(data.Bytes(), &m) != nil || len(m.Streams) != 1 {
		return 0, errors.New("无法读取视频，请使用 MP4 或 MOV")
	}
	v := m.Streams[0]
	if v.Codec != "h264" && v.Codec != "hevc" {
		return 0, errors.New("请上传 H.264 或 H.265 编码的视频")
	}
	if v.Width < 2 || v.Height < 2 || v.Width > 4096 || v.Height > 4096 || v.Width*v.Height > 2304000 {
		return 0, errors.New("视频分辨率过高，请选择 1080p 或更低分辨率")
	}
	d, err := strconv.ParseFloat(m.Format.Duration, 64)
	if err != nil || d <= 0 || math.IsNaN(d) || math.IsInf(d, 0) {
		return 0, errors.New("无法读取视频时长")
	}
	if videoDuration, err := strconv.ParseFloat(v.Duration, 64); err == nil && videoDuration > d {
		d = videoDuration
	}
	return d, nil
}

func transcode(ctx context.Context, a *web.App, src, dst string) error {
	v, err := limits(ctx, a)
	if err != nil {
		return errors.New("获取视频限制失败")
	}
	return encode(ctx, v, src, dst)
}

func encode(parent context.Context, v settings, src, dst string) error {
	ctx, cancel := context.WithTimeout(parent, 15*time.Minute)
	defer cancel()
	src, e1 := filepath.Abs(src)
	dst, e2 := filepath.Abs(dst)
	if e1 != nil || e2 != nil || src == dst {
		return errors.New("视频路径无效")
	}
	duration, err := mediaInfo(ctx, src)
	if err != nil {
		return err
	}
	tooLong := fmt.Errorf("视频时长不能超过 %d 秒", v.Seconds)
	if duration > float64(v.Seconds) {
		return tooLong
	}
	// Reserve headroom for AAC and MP4 overhead. Validate the complete output
	// including audio, headers and metadata against the configured bitrate.
	rate := (v.Kbps - 80) * 85 / 100
	vf := "fps=25,scale=w='min(iw,if(gte(iw,ih),1280,720))':h='min(ih,if(gte(iw,ih),720,1280))':force_original_aspect_ratio=decrease:force_divisible_by=2,format=yuv420p"
	c := mediaCommand(ctx, "ffmpeg", "-nostdin", "-hide_banner", "-v", "error", "-xerror", "-n", "-max_alloc", "67108864",
		"-protocol_whitelist", "file", "-f", "mov", "-enable_drefs", "0", "-threads", "1", "-i", src,
		"-map", "0:v:0", "-map", "0:a:0?", "-map_metadata", "-1", "-map_chapters", "-1", "-sn", "-dn",
		"-filter_threads", "1", "-vf", vf, "-c:v", "libx264", "-threads", "1", "-preset", "veryfast", "-tune", "zerolatency", "-crf", "25",
		"-maxrate", fmt.Sprint(rate, "k"), "-bufsize", fmt.Sprint(rate/2, "k"),
		"-c:a", "aac", "-b:a", "64k", "-ac", "1", "-ar", "44100", "-t", strconv.Itoa(v.Seconds+1), "-fs", strconv.Itoa(maxOutput),
		"-movflags", "+faststart", "-f", "mp4", dst)
	if err = c.Run(); err != nil {
		return errors.New("视频压缩失败，请检查视频文件或联系管理员")
	}
	actual, err := mediaInfo(ctx, dst)
	if err != nil {
		return err
	}
	if actual > float64(v.Seconds)+0.05 {
		return tooLong
	}
	stat, err := os.Stat(dst)
	if err != nil || stat.Size() >= maxOutput || actual+0.5 < duration || float64(stat.Size()*8) > actual*float64(v.Kbps*1000) {
		return errors.New("压缩结果不完整或码率超限，请使用较低分辨率重试")
	}
	return nil
}
