package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

func TestIdentityAndApplication(t *testing.T) {
	root := t.TempDir()
	t.Setenv("LOCALAPPDATA", filepath.Join(root, "账户"))
	first, fresh, err := loadIdentity()
	if err != nil || !fresh {
		t.Fatal("initial key creation", err)
	}
	second, fresh, err := loadIdentity()
	if err != nil || fresh || second.id != first.id || second.target != first.target {
		t.Fatal("identity was not reused", err)
	}
	path, err := first.request(filepath.Join(root, "missing"), root)
	if err != nil {
		t.Fatal(err)
	}
	line, err := os.ReadFile(path)
	if err != nil || !regexp.MustCompile("^ssh-ed25519 [a-zA-Z0-9+/]{68}\\n\\z").Match(line) {
		t.Fatal("unexpected key format", err)
	}
	wire, err := base64.StdEncoding.DecodeString(strings.TrimSpace(strings.TrimPrefix(string(line), "ssh-ed25519 ")))
	if err != nil || !bytes.Equal(wire, second.signer.PublicKey().Marshal()) {
		t.Fatal("request key mismatch", err)
	}
	digest := sha256.Sum256(wire)
	if fmt.Sprintf("%x", digest[:6]) != first.id ||
		fmt.Sprintf("127.%d.%d.%d:18090", 64+(digest[2]&63), digest[0], digest[1]) != first.target {
		t.Fatal("mapping mismatch")
	}
	key := filepath.Join(os.Getenv("LOCALAPPDATA"), "SmartcarParty", instance, "identity.dpapi")
	if err := os.WriteFile(key, []byte("damaged test key"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := loadIdentity(); err == nil {
		t.Fatal("damaged key must not be replaced")
	}
}

func TestPin(t *testing.T) {
	signer, err := ssh.NewSignerFromKey(ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize)))
	if err != nil {
		t.Fatal(err)
	}
	i := identify(signer)
	cfg, err := sshConfig(i)
	if err != nil || cfg.User != "scg"+i.id {
		t.Fatal(err)
	}
	pin, _, _, _, err := ssh.ParseAuthorizedKey([]byte(serverPK))
	if err != nil || cfg.HostKeyCallback(server, nil, pin) != nil {
		t.Fatal("server key must be accepted")
	}
	if !errors.Is(cfg.HostKeyCallback(server, nil, signer.PublicKey()), wrongKey) {
		t.Fatal("untrusted server key was accepted")
	}
}

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestRequestBoundary(t *testing.T) {
	calls := 0
	h := handler(transport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Host != local || r.URL.Host != local || r.URL.Scheme != "http" ||
			r.Header.Get("X-Forwarded-For") != "" || r.Header.Get("X-Real-IP") != "" ||
			r.Header.Get("X-CSRF-Token") != "csrf" || r.Header.Get("Range") != "bytes=0-31" {
			t.Fatal("upstream request mismatch")
		}
		return &http.Response{StatusCode: 206, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("ok"))}, nil
	}))
	for _, tc := range []struct {
		host, method, path, source string
		status                     int
	}{
		{local, "GET", "/videos/test", origin, 206},
		{"example.org", "GET", "/", "", 400},
		{local, "CONNECT", "example.org:443", "", 400},
		{local, "GET", "http://example.org/", "", 400},
		{local, "POST", "/login", "http://example.org", 403},
	} {
		r := httptest.NewRequest(tc.method, tc.path, nil)
		r.Host = tc.host
		r.Header.Set("Origin", tc.source)
		r.Header.Set("X-Real-IP", "192.0.2.1")
		r.Header.Set("X-Forwarded-For", "192.0.2.1")
		r.Header.Set("X-CSRF-Token", "csrf")
		r.Header.Set("Range", "bytes=0-31")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.status {
			t.Errorf("%s: got %d, want %d", tc.path, w.Code, tc.status)
		}
	}
	if calls != 1 {
		t.Fatal("rejected requests reached the upstream")
	}
}

func TestLocalHealth(t *testing.T) {
	ln, err := listen(t.Context(), "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	if second, err := listen(t.Context(), addr); err == nil {
		second.Close()
		t.Fatal("duplicate listener")
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Smartcar-Version", version)
		w.WriteHeader(204)
	})}
	defer srv.Close()
	go srv.Serve(ln)
	if err := checkSite(t.Context(), "http://"+addr); err != nil {
		t.Fatal(err)
	}
	for _, status := range []int{204, 403, 200, 302} {
		wrong := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-Smartcar-Version", "invalid")
			w.WriteHeader(status)
		}))
		err := checkSite(t.Context(), wrong.URL)
		wrong.Close()
		if err == nil || (status == 403 && !errors.Is(err, denied)) {
			t.Fatalf("health guard failed at %d", status)
		}
	}
}
