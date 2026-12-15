package web

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"strings"
)

// Keep the redirect target (including any reply fragment) without fetching
// the destination twice when the form was submitted with fetch.
type formWriter struct{ http.ResponseWriter }

func (w formWriter) WriteHeader(status int) {
	if status == http.StatusSeeOther || status == http.StatusFound {
		w.Header().Set("X-Next", w.Header().Get("Location"))
		w.Header().Del("Location")
		status = http.StatusNoContent
	}
	w.ResponseWriter.WriteHeader(status)
}

func Fail(w http.ResponseWriter, r *http.Request, status int, msg string) {
	if r.Header.Get("X-Form") == "1" {
		w.Header().Set("X-Form-Error", "1")
		http.Error(w, msg, status)
		return
	}
	// Direct browser navigation (including no-JS clients) returns to a useful
	// screen. API clients still receive the original status.
	if s := state(r); s != nil && strings.Contains(r.Header.Get("Accept"), "text/html") && status < 500 {
		dst := "/login"
		if s.user != nil {
			dst = "/account"
		}
		if r.Method == "POST" || dst != r.URL.Path {
			http.SetCookie(w, s.app.alertCookie(s.app.encodeAlert(msg), 30))
			http.Redirect(w, r, dst, http.StatusSeeOther)
			return
		}
	}
	http.Error(w, msg, status)
}

func (a *App) alertCookie(v string, ttl int) *http.Cookie {
	return &http.Cookie{Name: "sc_alert", Value: v, Path: "/", HttpOnly: true, Secure: a.Secure, SameSite: http.SameSiteStrictMode, MaxAge: ttl}
}
func (a *App) encodeAlert(msg string) string {
	mac := hmac.New(sha256.New, a.Secret)
	mac.Write([]byte("alert:" + msg))
	return base64.RawURLEncoding.EncodeToString(append(mac.Sum(nil), msg...))
}
func (a *App) takeAlert(w http.ResponseWriter, r *http.Request) string {
	c, err := r.Cookie("sc_alert")
	if err != nil {
		return ""
	}
	http.SetCookie(w, a.alertCookie("", -1))
	raw, err := base64.RawURLEncoding.DecodeString(c.Value)
	if err != nil || len(raw) <= sha256.Size {
		return ""
	}
	msg := string(raw[sha256.Size:])
	if !hmac.Equal([]byte(c.Value), []byte(a.encodeAlert(msg))) {
		return ""
	}
	return msg
}
