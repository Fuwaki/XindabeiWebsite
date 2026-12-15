package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"smartcar/internal/schema"
	"smartcar/internal/testkit"
	"smartcar/internal/web"
)

func TestAdminBootstrap(t *testing.T) {
	a := testkit.New(t)
	h := routes(a)
	if err := schema.Apply(t.Context(), a.DB, web.Defaults()); err != nil {
		t.Fatal(err)
	}
	output, err := adminCommand(t.Context(), a, []string{"admin", "init"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = adminCommand(t.Context(), a, []string{"admin", "init"}); err == nil {
		t.Fatal("must not replace root")
	}
	temporary := strings.Fields(output)[3]
	cookies := map[string]*http.Cookie{}
	do := func(path string, form url.Values, want int) string {
		t.Helper()
		method := "GET"
		if form != nil {
			method = "POST"
		}
		r := httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		for _, c := range cookies {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s: %d wanted %d", path, w.Code, want)
		}
		for _, c := range w.Result().Cookies() {
			cookies[c.Name] = c
		}
		return w.Body.String()
	}
	token := func(path string) string {
		html := do(path, nil, 200)
		_, s, ok := strings.Cut(html, `name="csrf" value="`)
		if !ok {
			t.Fatal("missing form token")
		}
		return strings.Split(s, `"`)[0]
	}
	login := func(pass string) {
		do("/login", url.Values{"csrf": {token("/login")}, "login": {"admin"}, "password": {pass}}, 303)
	}
	do("/login", url.Values{}, 403)
	login(temporary)
	do("/admin", nil, 303)
	form := url.Values{"csrf": {token("/account")}, "action": {"password"}, "name": {"站务员"}, "grade": {"23"}, "class": {"自动化一班"}, "email": {"test@example.org"}, "phone": {"13900000000"}, "qq": {"123456"}, "confirm": {"different-password"}, "password": {"test-strong-password"}}
	invalid := do("/account", form, 400)
	if !strings.Contains(invalid, "两次输入的新密码不一致") || !strings.Contains(invalid, `value="自动化一班"`) || strings.Contains(invalid, `name="old"`) || strings.Contains(invalid, "test-strong-password") {
		t.Fatal("check confirmation without losing profile or echoing password")
	}
	form.Set("confirm", form.Get("password"))
	do("/account", form, 303)
	login("test-strong-password")
	do("/admin", nil, 200)
	do("/admin/mail", nil, 200)
	if _, err = adminCommand(t.Context(), a, []string{"admin", "reset"}); err != nil {
		t.Fatal(err)
	}
	do("/admin", nil, 403)
}
func TestAdminGrants(t *testing.T) {
	a := testkit.New(t)
	a.ForumEnabled = true
	seedUsers(t, a, 4)
	h := routes(a)
	req := func(id int, path string, v url.Values, status int) string {
		return requestAs(t, a, h, id, path, v, status)
	}
	req(1, "/admin/log", nil, 200)
	req(1, "/admin/users", nil, 200)
	req(1, "/admin/users/2", nil, 200)
	req(1, "/admin/defaults", nil, 200)
	req(2, "/admin/users", nil, 403)
	v := url.Values{"action": {"permissions"}, "role": {"admin"}}
	for _, p := range web.Permissions {
		v.Set(p.Key, "inherit")
	}
	v.Set("tech.moderate", "true")
	v.Set("system.grant", "true")
	req(1, "/admin/users/2", v, 303)
	req(2, "/admin/users", nil, 200)
	req(2, "/tech?view=review", nil, 200)
	req(2, "/docs?view=review", nil, 403)
	req(2, "/admin/defaults", v, 403)
	req(2, "/admin/users/2", v, 403)
	req(2, "/admin/users/1", v, 403)
	v.Set("docs.post", "false")
	req(2, "/admin/users/3", v, 303)
	req(3, "/docs/new", nil, 403)
	req(3, "/admin/users", nil, 403)
	req(3, "/tech/new", nil, 200)
	for _, p := range web.Permissions {
		if p.Default {
			v.Set(p.Key, "true")
		}
	}
	v.Set("tech.post", "false")
	req(1, "/admin/defaults", v, 303)
	req(3, "/tech/new", nil, 403)
	req(1, "/tech/new", nil, 200)
	req(1, "/admin/users/4", url.Values{"action": {"disable"}, "disabled": {"true"}}, 303)
	req(4, "/account", nil, 303)
}
