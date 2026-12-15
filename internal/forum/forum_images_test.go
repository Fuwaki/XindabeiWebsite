package forum

import (
	"bytes"
	"image"
	"image/jpeg"
	"image/png"
	"math/rand/v2"
	"testing"
)

func TestForumImageTransform(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 2000, 300))
	rng := rand.New(rand.NewPCG(4, 10))
	for i := range img.Pix {
		img.Pix[i] = byte(rng.Uint32())
	}
	var original bytes.Buffer
	if err := png.Encode(&original, img); err != nil {
		t.Fatal(err)
	}
	original.WriteString("extra data after the image")
	full, preview, err := forumEncodeImage(bytes.NewReader(original.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	for size, data := range map[int][]byte{1920: full, 480: preview} {
		cfg, err := jpeg.DecodeConfig(bytes.NewReader(data))
		if err != nil || cfg.Width > size || bytes.HasSuffix(data, []byte("extra data after the image")) {
			t.Fatalf("invalid image %v, %v", cfg, err)
		}
	}
	if len(preview) > 32<<10 || len(full) > 768<<10 {
		t.Fatal("oversize")
	}
	if _, _, err := forumEncodeImage(bytes.NewReader([]byte("plain text"))); err == nil {
		t.Fatal("accepted plain text")
	}
}

func TestForumFilter(t *testing.T) {
	for _, c := range []struct {
		body string
		want bool
	}{
		{"赛道建模", false}, {"代。考", true}, {"AＢ-ｃ", true}, {"代\u200b考", true}, {"刷单", true},
	} {
		if forumSensitive(c.body, "abc\n刷单\n代考\n") != c.want {
			t.Error(c.body)
		}
	}
}
