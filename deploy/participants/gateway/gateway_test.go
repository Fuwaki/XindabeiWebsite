package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func marker(t *testing.T, dir, name string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestActiveDevices(t *testing.T) {
	dir := t.TempDir()
	for id, want := range map[string]string{
		"000000012345": "127.64.0.0", "ab12ff345678": "127.127.171.18",
		"fffe80abcdef": "127.64.255.254", "aBcdeffedcba": "",
		"11111111111": "", "00000000000g": "", ".pending": "",
	} {
		if got := deviceIP(id); got != want {
			t.Errorf("%q got %q, want %q", id, got, want)
		}
		marker(t, dir, id)
	}
	if err := os.Mkdir(filepath.Join(dir, "111111111111"), 0700); err != nil {
		t.Fatal(err)
	}
	// Symlink creation can be unavailable to non-admin Windows users.
	_ = os.Symlink(filepath.Join(dir, ".pending"), filepath.Join(dir, "121212121212"))
	if got := activeDevices(dir); len(got) != 3 || got["127.127.171.18"] != "ab12ff345678" {
		t.Fatalf("active list %v", got)
	}
	marker(t, dir, "ab123f654321")
	if activeDevices(dir)["127.127.171.18"] != "" || len(activeDevices(filepath.Join(dir, "missing"))) != 0 {
		t.Fatal("conflicting or unreadable authorization must fail closed")
	}
}

func localRequest(method, target string) *http.Request {
	r := httptest.NewRequest(method, target, nil)
	r.Host, r.RemoteAddr = backend, "127.0.0.1:12345"
	return r
}

func TestParticipantRoutes(t *testing.T) {
	for method, paths := range map[string]string{
		"GET":  "/ /races /readyz /boards /static/site.js?v=123 /auth/image?id=k /account /login?next=%2Fraces /register /tracks/2/signup /tracks/2/board /tracks/2/events?v=85 /submissions /tracks/2/submit /videos/xyz/status /videos/xyz /docs?view=announcements /docs/p/7 /docs/p/7/image/0?preview=1 /tech",
		"HEAD": "/readyz /videos/abc",
		"POST": "/login /register /account /logout /tracks/1/signup /tracks/1/submit /videos/3/begin /videos/3/chunk",
	} {
		for _, path := range strings.Fields(paths) {
			if !allowed(localRequest(method, path)) {
				t.Errorf("denied %s %s", method, path)
			}
		}
	}
	for _, path := range strings.Fields("/admin /admin/ /admin/users /admin/video /admin/mail /admin/words /%61dmin /admin%2flog //admin /static/../admin /static/.. /docs?view=%72eview /docs/p/3/action /races/new /races/2/edit /tracks/2/score /tracks/2/entries /tracks/2/withdraw /docs/new /tech/new /future http://example.org/races") {
		for _, method := range []string{"GET", "HEAD", "POST"} {
			if allowed(localRequest(method, path)) {
				t.Errorf("accepted %s %s", method, path)
			}
		}
	}
	for name, edit := range map[string]func(*http.Request){
		"source":     func(r *http.Request) { r.RemoteAddr = "192.0.2.1:1000" },
		"host":       func(r *http.Request) { r.Host = "localhost:8090" },
		"origin":     func(r *http.Request) { r.Header.Set("Origin", "https://example.org") },
		"duplicate":  func(r *http.Request) { r.Header.Add("Origin", "http://"+backend); r.Header.Add("Origin", "null") },
		"cross-site": func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") },
		"upgrade":    func(r *http.Request) { r.Header.Set("Upgrade", "websocket") },
		"body":       func(r *http.Request) { r.ContentLength = 1 << 20 },
		"method":     func(r *http.Request) { r.Method = "CONNECT" },
	} {
		r := localRequest("POST", "/login")
		edit(r)
		if allowed(r) {
			t.Errorf("accepted %s", name)
		}
	}
}

// Keep the actual destination check in the proxy. Only the test transport
// reroutes the socket, so no request can reach the real local application.
func toTestApp(t *testing.T, handler http.HandlerFunc) *http.Transport {
	t.Helper()
	app := httptest.NewServer(handler)
	t.Cleanup(app.Close)
	tr := &http.Transport{DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
		if addr != backend {
			return nil, fmt.Errorf("unexpected destination %s", addr)
		}
		return (&net.Dialer{}).DialContext(ctx, "tcp", app.Listener.Addr().String())
	}}
	t.Cleanup(tr.CloseIdleConnections)
	return tr
}

func TestForwarding(t *testing.T) {
	ip := "127.100.1.2"
	block := bytes.Repeat([]byte("a"), 256<<10)
	tr := toTestApp(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Host != backend || strings.Join(r.Header.Values("X-Forwarded-For"), ",") != ip ||
			r.Header.Get("X-Real-IP") != "" || r.Header.Get("X-Forwarded-Host") != "" || r.Header.Get("Forwarded") != "" {
			t.Error("unexpected forwarding headers")
		}
		switch r.URL.Path {
		case "/readyz":
			w.Header().Set("X-Smartcar-Version", "1.2.0")
			w.WriteHeader(204)
		case "/videos/7/chunk":
			b, err := io.ReadAll(r.Body)
			if err != nil || !bytes.Equal(b, block) || r.Header.Get("Origin") != "http://"+backend ||
				r.Header.Get("X-CSRF-Token") != "token" || r.Header.Get("Cookie") != "sid=one" ||
				r.Header.Get("Upload-ID") != "vid" || r.Header.Get("Upload-Offset") != "0" {
				t.Error("lost upload or session data")
			}
			w.WriteHeader(204)
		case "/videos/vid":
			http.ServeContent(w, r, "vid.mp4", time.Time{}, strings.NewReader("abcdef"))
		case "/login":
			http.SetCookie(w, &http.Cookie{Name: "sid", Value: "two", HttpOnly: true})
			http.Redirect(w, r, "/", 303)
		default:
			t.Error("unexpected path")
		}
	})
	name := marker(t, t.TempDir(), "010224000000")
	h := guestHandler(ip, name, time.Now().Add(time.Minute), tr)
	run := func(r *http.Request, status int) *httptest.ResponseRecorder {
		r.Host, r.RemoteAddr = backend, "127.0.0.1:1234"
		for _, key := range []string{"Forwarded", "X-Real-IP", "X-Forwarded-For", "X-Forwarded-Host"} {
			r.Header.Set(key, "invalid")
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("status %d, want %d", w.Code, status)
		}
		return w
	}
	if got := run(localRequest("GET", "/readyz"), 204); got.Header().Get("X-Smartcar-Version") != "1.2.0" {
		t.Fatal("client readiness check lost version")
	}
	chunk := httptest.NewRequest("POST", "/videos/7/chunk", bytes.NewReader(block))
	for k, v := range map[string]string{"Origin": "http://" + backend, "Cookie": "sid=one", "Sec-Fetch-Site": "same-origin", "X-CSRF-Token": "token", "Content-Type": "application/octet-stream", "Upload-ID": "vid", "Upload-Offset": "0"} {
		chunk.Header.Set(k, v)
	}
	run(chunk, 204)
	video := localRequest("GET", "/videos/vid")
	video.Header.Set("Range", "bytes=1-3")
	if got := run(video, 206); got.Body.String() != "bcd" || got.Header().Get("Content-Range") != "bytes 1-3/6" {
		t.Fatal("range response lost")
	}
	if got := run(localRequest("POST", "/login"), 303); got.Header().Get("Location") != "/" || !strings.Contains(got.Header().Get("Set-Cookie"), "sid=two") {
		t.Fatal("login headers lost")
	}
	if err := os.Remove(name); err != nil {
		t.Fatal(err)
	}
	run(localRequest("GET", "/videos/vid"), 403)
}

func TestRevocationAndExpiry(t *testing.T) {
	for _, reason := range []string{"revoked", "expired"} {
		t.Run(reason, func(t *testing.T) {
			canceled := make(chan struct{})
			tr := toTestApp(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Last-Event-ID") != "4" {
					t.Error("missing SSE cursor")
				}
				w.Header().Set("Content-Type", "text/event-stream")
				fmt.Fprint(w, "data: result\n\n")
				w.(http.Flusher).Flush()
				<-r.Context().Done()
				close(canceled)
			})
			dir := t.TempDir()
			var b [6]byte
			rand.Read(b[:])
			id := hex.EncodeToString(b[:])
			file := marker(t, dir, id)
			addr := net.JoinHostPort(deviceIP(id), port)
			g := gateway{dir: dir, until: time.Now().Add(time.Minute), transport: tr}
			if reason == "expired" {
				g.until = time.Now().Add(2 * time.Second)
			}
			ctx, cancel := context.WithCancel(t.Context())
			done := make(chan struct{})
			go func() { defer close(done); g.run(ctx) }()
			defer func() { cancel(); <-done }()
			// Exercise the actual per-device TCP listener, including polling.
			client := &http.Client{Timeout: 6 * time.Second, Transport: &http.Transport{}}
			defer client.CloseIdleConnections()
			start := time.Now()
			var resp *http.Response
			for {
				r, err := http.NewRequest("GET", "http://"+addr+"/tracks/2/events", nil)
				if err != nil {
					t.Fatal(err)
				}
				r.Host = backend
				r.Header.Set("Last-Event-ID", "4")
				resp, err = client.Do(r)
				if err == nil {
					break
				}
				if time.Since(start) > time.Second {
					t.Fatal(err)
				}
				time.Sleep(10 * time.Millisecond)
			}
			defer resp.Body.Close()
			line, err := bufio.NewReader(resp.Body).ReadString('\n')
			if err != nil || line != "data: result\n" {
				t.Fatal("first SSE frame was not flushed", err)
			}
			if reason == "revoked" {
				if err := os.Remove(file); err != nil {
					t.Fatal(err)
				}
			}
			select {
			case <-canceled:
			case <-time.After(4 * time.Second):
				t.Fatal("stream not canceled")
			}
			if conn, err := net.DialTimeout("tcp4", addr, 250*time.Millisecond); err == nil {
				conn.Close()
				t.Fatal("listener still active")
			}
		})
	}
}
