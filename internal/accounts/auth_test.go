package accounts

import (
	"bytes"
	"context"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"

	"smartcar/internal/outbox"
	"smartcar/internal/testkit"
	"smartcar/internal/web"
)

func TestAuthProof(t *testing.T) {
	var s proofStore
	s.put("mail:user", "123456", time.Minute)
	for i := 0; i < 5; i++ {
		if s.match("mail:user", "000000", false) {
			t.Fatal("incorrect code")
		}
	}
	if s.match("mail:user", "123456", false) {
		t.Fatal("attempt cap")
	}
	s.put("mail:user", "123456", -time.Minute)
	if s.match("mail:user", "123456", false) {
		t.Fatal("expired code")
	}
	s.put("mail:user", "123456", time.Minute)
	var n atomic.Int32
	var g sync.WaitGroup
	for i := 0; i < 20; i++ {
		g.Add(1)
		go func() {
			defer g.Done()
			if s.match("mail:user", "123456", false) {
				n.Add(1)
			}
		}()
	}
	g.Wait()
	if n.Load() != 1 {
		t.Fatalf("accepted %d concurrent submissions", n.Load())
	}
	h := Service{App: &web.App{}}
	key := h.challenges.newImage()
	w := httptest.NewRecorder()
	h.image(w, httptest.NewRequest("GET", "/auth/image?id="+key, nil))
	if _, err := png.Decode(w.Body); err != nil {
		t.Fatal(err)
	}
}

func TestAuthValidation(t *testing.T) {
	u := web.User{Name: "测试", QQ: "123456", StudentID: "2026100001", Phone: "13800000000", Grade: "26", Class: "自动化 1 班", Email: "student@example.org"}
	if msg := ProfileError(u); msg != "" {
		t.Fatal(msg)
	}
	u.Grade = "2026"
	if ProfileError(u) == "" {
		t.Fatal("grade")
	}
	for _, addr := range []string{"", "a@example.org\n", "Name <a@example.org>", "a@", "a@local", "a@.a", "a@example.org\r\nBcc: x@example.org"} {
		if validEmail(addr) {
			t.Fatalf("accepted %q", addr)
		}
	}
	if !validPassword("安全密码至少八字") || validPassword("short") || validPassword(strings.Repeat("字", 25)) {
		t.Fatal("password constraints")
	}
}

func TestEditableProfileValidation(t *testing.T) {
	root := web.User{Role: "root", StudentID: "admin", Grade: "26"}
	if msg := ProfileError(root); msg != "" {
		t.Fatal("root may omit profile fields", msg)
	}
	root.Phone = "123"
	if ProfileError(root) == "" {
		t.Fatal("invalid optional phone accepted")
	}
	for _, role := range []string{"user", "admin"} {
		u := web.User{Role: role, StudentID: "20261234", Name: "张同学", Grade: "26", Class: "自动化一班", Phone: "13800000000"}
		if ProfileError(u) == "" {
			t.Fatalf("%s may not omit QQ", role)
		}
	}
}

func TestAuthMailConfig(t *testing.T) {
	app := New(&web.App{Secret: make([]byte, 32)})
	box, err := app.mailCipher()
	if err != nil {
		t.Fatal(err)
	}
	c := mailConfig{Host: "smtp.example.org", Mode: "tls", Port: 465, Sender: "a@example.org", Name: "user"}
	c.Secret = box.Seal(nil, nil, []byte("pass"), c.aad())
	if !c.valid() {
		t.Fatal("mail config")
	}
	p, err := box.Open(nil, nil, c.Secret, c.aad())
	if err != nil || string(p) != "pass" {
		t.Fatal(err)
	}
	c.Host = "smtp2.example.org"
	if _, err = box.Open(nil, nil, c.Secret, c.aad()); err == nil {
		t.Fatal("credential must be bound to connection configuration")
	}
}

func TestAuthRegistrationAndSession(t *testing.T) {
	a := testkit.New(t)
	_ = a.Handler(Register)
	h := New(a)
	ctx := context.Background()
	post := func(path string, data url.Values, u *web.User, fn http.HandlerFunc) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", path, strings.NewReader(data.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r = web.WithUser(r, a, u)
		w := httptest.NewRecorder()
		fn(w, r)
		return w
	}
	form := url.Values{"name": {"测试"}, "grade": {"26"}, "student_id": {"202601234"}, "qq": {"1234567"}, "phone": {"13800000000"}, "class": {"自动化一班"}, "password": {"password123"}}
	h.challenges.put("img:test", "123", time.Minute)
	form.Set("challenge", "test")
	form.Set("answer", "123")
	if w := post("/register", form, nil, h.register); w.Code != 303 {
		t.Fatalf("register %d %s", w.Code, w.Body.String())
	}
	var u web.User
	var hash string
	if err := a.DB.QueryRow(ctx, "SELECT id,password_hash,student_id,email,name FROM users WHERE student_id=$1", form.Get("student_id")).Scan(&u.ID, &hash, &u.StudentID, &u.Email, &u.Name); err != nil {
		t.Fatal(err)
	}
	if u.Email != "" || u.Name != form.Get("name") {
		t.Fatal("expected an unbound account with the registered real name")
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(form.Get("password"))) != nil {
		t.Fatal("password storage")
	}
	login := post("/login", url.Values{"login": {u.StudentID}, "password": {form.Get("password")}}, nil, h.login)
	if login.Code != 303 || len(login.Result().Cookies()) == 0 {
		t.Fatal(login.Code, login.Body.String())
	}
	req := httptest.NewRequest("GET", "/account", nil)
	cookie := login.Result().Cookies()[0]
	if !cookie.HttpOnly || cookie.Name != web.SessionCookie {
		t.Fatal("cookie properties")
	}
	req.AddCookie(cookie)
	if a.SessionUserID(req) != u.ID {
		t.Fatal("session lookup")
	}
	u.Grants = map[string]bool{"account.edit": true}
	if w := post("/account", url.Values{"action": {"password"}, "old": {form.Get("password")}, "password": {"changed123"}}, &u, h.account); w.Code != 303 || a.SessionUserID(req) != 0 {
		t.Fatal("password rotation", w.Code, w.Body.String())
	}
	if _, err := a.DB.Exec(ctx, "UPDATE mail_settings SET enabled=true,verify=true"); err != nil {
		t.Fatal(err)
	}
	// A legacy mandatory-verification setting and stale form must not bind an address.
	form.Set("email", "second@example.org")
	form.Set("student_id", "202601235")
	form.Set("qq", "1234568")
	if w := post("/register", form, nil, h.register); !strings.Contains(w.Body.String(), "图中数字不正确") {
		t.Fatal("replayed image challenge accepted")
	}
	h.challenges.put("img:test", "123", time.Minute)
	if w := post("/register", form, nil, h.register); w.Code != 303 {
		t.Fatal(w.Code, w.Body.String())
	}
	v := web.User{StudentID: form.Get("student_id"), Grants: u.Grants}
	if err := a.DB.QueryRow(ctx, "SELECT id,email FROM users WHERE student_id=$1", v.StudentID).Scan(&v.ID, &v.Email); err != nil || v.Email != "" {
		t.Fatal("unverified address stored at registration", err)
	}
	const email = "second@example.org"
	h.challenges.put(verificationKey(v.ID, email), "123456", time.Minute)
	verify := url.Values{"action": {"verify"}, "code": {"123456"}, "email": {"SECOND@example.org"}}
	if w := post("/account", verify, &u, h.account); w.Code != 400 {
		t.Fatal("another account used the code", w.Code)
	}
	verify.Set("email", "other@example.org")
	if w := post("/account", verify, &v, h.account); w.Code != 400 {
		t.Fatal("code used for another address", w.Code)
	}
	verify.Set("email", "SECOND@example.org")
	if w := post("/account", verify, &v, h.account); w.Code != 200 || !strings.Contains(w.Body.String(), "邮箱验证成功") {
		t.Fatal("verification", w.Code, w.Body.String())
	}
	var verified bool
	if err := a.DB.QueryRow(ctx, "SELECT email_verified FROM users WHERE id=$1 AND email=$2", v.ID, email).Scan(&verified); err != nil || !verified {
		t.Fatal("verification flag", err)
	}
	if w := post("/login", url.Values{"login": {email}, "password": {form.Get("password")}}, nil, h.login); w.Code != 303 {
		t.Fatal("email login", w.Code)
	}
	h.challenges.put(verificationKey(u.ID, email), "123456", time.Minute)
	if w := post("/account", verify, &u, h.account); w.Code != 409 {
		t.Fatal("duplicate binding", w.Code)
	}
	if err := pgx.BeginFunc(ctx, a.DB, func(tx pgx.Tx) error { return outbox.Enqueue(ctx, tx, "second@example.org", "报名成功", "测试") }); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := a.DB.QueryRow(ctx, "SELECT count(*) FROM mail_queue").Scan(&n); err != nil || n != 1 {
		t.Fatal("mail queue", err)
	}
	// Incomplete SMTP settings cause a local error before dialing. The worker
	// must keep the message and delay the next attempt, without blocking signup.
	workerCtx, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { defer close(done); h.MailWorker(workerCtx) }()
	defer func() { stop(); <-done }()
	until := time.Now().Add(2 * time.Second)
	for {
		var retried bool
		err := a.DB.QueryRow(ctx, "SELECT attempts=1 AND due>now() FROM mail_queue").Scan(&retried)
		if err != nil {
			t.Fatal(err)
		}
		if retried {
			break
		}
		if time.Now().After(until) {
			t.Fatal("mail retry was not scheduled")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestAuthMailAdmin(t *testing.T) {
	a := testkit.New(t)
	_ = a.Handler(Register)
	h := Service{App: a}
	ctx := context.Background()
	save := func(user *web.User, v url.Values) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/admin/mail", strings.NewReader(v.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r = web.WithUser(r, a, user)
		w := httptest.NewRecorder()
		h.mailAdmin(w, r)
		return w
	}
	config := url.Values{"action": {"save"}, "enabled": {"on"}, "host": {"smtp.example.org"}, "port": {"465"}, "mode": {"tls"}, "username": {"u"}, "sender": {"u@example.org"}, "secret": {"mail-key"}}
	if w := save(&web.User{}, config); w.Code != 403 {
		t.Fatal("mail permission", w.Code)
	}
	admin := &web.User{Role: "admin", Grants: map[string]bool{"system.mail": true}}
	if w := save(admin, config); w.Code != 200 || strings.Contains(w.Body.String(), "mail-key") {
		t.Fatal("mail configuration", w.Code)
	}
	c, err := h.mailSettings(ctx)
	if err != nil || !c.Enabled || !c.valid() || bytes.Contains(c.Secret, []byte("mail-key")) {
		t.Fatal("stored configuration", err)
	}
	config.Del("secret")
	if w := save(admin, config); w.Code != 200 {
		t.Fatal("reusing credential", w.Code)
	}
	config.Set("host", "smtp2.example.org")
	if w := save(admin, config); w.Code != 400 {
		t.Fatal("new host requires new credential", w.Code)
	}
}
