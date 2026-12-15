package admin

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"smartcar/internal/testkit"
	"smartcar/internal/web"
)

func TestForumPermissionSettings(t *testing.T) {
	a := testkit.New(t)
	a.Handler(Register)
	mux := http.NewServeMux()
	Register(a, mux)
	if _, err := a.DB.Exec(t.Context(), `INSERT INTO users(name,qq,nickname,email,grade,student_id,class,phone,password_hash,role)
 VALUES('教师','30001','老师','30111@local.test','26','30111','测试班','13000000000','','admin'),
 ('同学','30002','学生','30112@local.test','26','30112','测试班','13000000001','','user')`); err != nil {
		t.Fatal(err)
	}
	user := &web.User{ID: 1, Role: "admin", Grants: web.Defaults()}
	root := &web.User{ID: 3, Role: "root"}
	request := func(u *web.User, path string, v url.Values, status int) string {
		t.Helper()
		method := "GET"
		if v != nil {
			method = "POST"
		}
		r := httptest.NewRequest(method, path, strings.NewReader(v.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, web.WithUser(r, a, u))
		if rec.Code != status {
			t.Fatalf("%s: %d wanted %d: %s", path, rec.Code, status, rec.Body.String())
		}
		return rec.Body.String()
	}
	if html := request(user, "/admin", nil, 200); strings.Contains(html, "/admin/video") || !strings.Contains(html, "FORUM_ENABLED=true") || strings.Contains(html, "/tech") {
		t.Fatalf("menu mismatch: %s", html)
	}
	user.Grants["video.settings"] = true
	if !strings.Contains(request(user, "/admin", nil, 200), "/admin/video") {
		t.Fatal("missing video settings link")
	}
	for _, path := range []string{"/admin/defaults", "/admin/users/1", "/admin/users/2"} {
		html := request(root, path, nil, 200)
		if strings.Contains(html, "tech.") || strings.Contains(html, "docs.like") || strings.Contains(html, "docs.comment") || !strings.Contains(html, "race.submit") {
			t.Fatalf("wrong visible grants: %s", path)
		}
		if strings.Contains(html, "docs.post") != (path == "/admin/users/1") {
			t.Fatalf("admin-only grant: %s", path)
		}
		v := url.Values{"action": {"permissions"}, "role": {"user"}}
		if path == "/admin/users/1" {
			v.Set("role", "admin")
		}
		for _, p := range web.Permissions {
			if strings.Contains(html, `name="`+p.Key+`"`) {
				setting := "inherit"
				if path == "/admin/defaults" {
					setting = "true"
				}
				v.Set(p.Key, setting)
			}
		}
		v.Set("docs.like", "false")
		request(root, path, v, 403)
		v.Del("docs.like")
		request(root, path, v, 303)
	}
	a.ForumEnabled = true
	if html := request(root, "/admin/defaults", nil, 200); !strings.Contains(html, "docs.like") || !strings.Contains(html, "tech.post") {
		t.Fatal("forum permissions not restored")
	}
}
