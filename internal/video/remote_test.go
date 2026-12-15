package video

import (
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"smartcar/internal/testkit"
	"strings"
	"sync"
	"testing"

	"smartcar/internal/web"
)

func TestObjectStorage(t *testing.T) {
	var mu sync.Mutex
	files := map[string]string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		key := r.URL.Path
		if !strings.HasPrefix(key, "/private/smartcar/videos/") || !strings.HasSuffix(key, ".mp4") {
			t.Error("object key", key)
		}
		if r.Method == "GET" {
			q := r.URL.Query()
			if q.Get("X-Amz-Expires") != "600" || q.Get("X-Amz-Algorithm") != "AWS4-HMAC-SHA256" || len(q.Get("X-Amz-Signature")) != 64 || !strings.HasPrefix(q.Get("X-Amz-Credential"), "test-id/") {
				t.Error("invalid signed request")
			}
			if v, ok := files[key]; ok {
				io.WriteString(w, v)
			} else {
				w.WriteHeader(404)
			}
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil || r.Header.Get("X-Amz-Content-Sha256") != fmt.Sprintf("%x", sha256.Sum256(body)) || !strings.Contains(r.Header.Get("Authorization"), "/test-region/s3/aws4_request") {
			t.Error("missing signature or incorrect body digest")
		}
		switch r.Method {
		case "PUT":
			files[key] = string(body)
		case "DELETE":
			delete(files, key)
		default:
			w.WriteHeader(405)
		}
	}))
	defer server.Close()
	a := &web.App{S3: web.ObjectStore{Endpoint: server.URL, Bucket: "private", Region: "test-region", AccessKey: "test-id", SecretKey: "test-secret"}}
	ctx := t.Context()
	if err := testStorage(ctx, a); err != nil {
		t.Fatal(err)
	}
	id := rand.Text()
	if err := remoteAction(ctx, a, id, "PUT", strings.NewReader("recording")); err != nil {
		t.Fatal(err)
	}
	virtual := a.S3
	virtual.VirtualHost = true
	virtual.Endpoint = "https://private.example.org"
	signed, err := objectRequest(ctx, virtual, id, "GET", nil)
	if err != nil || signed.URL.Host != "private.example.org" || signed.URL.Path != "/smartcar/videos/"+id+".mp4" {
		t.Fatal("virtual-hosted URL", err)
	}
	w := httptest.NewRecorder()
	serveRemote(w, httptest.NewRequest("GET", "/videos/"+id, nil), a, id)
	location := w.Header().Get("Location")
	if w.Code != 307 || strings.Contains(location, a.S3.SecretKey) || !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
		t.Fatal("redirect")
	}
	res, err := server.Client().Get(location)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil || string(b) != "recording" {
		t.Fatal("read", err)
	}
	if err := deleteRemote(ctx, a, id); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(files) != 0 {
		t.Fatal("leftover objects")
	}
}

func TestStorageSettings(t *testing.T) {
	a := testkit.New(t)
	h := http.NewServeMux()
	registerSettings(a, h)
	post := func(allow bool, mbps, seconds, storage string, code int) {
		t.Helper()
		u := &web.User{ID: 1, Grants: map[string]bool{"video.settings": allow}}
		data := url.Values{"mbps": {mbps}, "seconds": {seconds}, "storage": {storage}}
		req := httptest.NewRequest("POST", "/admin/video", strings.NewReader(data.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, web.WithUser(req, a, u))
		if rec.Code != code {
			t.Fatalf("status %d, expected %d", rec.Code, code)
		}
	}
	post(false, "2", "120", "local", 403)
	post(true, "5.1", "120", "local", 400)
	post(true, "2", "301", "local", 400)
	post(true, "2", "120", "s3", 400)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" {
			io.WriteString(w, "smartcar")
		}
	}))
	defer srv.Close()
	a.S3 = web.ObjectStore{Endpoint: srv.URL, Region: "us-east-1", Bucket: "test", AccessKey: "example", SecretKey: "example-key"}
	post(true, "1.5", "120", "s3", 303)
	v, err := limits(t.Context(), a)
	if err != nil || v.Storage != "s3" || v.Seconds != 120 || v.Kbps != 1500 {
		t.Fatal("storage settings", v, err)
	}
	srv.Close()
	post(true, "4", "150", "s3", 400)
	if after, e := limits(t.Context(), a); e != nil || after != v {
		t.Fatal("failed check changed settings", e)
	}
	post(true, "5", "300", "local", 303)
}
