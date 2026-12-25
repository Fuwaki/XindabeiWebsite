package video

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestVideoCompression(t *testing.T) {
	for _, tool := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " missing")
		}
	}
	dir := t.TempDir()
	in, out := filepath.Join(dir, "source.raw"), filepath.Join(dir, "out.mp4")
	cmd := mediaCommand(t.Context(), "ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=size=1280x720:rate=30:duration=3", "-f", "lavfi", "-i", "sine=duration=3", "-threads", "1", "-c:v", "libx264", "-preset", "ultrafast", "-c:a", "aac", "-f", "mp4", in)
	if data, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(data))
	}
	if err := encode(t.Context(), settings{Seconds: 2, Kbps: 1000}, in, out); err == nil || !strings.Contains(err.Error(), "时长") {
		t.Fatal("expected duration limit", err)
	}
	if err := encode(t.Context(), settings{Seconds: 3, Kbps: 1000}, in, out); err != nil {
		t.Fatal(err)
	}
	s, err := os.Stat(out)
	if err != nil || s.Size() > 375000 {
		t.Fatal("output exceeded 1 Mbps", err, s)
	}
	t.Log("compressed bytes", s.Size())
}

func TestShortVideoSizeError(t *testing.T) {
	for _, tool := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " missing")
		}
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "short.mp4")
	cmd := mediaCommand(t.Context(), "ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=size=1280x720:rate=25:duration=0.04", "-threads", "1", "-c:v", "libx264", src)
	if data, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(data))
	}
	err := encode(t.Context(), settings{Seconds: 3, Kbps: 300}, src, filepath.Join(dir, "out.mp4"))
	if err == nil || !strings.Contains(err.Error(), "视频时长 0.04 秒，压缩后 ") || !strings.Contains(err.Error(), "允许的最大大小") {
		t.Fatalf("missing size diagnostics: %v", err)
	}
}

func TestBlackVideoWithAudio(t *testing.T) {
	for _, tool := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " missing")
		}
	}
	for _, tc := range []struct {
		name, filter string
		black        bool
	}{
		{"black", "color=black:s=320x180:d=1", true},
		{"intro", "color=black:s=320x180:d=1,drawbox=x=0:y=0:w=60:h=60:color=white:t=fill:enable='gte(t,0.8)'", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			src := filepath.Join(dir, "in.mp4")
			cmd := mediaCommand(t.Context(), "ffmpeg", "-v", "error", "-f", "lavfi", "-i", tc.filter,
				"-f", "lavfi", "-i", "sine=duration=1", "-threads", "1", "-c:v", "libx264", "-c:a", "aac", src)
			if output, err := cmd.CombinedOutput(); err != nil {
				t.Fatal(err, string(output))
			}
			err := encode(t.Context(), settings{Seconds: 2, Kbps: 1000}, src, filepath.Join(dir, "out.mp4"))
			if tc.black && (err == nil || !strings.Contains(err.Error(), "全黑")) || !tc.black && err != nil {
				t.Fatalf("unexpected result: %v", err)
			}
		})
	}
}
