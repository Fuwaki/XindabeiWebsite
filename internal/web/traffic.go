package web

import (
	"net/http"
	"strings"
	"time"
)

// Keep video chunks and static assets out of the page and form budgets.
func (a *App) allowTraffic(r *http.Request) bool {
	ip := ClientIP(r)
	if ip == "127.0.0.1" || ip == "::1" {
		return true
	}
	group, burst, minute := "page", 60, 240
	switch {
	case r.Method == "POST" && strings.HasPrefix(r.URL.Path, "/videos/") && strings.HasSuffix(r.URL.Path, "/chunk"):
		group, burst, minute = "chunk", 420, 1800
	case r.Method == "POST" && (r.URL.Path == "/login" || r.URL.Path == "/register"):
		group, burst, minute = "auth", 10, 30
	case r.Method == "POST":
		group, burst, minute = "form", 30, 90
	case strings.HasPrefix(r.URL.Path, "/static/"):
		group, burst, minute = "asset", 150, 600
	}
	key := "traffic:" + group + ":" + ip
	return a.Allow(key, burst, 10*time.Second) && a.Allow(key+":minute", minute, time.Minute)
}
