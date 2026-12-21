package forum

import (
	"bytes"
	"image"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"smartcar/internal/testkit"
	"smartcar/internal/web"
)

func TestForumFlow(t *testing.T) {
	a := testkit.New(t)
	a.ForumEnabled = true
	a.Handler(Register)
	routes := http.NewServeMux()
	Register(a, routes)
	author := &web.User{Role: "user", Grants: map[string]bool{"tech.read": true, "tech.post": true, "tech.comment": true, "tech.upload": true, "tech.like": true}}
	if err := a.DB.QueryRow(t.Context(), `INSERT INTO users(name,qq,email,grade,student_id,class,phone,password_hash) VALUES('张同学','30111','30111@local.test','26','30111','测试班','13000000000','') RETURNING id`).Scan(&author.ID); err != nil {
		t.Fatal(err)
	}
	admin := &web.User{ID: author.ID, Role: "root"}
	request := func(u *web.User, path string, form url.Values, want int) string {
		t.Helper()
		method := "GET"
		if form != nil {
			method = "POST"
		}
		r := httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
		if form.Has("attach") {
			var body bytes.Buffer
			writer := multipart.NewWriter(&body)
			for key, values := range form {
				for _, value := range values {
					if err := writer.WriteField(key, value); err != nil {
						t.Fatal(err)
					}
				}
			}
			f, err := writer.CreateFormFile("images", "sample.png")
			if err != nil {
				t.Fatal(err)
			}
			if err := png.Encode(f, image.NewRGBA(image.Rect(0, 0, 12, 12))); err != nil {
				t.Fatal(err)
			}
			if err := writer.Close(); err != nil {
				t.Fatal(err)
			}
			r = httptest.NewRequest(method, path, &body)
			r.Header.Set("Content-Type", writer.FormDataContentType())
			if err := r.ParseMultipartForm(256 << 10); err != nil {
				t.Fatal(err)
			}
			defer r.MultipartForm.RemoveAll()
		} else if form != nil {
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		r = web.WithUser(r, a, u)
		rec := httptest.NewRecorder()
		routes.ServeHTTP(rec, r)
		if rec.Code != want {
			t.Fatalf("%s: got %d, want %d: %s", path, rec.Code, want, rec.Body.String())
		}
		if want == 303 {
			return rec.Header().Get("Location")
		}
		return rec.Body.String()
	}
	request(author, "/tech/new", nil, 200)
	path := request(author, "/tech/new", url.Values{"attach": {"1"}, "title": {"技术交流标题"}, "body": {"代 考 & 电机"}}, 303)
	request(nil, path, nil, 404)
	request(author, path, nil, 200)
	request(nil, path+"/image/1", nil, 404)
	request(author, path+"/image/1?preview=1", nil, 200)
	request(author, "/tech?view=review", nil, 403)
	if !strings.Contains(request(admin, "/tech?view=review", nil, 200), "技术交流标题") {
		t.Fatal("missing pending topic")
	}
	request(author, path+"/action", url.Values{"op": {"approve"}}, 403)
	request(admin, path+"/action", url.Values{"op": {"approve"}}, 303)
	request(nil, path, nil, 200)
	request(nil, path+"/image/1?preview=1", nil, 200)
	if !strings.Contains(request(nil, "/tech?q=技术", nil, 200), "技术交流标题") {
		t.Fatal("search did not find approved topic")
	}
	request(author, path+"/action", url.Values{"op": {"like"}}, 303)
	request(author, path+"/action", url.Values{"op": {"like"}}, 303)
	request(author, path+"/reply", url.Values{"body": {"刷单待审"}}, 303)
	request(author, path+"/reply", url.Values{"body": {"正常回复"}}, 303)
	body := request(nil, path, nil, 200)
	if !strings.Contains(body, "正常回复") || strings.Contains(body, "刷单待审") {
		t.Fatal("reply filtering")
	}
	request(author, path+"/action", url.Values{"op": {"pin"}}, 403)
	if _, err := a.DB.Exec(t.Context(), `INSERT INTO forum_posts(board,author_id,title,body,pin)
 SELECT 'tech',$1,'标题','正文',n FROM generate_series(1,10) n`, author.ID); err != nil {
		t.Fatal(err)
	}
	request(admin, path+"/action", url.Values{"op": {"pin"}}, 409)
	for _, page := range []string{"/tech", path} {
		if strings.Contains(request(nil, page, nil, 200), "张同学") || !strings.Contains(request(admin, page, nil, 200), "张同学") {
			t.Fatalf("incorrect author visibility on %s", page)
		}
	}
	request(author, path+"/action", url.Values{"op": {"delete"}}, 303)
	request(nil, path, nil, 404)
	request(nil, path+"/image/1?preview=1", nil, 404)
	var count int
	if err := a.DB.QueryRow(t.Context(), "SELECT count(*) FROM forum_posts WHERE parent_id IS NOT NULL").Scan(&count); err != nil || count != 0 {
		t.Fatal("reply cascade", err)
	}
}
