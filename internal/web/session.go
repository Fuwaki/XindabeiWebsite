package web

import (
	"crypto/sha256"
	"net/http"
)

const SessionCookie = "sc_session"

func SessionDigest(r *http.Request) []byte {
	c, err := r.Cookie(SessionCookie)
	if err != nil || len(c.Value) < 20 || len(c.Value) > 128 {
		return nil
	}
	hash := sha256.Sum256([]byte(c.Value))
	return hash[:]
}

func (a *App) SessionUserID(r *http.Request) int64 {
	digest := SessionDigest(r)
	if digest == nil {
		return 0
	}
	var id int64
	err := a.DB.QueryRow(r.Context(), "SELECT user_id FROM sessions WHERE token_hash=$1 AND expires_at>now()", digest).Scan(&id)
	if err != nil {
		return 0
	}
	return id
}

func (a *App) WriteSession(w http.ResponseWriter, key string) {
	ttl := 14 * 86400
	if key == "" {
		ttl = -1
	}
	http.SetCookie(w, &http.Cookie{Name: SessionCookie, Value: key, MaxAge: ttl, Path: "/", HttpOnly: true, Secure: a.Secure, SameSite: http.SameSiteLaxMode})
}
