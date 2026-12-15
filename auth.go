package main

import (
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/crypto/bcrypt"
)

type accounts struct {
	*App
	challenges proofStore
	hashing    chan struct{}
	sending    chan struct{}
}

func (a *App) authRoutes(m *http.ServeMux) {
	h := &accounts{App: a, hashing: make(chan struct{}, 4), sending: make(chan struct{}, 4)}
	for path, fn := range map[string]http.HandlerFunc{
		"/login": h.login, "/register": h.register, "/account": h.account, "/admin/mail": h.mailAdmin,
	} {
		m.HandleFunc("GET "+path, fn)
		m.HandleFunc("POST "+path, fn)
	}
	m.HandleFunc("POST /logout", h.logout)
	m.HandleFunc("GET /auth/image", h.image)
}

const authCookie = "sc_session"

func sessionDigest(r *http.Request) []byte {
	c, err := r.Cookie(authCookie)
	if err != nil || len(c.Value) < 20 || len(c.Value) > 128 {
		return nil
	}
	hash := sha256.Sum256([]byte(c.Value))
	return hash[:]
}

func (a *App) sessionUserID(r *http.Request) int64 {
	digest := sessionDigest(r)
	if digest == nil {
		return 0
	}
	var id int64
	err := a.db.QueryRow(r.Context(), "SELECT user_id FROM sessions WHERE token_hash=$1 AND expires_at>now()", digest).Scan(&id)
	if err != nil {
		return 0
	}
	return id
}

func (a *App) writeSession(w http.ResponseWriter, key string) {
	ttl := 14 * 86400
	if key == "" {
		ttl = -1
	}
	http.SetCookie(w, &http.Cookie{Name: authCookie, Value: key, MaxAge: ttl, Path: "/", HttpOnly: true, Secure: a.secure, SameSite: http.SameSiteLaxMode})
}

func (h *accounts) logout(w http.ResponseWriter, r *http.Request) {
	if _, err := h.db.Exec(r.Context(), "DELETE FROM sessions WHERE token_hash=$1", sessionDigest(r)); err != nil {
		authUnavailable(w, r)
		return
	}
	h.writeSession(w, "")
	http.Redirect(w, r, "/login", 303)
}

func authUnavailable(w http.ResponseWriter, r *http.Request) {
	fail(w, r, 503, "暂时无法处理，请稍后重试")
}
func authSlow(w http.ResponseWriter, r *http.Request) {
	fail(w, r, 429, "操作过于频繁，请稍后重试")
}

func (h *accounts) acquire(w http.ResponseWriter, r *http.Request) bool {
	select {
	case h.hashing <- struct{}{}:
		return true
	default:
		authUnavailable(w, r)
		return false
	}
}

var afterLogin = regexp.MustCompile(`^/(?:tracks/[0-9]+/(?:signup|board)|(?:tech|docs)/new|races)$`)

func (h *accounts) login(w http.ResponseWriter, r *http.Request) {
	if current(r) != nil {
		http.Redirect(w, r, "/account", 303)
		return
	}
	if r.Method != "POST" {
		status := ""
		if r.URL.Query().Get("registered") == "1" {
			status = "registered"
		}
		h.render(w, r, "auth_login", "登录", "account", status)
		return
	}
	key := strings.ToLower(strings.TrimSpace(r.PostFormValue("login")))
	pass := r.PostFormValue("password")
	if key == "" || len(key) > 254 || len(pass) > 72 || pass == "" {
		fail(w, r, 400, "请填写学号或邮箱和密码")
		return
	}
	if !h.allow("loginip:"+clientIP(r), 150, time.Minute) || !h.allow("login:"+key, 12, time.Minute) {
		authSlow(w, r)
		return
	}
	if !h.acquire(w, r) {
		return
	}
	defer func() { <-h.hashing }()
	var id int64
	var hash string
	var disabled bool
	err := h.db.QueryRow(r.Context(), "SELECT id,password_hash,disabled FROM users WHERE (student_id=$1 OR email=$1) AND (temp_until IS NULL OR temp_until>now())", key).Scan(&id, &hash, &disabled)
	if errors.Is(err, pgx.ErrNoRows) {
		hash = "$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy"
	} else if err != nil {
		authUnavailable(w, r)
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(pass)) != nil || disabled || id == 0 {
		h.render(w, r, "auth_login", "登录", "account", "账号或密码不正确，或账号已停用")
		return
	}
	token := rand.Text()
	digest := sha256.Sum256([]byte(token))
	result, err := h.db.Exec(r.Context(), `INSERT INTO sessions(token_hash,user_id,expires_at) SELECT $1,id,now()+interval '14 days' FROM users WHERE id=$2 AND password_hash=$3 AND NOT disabled FOR SHARE`, digest[:], id, hash)
	if err != nil || result.RowsAffected() != 1 {
		authUnavailable(w, r)
		return
	}
	h.writeSession(w, token)
	next := r.URL.Query().Get("next")
	if !afterLogin.MatchString(next) {
		next = "/"
	}
	http.Redirect(w, r, next, 303)
}

var (
	studentPattern = regexp.MustCompile(`^[a-zA-Z0-9-]{4,32}$`)
	qqPattern      = regexp.MustCompile(`^[1-9][0-9]{4,11}$`)
	gradePattern   = regexp.MustCompile(`^[0-9]{2}$`)
	phonePattern   = regexp.MustCompile(`^1[3-9][0-9]{9}$`)
)

func validProfileText(s string, max int) bool {
	return s != "" && utf8.ValidString(s) && utf8.RuneCountInString(s) <= max && strings.IndexFunc(s, unicode.IsControl) < 0
}

func validPassword(pass string) bool {
	return len(pass) <= 72 && utf8.ValidString(pass) && utf8.RuneCountInString(strings.TrimSpace(pass)) >= 8
}

func profileError(u User) string {
	switch {
	case !validProfileText(u.Name, 40):
		return "请填写真实姓名"
	case u.Nickname != "" && !validProfileText(u.Nickname, 24):
		return "昵称限 24 个字"
	case !gradePattern.MatchString(u.Grade):
		return "年级请填写入学年份后两位，例如 26"
	case !validProfileText(u.Class, 60):
		return "请填写专业班级"
	case !studentPattern.MatchString(u.StudentID):
		return "学号须为 4 至 32 位字母、数字或短横线"
	case !qqPattern.MatchString(u.QQ):
		return "请检查 QQ 号"
	case !validEmail(u.Email):
		return "请检查邮箱地址"
	case !phonePattern.MatchString(u.Phone):
		return "请填写 11 位手机号"
	}
	return ""
}

type registerPage struct {
	User
	Error, Challenge string
	Send, Verify     bool
}

func (h *accounts) register(w http.ResponseWriter, r *http.Request) {
	if current(r) != nil {
		http.Redirect(w, r, "/account", 303)
		return
	}
	c, err := h.mailSettings(r.Context())
	if err != nil {
		authUnavailable(w, r)
		return
	}
	form := func(name string) string { return strings.TrimSpace(r.PostFormValue(name)) }
	d := registerPage{Send: c.Verify, Verify: c.Verify}
	if !h.allow("signupip:"+clientIP(r), 180, time.Minute) {
		authSlow(w, r)
		return
	}
	show := func(msg string) {
		d.Error = msg
		if !c.Verify || d.Send {
			d.Challenge = h.challenges.newImage()
			if d.Challenge == "" {
				authUnavailable(w, r)
				return
			}
		}
		h.render(w, r, "auth_register", "注册", "account", d)
	}
	if r.Method != "POST" {
		show("")
		return
	}
	d.Email = strings.ToLower(form("email"))
	d.Name = form("name")
	d.Grade = form("grade")
	d.Nickname = form("nickname")
	d.Class = form("class")
	d.StudentID = strings.ToLower(form("student_id"))
	d.QQ = form("qq")
	d.Phone = form("phone")
	if form("website") != "" || !h.allow("signupcheck:"+clientIP(r), 80, 10*time.Minute) {
		authSlow(w, r)
		return
	}
	if !c.Verify || form("action") == "send" {
		if !h.challenges.match(form("challenge"), form("answer"), true) {
			show("图中数字不正确或已过期，请重试")
			return
		}
		if c.Verify {
			if !validEmail(d.Email) {
				show("请检查邮箱地址")
				return
			}
			if !h.allow("send:"+d.Email, 1, time.Minute) || !h.allow("sendip:"+clientIP(r), 40, 10*time.Minute) || !h.allow("mailhour:"+d.Email, 6, time.Hour) {
				authSlow(w, r)
				return
			}
			select {
			case h.sending <- struct{}{}:
			default:
				authUnavailable(w, r)
				return
			}
			defer func() { <-h.sending }()
			code := randomDigits(6)
			if err = h.sendMail(r.Context(), c, d.Email, "邮箱验证", "注册验证码为 "+code+"，10 分钟内有效。若非本人操作，请忽略。"); err != nil {
				show("验证码发送失败，请稍后重试或联系管理员")
				return
			}
			if !h.challenges.put("mail:"+d.Email, code, 10*time.Minute) {
				authUnavailable(w, r)
				return
			}
			d.Send = false
			show("")
			return
		}
	}
	d.Send = false
	if d.StudentID == "admin" {
		fail(w, r, 400, "该学号为系统保留账号")
		return
	}
	if msg := profileError(d.User); msg != "" {
		show(msg)
		return
	}
	pass := r.PostFormValue("password")
	if !validPassword(pass) {
		show("密码至少 8 个字符，最多 72 字节")
		return
	}
	if c.Verify && !h.challenges.match("mail:"+d.Email, form("code"), false) {
		show("邮箱验证码不正确或已过期")
		return
	}
	if !h.allow("signupok:"+clientIP(r), 40, time.Hour) {
		authSlow(w, r)
		return
	}
	if !h.acquire(w, r) {
		return
	}
	defer func() { <-h.hashing }()
	hashed, err := bcrypt.GenerateFromPassword([]byte(pass), bcrypt.DefaultCost)
	if err != nil {
		authUnavailable(w, r)
		return
	}
	if d.Nickname == "" {
		d.Nickname = "车友" + randomDigits(6)
	}
	_, err = h.db.Exec(r.Context(), `INSERT INTO users(name,qq,nickname,role,email,grade,student_id,class,phone,password_hash,email_verified) VALUES($1,$2,$3,'user',$4,$5,$6,$7,$8,$9,$10)`,
		d.Name, d.QQ, d.Nickname, d.Email, d.Grade, d.StudentID, d.Class, d.Phone, string(hashed), c.Verify)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			d.Send = c.Verify
			show("学号、QQ 或邮箱已注册")
			return
		}
		authUnavailable(w, r)
		return
	}
	http.Redirect(w, r, "/login?registered=1", 303)
}

func (h *accounts) account(w http.ResponseWriter, r *http.Request) {
	u := current(r)
	if u == nil {
		http.Redirect(w, r, "/login", 303)
		return
	}
	d := struct {
		Verified, CanVerify, Sent bool
		Message                   string
	}{}
	ctx := r.Context()
	if h.db.QueryRow(ctx, "SELECT email_verified,(SELECT enabled FROM mail_settings WHERE singleton) FROM users WHERE id=$1", u.ID).Scan(&d.Verified, &d.CanVerify) != nil {
		authUnavailable(w, r)
		return
	}
	if r.Method == "POST" {
		if !u.Temporary && !u.Can("account.edit") {
			fail(w, r, 403, "没有修改资料的权限")
			return
		}
		switch r.PostFormValue("action") {
		case "nick":
			nick := strings.TrimSpace(r.PostFormValue("nickname"))
			if !validProfileText(nick, 24) {
				fail(w, r, 400, "昵称须为 1 至 24 个字符")
				return
			}
			if _, err := h.db.Exec(ctx, "UPDATE users SET nickname=$1 WHERE id=$2", nick, u.ID); err != nil {
				authUnavailable(w, r)
				return
			}
			u.Nickname = nick
			d.Message = "昵称已保存"
		case "password":
			pass := r.PostFormValue("password")
			if pass == r.PostFormValue("old") {
				fail(w, r, 400, "新密码不能与当前密码相同")
				return
			}
			setup := u.Temporary && u.Role == "root" && u.Email == ""
			if setup {
				get := func(k string) string { return strings.TrimSpace(r.PostFormValue(k)) }
				u.Name = get("name")
				u.Email = strings.ToLower(get("email"))
				u.Phone = get("phone")
				u.QQ = get("qq")
				u.Class = get("class")
				u.Grade = get("grade")
				if msg := profileError(*u); msg != "" {
					fail(w, r, 400, msg)
					return
				}
			}
			if !validPassword(pass) {
				fail(w, r, 400, "密码至少 8 个字符，最多 72 字节")
				return
			}
			if !h.allow("password:"+u.StudentID, 6, time.Minute) {
				authSlow(w, r)
				return
			}
			if !h.acquire(w, r) {
				return
			}
			defer func() { <-h.hashing }()
			var old string
			if h.db.QueryRow(ctx, "SELECT password_hash FROM users WHERE id=$1", u.ID).Scan(&old) != nil {
				authUnavailable(w, r)
				return
			}
			if bcrypt.CompareHashAndPassword([]byte(old), []byte(r.PostFormValue("old"))) != nil {
				fail(w, r, 400, "当前密码不正确")
				return
			}
			hash, err := bcrypt.GenerateFromPassword([]byte(pass), bcrypt.DefaultCost)
			if err != nil {
				authUnavailable(w, r)
				return
			}
			err = pgx.BeginFunc(ctx, h.db, func(tx pgx.Tx) error {
				result, e := tx.Exec(ctx, "UPDATE users SET password_hash=$1,temp_until=NULL WHERE id=$2 AND password_hash=$3", string(hash), u.ID, old)
				if e != nil {
					return e
				}
				if result.RowsAffected() != 1 {
					return errors.New("password changed")
				}
				if setup {
					if _, e = tx.Exec(ctx, "UPDATE users SET name=$2,email=$3,phone=$4,qq=$5,class=$6,grade=$7 WHERE id=$1", u.ID, u.Name, u.Email, u.Phone, u.QQ, u.Class, u.Grade); e != nil {
						return e
					}
				}
				_, e = tx.Exec(ctx, "DELETE FROM sessions WHERE user_id=$1", u.ID)
				return e
			})
			if err != nil {
				var conflict *pgconn.PgError
				if errors.As(err, &conflict) && conflict.Code == "23505" {
					fail(w, r, 409, "邮箱或 QQ 已被使用")
					return
				}
				authUnavailable(w, r)
				return
			}
			h.writeSession(w, "")
			http.Redirect(w, r, "/login", 303)
			return
		case "send", "verify":
			if d.Verified || !d.CanVerify {
				fail(w, r, 400, "无需验证")
				return
			}
			key := "account:" + u.Email
			if r.PostFormValue("action") == "send" {
				if !h.allow("send:"+u.Email, 1, time.Minute) || !h.allow("mailhour:"+u.Email, 6, time.Hour) {
					authSlow(w, r)
					return
				}
				c, err := h.mailSettings(ctx)
				code := randomDigits(6)
				if err != nil || h.sendMail(ctx, c, u.Email, "邮箱验证", "验证码为 "+code+"，10 分钟内有效。若非本人操作，请忽略。") != nil || !h.challenges.put(key, code, 10*time.Minute) {
					authUnavailable(w, r)
					return
				}
				d.Message = "验证码已发至 " + u.Email
				d.Sent = true
			} else {
				if !h.challenges.match(key, strings.TrimSpace(r.PostFormValue("code")), false) {
					fail(w, r, 400, "邮箱验证码不正确或已过期")
					return
				}
				result, err := h.db.Exec(ctx, "UPDATE users SET email_verified=true WHERE id=$1 AND email=$2", u.ID, u.Email)
				if err != nil || result.RowsAffected() != 1 {
					authUnavailable(w, r)
					return
				}
				d.Verified = true
				d.Message = "邮箱验证成功"
			}
		default:
			fail(w, r, 400, "操作无效")
			return
		}
	}
	h.render(w, r, "auth_account", "个人资料", "account", d)
}
