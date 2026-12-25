package admin

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/crypto/bcrypt"

	"smartcar/internal/accounts"
	"smartcar/internal/web"
)

type accountInfo struct {
	web.User
	Disabled, Verified, Protected bool
}
type permRow struct {
	web.Permission
	Setting         string
	Base, AdminOnly bool
}
type reviewTrack struct {
	ID               int64
	Title, Name      string
	Assigned, Joined bool
}
type logEntry struct {
	At                    time.Time
	Actor, Action, Detail string
}
type adminPage struct {
	Items                           []accountInfo
	Target                          accountInfo
	Perms                           []permRow
	ReviewTracks                    []reviewTrack
	Logs                            []logEntry
	Search                          string
	Prev, Next                      int
	CanEdit, CanGrant, Defaults     bool
	CanReset, CanRegister, Creating bool
}

type handler struct{ *web.App }

func Register(app *web.App, m *http.ServeMux) {
	a := &handler{app}
	wrap := func(pattern string, h http.HandlerFunc, keys ...string) {
		m.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			u := web.Current(r)
			if a.Staff(u) && len(keys) == 0 {
				h(w, r)
				return
			}
			for _, k := range keys {
				if u.Can(k) {
					h(w, r)
					return
				}
			}
			web.Fail(w, r, 403, "没有管理权限")
		})
	}
	wrap("GET /admin", func(w http.ResponseWriter, r *http.Request) { a.Render(w, r, "admin", "管理后台", "admin", nil) })
	wrap("GET /admin/users", a.userList, "system.users", "system.grant")
	wrap("GET /admin/log", a.auditList, "system.log")
	for _, method := range []string{"GET ", "POST "} {
		wrap(method+"/admin/users/{id}", a.userSettings, "system.users", "system.grant")
		wrap(method+"/admin/defaults", a.userSettings, "system.grant")
	}
}

func adminPager(r *http.Request) (adminPage, int) {
	n, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if n < 1 || n > 1000000 {
		n = 1
	}
	return adminPage{Prev: n - 1, Next: n + 1, Search: strings.TrimSpace(r.URL.Query().Get("q"))}, (n - 1) * 30
}
func adminFail(w http.ResponseWriter, r *http.Request) {
	web.Fail(w, r, 500, "暂时无法读取或保存设置")
}
func (a *handler) auditList(w http.ResponseWriter, r *http.Request) {
	d, offset := adminPager(r)
	rows, err := a.DB.Query(r.Context(), `SELECT l.created_at,
 (CASE WHEN l.actor=0 THEN '系统' ELSE coalesce(nullif(u.name,''),'用户') END)||' #'||l.actor,l.action,l.detail
 FROM audit_log l LEFT JOIN users u ON u.id=l.actor AND $2 ORDER BY l.id DESC LIMIT 31 OFFSET $1`, offset, web.Current(r).Can("system.users"))
	if err != nil {
		adminFail(w, r)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var item logEntry
		if rows.Scan(&item.At, &item.Actor, &item.Action, &item.Detail) != nil {
			adminFail(w, r)
			return
		}
		d.Logs = append(d.Logs, item)
	}
	if rows.Err() != nil {
		adminFail(w, r)
		return
	}
	if len(d.Logs) > 30 {
		d.Logs = d.Logs[:30]
	} else {
		d.Next = 0
	}
	a.Render(w, r, "admin_log", "操作日志", "admin", d)
}
func canRegister(u *web.User) bool {
	return u.Can("system.users") && (u.Role == "root" || u.Role == "admin")
}

func (a *handler) userList(w http.ResponseWriter, r *http.Request) {
	d, offset := adminPager(r)
	d.CanRegister = canRegister(web.Current(r))
	if len(d.Search) > 256 {
		web.Fail(w, r, 400, "搜索内容过长")
		return
	}
	rows, err := a.DB.Query(r.Context(), `SELECT id,role,disabled,name,student_id FROM users
 WHERE $1='' OR id::text=$1
 OR ($2 AND (student_id=lower($1) OR strpos(lower(name),lower($1))>0 OR email=lower($1) OR qq=$1))
 ORDER BY id DESC LIMIT 31 OFFSET $3`, d.Search, web.Current(r).Can("system.users"), offset)
	if err != nil {
		adminFail(w, r)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var x accountInfo
		if rows.Scan(&x.ID, &x.Role, &x.Disabled, &x.Name, &x.StudentID) != nil {
			adminFail(w, r)
			return
		}
		d.Items = append(d.Items, x)
	}
	if rows.Err() != nil {
		adminFail(w, r)
		return
	}
	if len(d.Items) > 30 {
		d.Items = d.Items[:30]
	} else {
		d.Next = 0
	}
	a.Render(w, r, "admin_users", "用户管理", "admin", d)
}

func (a *handler) registerUser(w http.ResponseWriter, r *http.Request, d adminPage) {
	u := web.Current(r)
	x := &d.Target
	if msg := accounts.ReadAdminProfile(r, &x.User); msg != "" {
		web.Fail(w, r, 400, msg)
		return
	}
	switch r.PostFormValue("role") {
	case "", "user":
	case "admin":
		if u.Role != "root" {
			web.Fail(w, r, 403, "仅最高管理员可分配管理员角色")
			return
		}
		x.Role = "admin"
	default:
		web.Fail(w, r, 400, "角色无效")
		return
	}
	if u.Role != "root" && r.PostForm.Has("review_track") {
		web.Fail(w, r, 403, "没有分配审核组别的权限")
		return
	}
	if !a.Allow(fmt.Sprintf("admin-register:%d", u.ID), 60, time.Minute) {
		web.Fail(w, r, 429, "注册过于频繁，请稍后重试")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(r.PostFormValue("password")), bcrypt.DefaultCost)
	if err != nil {
		adminFail(w, r)
		return
	}
	ctx := r.Context()
	tx, err := a.DB.Begin(ctx)
	if err != nil {
		adminFail(w, r)
		return
	}
	defer tx.Rollback(ctx)
	err = tx.QueryRow(ctx, `INSERT INTO users(name,student_id,grade,class,phone,qq,email,role,password_hash)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id`, x.Name, x.StudentID, x.Grade, x.Class, x.Phone, x.QQ, x.Email, x.Role, string(hash)).Scan(&x.ID)
	if err != nil {
		var conflict *pgconn.PgError
		if errors.As(err, &conflict) && conflict.Code == "23505" {
			web.Fail(w, r, 409, "学号、QQ 或邮箱已被使用")
			return
		}
		adminFail(w, r)
		return
	}
	if !a.savePermissions(w, r, tx, &d) {
		return
	}
	if adminCommit(ctx, tx, u.ID, "register", d) != nil {
		adminFail(w, r)
		return
	}
	http.Redirect(w, r, fmt.Sprintf("/admin/users/%d?created=1", x.ID), 303)
}

func (a *handler) userSettings(w http.ResponseWriter, r *http.Request) {
	u := web.Current(r)
	root := u.Role == "root"
	id := r.PathValue("id")
	d := adminPage{Defaults: id == "", Creating: id == "new"}
	if d.Creating {
		if !canRegister(u) {
			web.Fail(w, r, 403, "没有注册账号的权限")
			return
		}
		d.Target.Role = "user"
		d.CanGrant = u.Can("system.grant")
		if r.Method == "POST" {
			a.registerUser(w, r, d)
			return
		}
	}
	ctx := r.Context()
	tx, err := a.DB.Begin(ctx)
	if err != nil {
		adminFail(w, r)
		return
	}
	defer tx.Rollback(ctx)
	x := &d.Target
	if d.Defaults {
		if !root {
			web.Fail(w, r, 403, "仅最高管理员可修改默认权限")
			return
		}
		d.CanGrant = true
	} else if !d.Creating {
		id, _ := strconv.ParseInt(id, 10, 64)
		err = tx.QueryRow(ctx, `SELECT id,name,student_id,grade,class,phone,qq,email,role,disabled,email_verified,
 EXISTS(SELECT 1 FROM user_permissions WHERE user_id=users.id AND allowed AND permission=ANY($2::text[]))
 FROM users WHERE id=$1 FOR UPDATE`, id, web.ManagementKeys()).Scan(&x.ID, &x.Name, &x.StudentID, &x.Grade, &x.Class, &x.Phone, &x.QQ, &x.Email, &x.Role, &x.Disabled, &x.Verified, &x.Protected)
		if err == pgx.ErrNoRows {
			web.Fail(w, r, 404, "用户不存在")
			return
		}
		if err != nil {
			adminFail(w, r)
			return
		}
		editable := x.ID != u.ID && x.Role != "root" && (root || x.Role == "user" && !x.Protected)
		d.CanEdit = editable && u.Can("system.users")
		d.CanGrant = editable && u.Can("system.grant")
		d.CanReset = d.CanEdit && !x.Disabled && (root || u.Role == "admin")
	}
	if r.Method == "POST" && r.PostFormValue("action") == "reset" {
		if !d.CanReset {
			web.Fail(w, r, 403, "没有重置该账号密码的权限")
			return
		}
		if !a.Allow(fmt.Sprintf("admin-reset:%d", u.ID), 6, time.Minute) {
			web.Fail(w, r, 429, "重置过于频繁，请稍后重试")
			return
		}
		_, password, err := accounts.ResetPassword(ctx, tx, x.StudentID)
		if err != nil || adminCommit(ctx, tx, u.ID, "reset", d) != nil {
			adminFail(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		fmt.Fprint(w, password)
		return
	}
	if d.CanGrant && r.Method == "GET" {
		rows, e := tx.Query(ctx, `SELECT d.permission,d.allowed,coalesce(p.allowed::text,'inherit') FROM permission_defaults d LEFT JOIN user_permissions p ON d.permission=p.permission AND p.user_id=$1`, x.ID)
		if e != nil {
			adminFail(w, r)
			return
		}
		settings := map[string]permRow{}
		for rows.Next() {
			var key string
			var row permRow
			if rows.Scan(&key, &row.Base, &row.Setting) != nil {
				rows.Close()
				adminFail(w, r)
				return
			}
			settings[key] = row
		}
		if rows.Err() != nil {
			adminFail(w, r)
			return
		}
		for _, p := range web.Permissions {
			adminOnly := !a.PermissionActive(p.Key, x.Role)
			if adminOnly && !(d.Creating && root && a.PermissionActive(p.Key, "admin")) {
				continue
			}
			if !a.ForumEnabled {
				switch p.Key {
				case "docs.post":
					p.Name = "发布资料与公告"
				case "docs.manage":
					p.Name = "删除资料与公告"
				case "docs.moderate":
					p.Name = "审核资料与公告"
				case "forum.words":
					p.Group = "教程资料"
				}
			}
			if (d.Defaults || !root) && !p.Default {
				continue
			}
			v := settings[p.Key]
			v.Permission = p
			v.AdminOnly = adminOnly
			d.Perms = append(d.Perms, v)
		}
		if root && !d.Defaults {
			rows, err := tx.Query(ctx, `SELECT t.id,r.title,t.name,coalesce(v.assigned,false),m.user_id IS NOT NULL
 FROM race_tracks t JOIN races r ON r.id=t.race_id
 LEFT JOIN race_review_tracks v ON v.track_id=t.id AND v.user_id=$1
 LEFT JOIN race_members m ON m.track_id=t.id AND m.user_id=$1
 WHERE r.self_submit OR v.assigned OR EXISTS (SELECT FROM race_teams g JOIN race_submissions x ON x.team_id=g.id WHERE g.track_id=t.id)
 ORDER BY r.id DESC,t.id`, x.ID)
			if err == nil {
				d.ReviewTracks, err = pgx.CollectRows(rows, pgx.RowToStructByPos[reviewTrack])
			}
			if err != nil {
				adminFail(w, r)
				return
			}
		}
	}
	if r.Method == "GET" {
		tx.Rollback(ctx)
		if d.Creating {
			a.Render(w, r, "admin_register", "注册账号", "admin", d)
			return
		}
		if r.URL.Query().Get("created") == "1" {
			d.Search = "注册成功"
		} else if r.URL.Query().Get("saved") == "1" {
			d.Search = "已保存"
		}
		a.Render(w, r, "admin_settings", "权限与资料", "admin", d)
		return
	}
	action := r.PostFormValue("action")
	switch {
	case action == "permissions" && d.CanGrant:
		if !a.savePermissions(w, r, tx, &d) {
			return
		}
	case action == "profile" && d.CanEdit:
		if msg := accounts.ReadAdminProfile(r, &x.User); msg != "" {
			web.Fail(w, r, 400, msg)
			return
		}
		_, err = tx.Exec(ctx, `UPDATE users SET name=$1,student_id=$2,class=$3,grade=$4,qq=$5,email_verified=email_verified AND email=$6,email=$6,phone=$7 WHERE id=$8`, x.Name, x.StudentID, x.Class, x.Grade, x.QQ, x.Email, x.Phone, x.ID)
		if err != nil {
			web.Fail(w, r, 409, "无法保存，请检查学号、QQ 或邮箱是否已被使用")
			return
		}
	case action == "disable" && d.CanEdit:
		_, err = tx.Exec(ctx, "UPDATE users SET disabled=$1 WHERE id=$2", r.PostFormValue("disabled") == "true", x.ID)
	default:
		web.Fail(w, r, 403, "没有修改权限")
		return
	}
	if err == nil && (action == "disable" || action == "profile") {
		_, err = tx.Exec(ctx, "DELETE FROM sessions WHERE user_id=$1", x.ID)
	}
	if err == nil {
		err = adminCommit(ctx, tx, u.ID, action, d)
	}
	if err != nil {
		adminFail(w, r)
		return
	}
	http.Redirect(w, r, r.URL.Path+"?saved=1", 303)
}

func (a *handler) savePermissions(w http.ResponseWriter, r *http.Request, tx pgx.Tx, d *adminPage) bool {
	ctx := r.Context()
	root := web.Current(r).Role == "root"
	x := &d.Target
	if root && !d.Defaults && !d.Creating {
		role := r.PostFormValue("role")
		if role != "admin" && role != "user" {
			web.Fail(w, r, 400, "角色无效")
			return false
		}
		if _, err := tx.Exec(ctx, "UPDATE users SET role=$1 WHERE id=$2", role, x.ID); err != nil {
			adminFail(w, r)
			return false
		}
	}
	for _, p := range web.Permissions {
		active := a.PermissionActive(p.Key, x.Role)
		if !active || !d.CanGrant || (d.Defaults || !root) && !p.Default {
			if r.PostForm.Has(p.Key) && (d.Creating || !active) {
				web.Fail(w, r, 403, "不允许修改该权限")
				return false
			}
			continue
		}
		value := r.PostFormValue(p.Key)
		if d.Creating && (!r.PostForm.Has(p.Key) || value == "inherit") {
			continue
		}
		var err error
		if value == "inherit" && !d.Defaults {
			_, err = tx.Exec(ctx, "DELETE FROM user_permissions WHERE user_id=$1 AND permission=$2", x.ID, p.Key)
		} else if value != "true" && value != "false" {
			web.Fail(w, r, 400, "请完整提交权限设置")
			return false
		} else if d.Defaults {
			_, err = tx.Exec(ctx, "UPDATE permission_defaults SET allowed=$1 WHERE permission=$2", value == "true", p.Key)
		} else {
			_, err = tx.Exec(ctx, `INSERT INTO user_permissions VALUES($1,$2,$3) ON CONFLICT(user_id,permission) DO UPDATE SET allowed=excluded.allowed`, x.ID, p.Key, value == "true")
		}
		if err != nil {
			adminFail(w, r)
			return false
		}
	}
	if !root || d.Defaults {
		return true
	}
	var tracks []int64
	if r.PostFormValue("race.review") == "true" {
		for _, raw := range r.PostForm["review_track"] {
			id, parseErr := strconv.ParseInt(raw, 10, 64)
			if parseErr != nil || id < 1 {
				web.Fail(w, r, 400, "审核组别无效")
				return false
			}
			tracks = append(tracks, id)
		}
		if len(tracks) == 0 {
			web.Fail(w, r, 400, "请至少选择一个未参赛的审核组别")
			return false
		}
	}
	if !d.Creating {
		if _, err := tx.Exec(ctx, `UPDATE race_review_tracks SET assigned=false WHERE user_id=$1 AND assigned`, x.ID); err != nil {
			adminFail(w, r)
			return false
		}
	}
	if len(tracks) != 0 {
		cmd, err := tx.Exec(ctx, `INSERT INTO race_review_tracks(user_id,track_id,assigned)
 SELECT $1,t.id,true FROM race_tracks t WHERE t.id=ANY($2::bigint[])
 AND NOT EXISTS (SELECT FROM race_members WHERE user_id=$1 AND track_id=t.id)
 ON CONFLICT (user_id,track_id) DO UPDATE SET assigned=true`, x.ID, tracks)
		if err != nil {
			adminFail(w, r)
			return false
		}
		if cmd.RowsAffected() != int64(len(tracks)) {
			web.Fail(w, r, 400, "组别不存在、重复或该账号已参赛，请重新选择")
			return false
		}
	}
	return true
}

func adminCommit(ctx context.Context, tx pgx.Tx, actor int64, action string, d adminPage) error {
	detail := fmt.Sprintf("用户 #%d", d.Target.ID)
	if d.Defaults {
		detail = "全站默认权限"
	}
	label := map[string]string{"register": "注册账号", "permissions": "修改权限", "profile": "修改资料", "disable": "更改账号状态", "reset": "重置密码"}[action]
	if _, err := tx.Exec(ctx, "INSERT INTO audit_log(actor,action,detail) VALUES($1,$2,$3)", actor, label, detail); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
