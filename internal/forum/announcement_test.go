package forum

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"smartcar/internal/testkit"
	"smartcar/internal/web"
)

func TestAnnouncementPublishing(t *testing.T) {
	a := testkit.New(t)
	_, err := a.DB.Exec(t.Context(), `INSERT INTO users(name,qq,nickname,email,grade,student_id,class,phone,password_hash,role)
 VALUES('教师','30001','老师','30111@local.test','26','30111','测试班','13000000000','','admin'),
 ('同学','30002','学生','30112@local.test','26','30112','测试班','13000000001','','user');
 INSERT INTO forum_posts (board,author_id,title,body) VALUES ('docs',2,'往期培训','旧资料');
 INSERT INTO forum_posts (board,author_id,parent_id,title,body) VALUES ('docs',2,1,'','历史回复')`)
	if err != nil {
		t.Fatal(err)
	}
	author := &web.User{ID: 1, Role: "admin", Grants: web.Defaults()}
	viewer := &web.User{ID: 2, Role: "user", Grants: web.Defaults()}
	viewer.Grants["docs.moderate"] = true
	reviewer := &web.User{ID: 3, Role: "root"}
	a.Handler(Register)
	routes := http.NewServeMux()
	Register(a, routes)
	request := func(user *web.User, path string, v url.Values, want int) string {
		t.Helper()
		method := "GET"
		if v != nil {
			method = "POST"
		}
		r := httptest.NewRequest(method, path, strings.NewReader(v.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		routes.ServeHTTP(rec, web.WithUser(r, a, user))
		if rec.Code != want {
			t.Fatalf("%s: %d wanted %d: %s", path, rec.Code, want, rec.Body.String())
		}
		if want == 303 {
			return rec.Header().Get("Location")
		}
		return rec.Body.String()
	}
	for _, path := range []string{"/tech", "/tech/new", "/tech/p/1", "/tech/p/1/image/1"} {
		request(reviewer, path, nil, 404)
	}
	request(viewer, "/docs/new", nil, 403)
	request(viewer, "/docs?view=review", nil, 403)
	request(viewer, "/docs/p/1/action", url.Values{"op": {"delete"}}, 403)
	request(viewer, "/docs/p/2", nil, 404)
	for _, user := range []*web.User{nil, viewer, author, reviewer} {
		body := request(user, "/docs/p/1", nil, 200)
		if !strings.Contains(body, "旧资料") || strings.Contains(body, "历史回复") || strings.Contains(body, "点赞") || strings.Contains(body, "/reply") {
			t.Fatalf("read-only docs mismatch: %s", body)
		}
		request(user, "/docs/p/1/reply", url.Values{"body": {"回复"}}, 403)
		request(user, "/docs/p/1/action", url.Values{"op": {"like"}}, 403)
	}
	notice := url.Values{"title": {"时间调整"}, "body": {"警惕刷单"}, "announcement": {"1"}}
	request(viewer, "/docs/new", notice, 403)
	author.Grants["docs.post"] = false
	request(author, "/docs/new", notice, 403)
	author.Grants["docs.post"] = true
	if !strings.Contains(request(author, "/docs/new?announcement=1", nil, 200), `name="announcement" value="1" checked`) {
		t.Fatal("announcement marker missing")
	}
	path := request(author, "/docs/new", notice, 303)
	request(viewer, path, nil, 404)
	if strings.Contains(request(nil, "/docs?view=announcements", nil, 200), "时间调整") {
		t.Fatal("pending title public")
	}
	request(reviewer, path+"/action", url.Values{"op": {"approve"}}, 303)
	if !strings.Contains(request(nil, "/docs?view=announcements", nil, 200), "时间调整") || !strings.Contains(request(viewer, path, nil, 200), "警惕刷单") {
		t.Fatal("approved notice not visible")
	}

	a.ForumEnabled = true
	routes = http.NewServeMux()
	Register(a, routes)
	request(viewer, "/docs/new", notice, 403)
	request(author, "/tech/new", notice, 403)
	if !strings.Contains(request(viewer, "/docs/p/1", nil, 200), "历史回复") {
		t.Fatal("previous replies lost")
	}
}
