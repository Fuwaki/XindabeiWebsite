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
