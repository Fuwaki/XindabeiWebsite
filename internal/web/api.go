package web

import (
	"encoding/json"
	"log"
	"net/http"
)

// Me is the only session information the browser may read. Contact and
// identity fields of User (QQ, email, grade, student ID, class, phone) stay on
// the server, so JSON clients never receive more than the rendered page shows.
type Me struct {
	ID        int64           `json:"id"`
	Name      string          `json:"name"`
	Role      string          `json:"role"`
	Temporary bool            `json:"temporary"`
	Grants    map[string]bool `json:"grants"`
}

// Envelope is the shared shape of every /api response.
type Envelope struct {
	Me   *Me `json:"me"`
	Data any `json:"data"`
}

// MeOf reduces a session user to the fields the frontend may use.
func MeOf(u *User) *Me {
	if u == nil {
		return nil
	}
	return &Me{ID: u.ID, Name: u.Name, Role: u.Role, Temporary: u.Temporary, Grants: u.Grants}
}

// JSON writes payload with the given status. The shared middleware already
// marks page responses no-store, and errors stay plain text with the original
// status so fetch clients can read them without parsing HTML.
func JSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		log.Print("json: ", err)
	}
}

// API answers with the current session summary and the page data.
func (a *App) API(w http.ResponseWriter, r *http.Request, status int, data any) {
	JSON(w, status, Envelope{Me: MeOf(Current(r)), Data: data})
}
