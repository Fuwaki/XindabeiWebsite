package accounts

import (
	"crypto/rand"
	"crypto/subtle"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"

	"smartcar/internal/web"
)

type proof struct {
	answer  string
	expires time.Time
	tries   int
}
type proofStore struct {
	mu     sync.Mutex
	values map[string]proof
	nextGC time.Time
}

func randomDigits(n int) string {
	out := make([]byte, n)
	for i := range out {
		v, err := rand.Int(rand.Reader, big.NewInt(10))
		if err != nil {
			panic(err)
		}
		out[i] = byte('0' + v.Int64())
	}
	return string(out)
}
func (s *proofStore) put(key, answer string, ttl time.Duration) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.values == nil {
		s.values = map[string]proof{}
	}
	now := time.Now()
	if now.After(s.nextGC) {
		for k, p := range s.values {
			if !now.Before(p.expires) {
				delete(s.values, k)
			}
		}
		s.nextGC = now.Add(time.Minute)
	}
	if len(s.values) >= 8192 {
		return false
	}
	s.values[key] = proof{answer, now.Add(ttl), 0}
	return true
}
func (s *proofStore) newImage() string {
	key := rand.Text()
	if !s.put("img:"+key, randomDigits(3), 20*time.Minute) {
		return ""
	}
	return key
}
func (s *proofStore) match(key, answer string, imageProof bool) bool {
	if imageProof {
		key = "img:" + key
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.values[key]
	if !ok {
		return false
	}
	good := time.Now().Before(p.expires) && subtle.ConstantTimeCompare([]byte(p.answer), []byte(answer)) == 1
	p.tries++
	if good || imageProof || p.tries >= 5 || !time.Now().Before(p.expires) {
		delete(s.values, key)
	} else {
		s.values[key] = p
	}
	return good
}

var digitRows = [10][7]byte{
	{14, 17, 17, 17, 17, 17, 14},
	{4, 12, 4, 4, 4, 4, 14},
	{14, 17, 1, 2, 4, 8, 31},
	{30, 1, 1, 14, 1, 1, 30},
	{2, 6, 10, 18, 31, 2, 2},
	{31, 16, 16, 30, 1, 1, 30},
	{14, 16, 16, 30, 17, 17, 14},
	{31, 1, 2, 4, 8, 8, 8},
	{14, 17, 17, 14, 17, 17, 14},
	{14, 17, 17, 15, 1, 1, 14},
}

func (h *Service) image(w http.ResponseWriter, r *http.Request) {
	key := r.URL.Query().Get("id")
	if key == "" || len(key) > 128 || strings.Contains(key, ":") || !h.Allow("image:"+web.ClientIP(r), 250, time.Minute) {
		http.NotFound(w, r)
		return
	}
	h.challenges.mu.Lock()
	p, ok := h.challenges.values["img:"+key]
	h.challenges.mu.Unlock()
	if !ok || !time.Now().Before(p.expires) {
		http.NotFound(w, r)
		return
	}
	canvas := image.NewGray(image.Rect(0, 0, 96, 40))
	draw.Draw(canvas, canvas.Bounds(), image.NewUniform(color.Gray{237}), image.Point{}, draw.Src)
	jitter := randomDigits(6)
	for i, n := range p.answer {
		for j, row := range digitRows[n-'0'] {
			for k := 0; k < 5; k++ {
				if row&(16>>k) == 0 {
					continue
				}
				x, y := 2+i*32+k*4+int(jitter[2*i]-'0'), 2+j*4+int(jitter[2*i+1]-'0')
				draw.Draw(canvas, image.Rect(x, y, x+4, y+4), image.NewUniform(color.Gray{35}), image.Point{}, draw.Src)
			}
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "image/png")
	_ = png.Encode(w, canvas)
}
