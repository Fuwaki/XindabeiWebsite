package main

import (
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"regexp"
	"time"
)

// Allow only participant routes. Race management, scoring, moderation and
// publishing have routes outside /admin. New application routes stay private.
var (
	readPath  = regexp.MustCompile(`^/(|healthz|readyz|favicon\.ico|static/[a-z0-9][a-z0-9._-]*|auth/image|login|register|account|races|boards|submissions|tracks/[0-9]+/(signup|submit|board|events)|videos/[a-zA-Z0-9]+(/status)?|(docs|tech)(/p/[0-9]+(/image/[0-9]+)?)?)$`)
	writePath = regexp.MustCompile(`^/(login|register|account|logout|tracks/[0-9]+/(signup|withdraw|submit)|videos/[0-9]+/(begin|chunk))$`)
)

func allowed(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil || !net.ParseIP(host).IsLoopback() || r.Host != backend {
		return false
	}
	if r.URL.IsAbs() || r.URL.Host != "" || r.URL.Opaque != "" || r.URL.EscapedPath() != r.URL.Path ||
		len(r.Header.Values("Upgrade")) != 0 || len(r.TransferEncoding) != 0 || len(r.Trailer) != 0 {
		return false
	}
	if o := r.Header.Values("Origin"); len(o) > 1 || len(o) == 1 && o[0] != "http://"+backend {
		return false
	}
	if site := r.Header.Values("Sec-Fetch-Site"); len(site) > 1 || len(site) == 1 && site[0] != "same-origin" && site[0] != "none" {
		return false
	}
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || query.Get("view") == "review" {
		return false
	}
	switch r.Method {
	case "GET", "HEAD":
		return r.ContentLength == 0 && readPath.MatchString(r.URL.Path)
	case "POST":
		return r.ContentLength >= 0 && r.ContentLength <= 256<<10 && writePath.MatchString(r.URL.Path)
	}
	return false
}

func guestHandler(ip, marker string, until time.Time, transport http.RoundTripper) http.Handler {
	proxy := &httputil.ReverseProxy{
		Transport: transport,
		ErrorLog:  quiet,
		Rewrite: func(p *httputil.ProxyRequest) {
			p.SetURL(&url.URL{Scheme: "http", Host: backend})
			// Copy only headers the application needs. Rebuild the client
			// address from the listener, never from the incoming request.
			h := make(http.Header)
			for _, key := range []string{
				"Accept", "Content-Type", "Cookie", "Origin", "Sec-Fetch-Site",
				"X-Form", "X-CSRF-Token", "Upload-ID", "Upload-Offset",
				"Last-Event-ID", "Range", "If-Range", "If-None-Match", "If-Modified-Since",
			} {
				for _, v := range p.In.Header.Values(key) {
					h.Add(key, v)
				}
			}
			h.Set("X-Forwarded-For", ip)
			p.Out.Header = h
		},
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !allowed(r) || !time.Now().Before(until) {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		// Prevent new requests on a keep-alive connection from slipping
		// through between revocation and the next directory scan.
		if info, err := os.Lstat(marker); err != nil || !info.Mode().IsRegular() {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		proxy.ServeHTTP(w, r)
	})
}
