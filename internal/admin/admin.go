package admin

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"smartcar/internal/accounts"
	"smartcar/internal/web"
)

type accountInfo struct {
	web.User
	Disabled, Verified, Protected bool
}
type permRow struct {
	web.Permission
	Setting string
	Base    bool
}
type reviewTrack struct {
	ID               int64
	Title, Name      string
	Assigned, Joined bool
}
type adminPage struct {
	Items                       []accountInfo
	Target                      accountInfo
	Perms                       []permRow
	ReviewTracks                []reviewTrack
	Search                      string
	Prev, Next                  int
	CanEdit, CanGrant, Defaults bool
	CanReset                    bool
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
func (a *handler) userList(w http.ResponseWriter, r *http.Request) {
	d, offset := adminPager(r)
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

func (a *handler) userSettings(w http.ResponseWriter, r *http.Request) {
	u := web.Current(r)
	root := u.Role == "root"
	d := adminPage{Defaults: r.PathValue("id") == ""}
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
	} else {
		id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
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
	event := web.AuditEvent{Category: "权限", Detail: fmt.Sprintf("用户 #%d", x.ID)}
	if d.Defaults {
		event.Detail = "全站默认权限"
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
		event.Action = "重置密码"
		if err != nil || adminCommit(ctx, tx, u.ID, event) != nil {
			adminFail(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		fmt.Fprint(w, password)
		return
	}
	if d.CanGrant {
		query := `SELECT d.permission,d.allowed,coalesce(p.allowed::text,'inherit') FROM permission_defaults d LEFT JOIN user_permissions p ON d.permission=p.permission AND p.user_id=$1`
		if d.Defaults && r.Method == "POST" {
			query += " ORDER BY d.permission FOR UPDATE OF d"
		}
		rows, e := tx.Query(ctx, query, x.ID)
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
			if !a.PermissionActive(p.Key, x.Role) {
				if r.Method == "POST" && r.PostFormValue("action") == "permissions" && r.PostForm.Has(p.Key) {
					web.Fail(w, r, 403, "当前模式下无法修改该权限")
					return
				}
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
			d.Perms = append(d.Perms, v)
		}
		if r.Method == "GET" && root && !d.Defaults {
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
		if r.URL.Query().Get("saved") == "1" {
			d.Search = "已保存"
		}
		a.Render(w, r, "admin_settings", "权限与资料", "admin", d)
		return
	}
	action := r.PostFormValue("action")
	switch {
	case action == "permissions" && d.CanGrant:
		event.Action = "修改权限"
		event.Before, event.After = web.AuditState{}, web.AuditState{}
		if root && !d.Defaults {
			role := r.PostFormValue("role")
			if role != "admin" && role != "user" {
				web.Fail(w, r, 400, "角色无效")
				return
			}
			if role != x.Role {
				event.Before["角色"], event.After["角色"] = x.Role, role
			}
			_, err = tx.Exec(ctx, "UPDATE users SET role=$1 WHERE id=$2", role, x.ID)
		}
		for _, p := range d.Perms {
			if err != nil {
				break
			}
			value := r.PostFormValue(p.Key)
			old := p.Setting
			if d.Defaults {
				old = strconv.FormatBool(p.Base)
			}
			if old != value {
				labels := map[string]string{"inherit": "跟随默认", "true": "允许", "false": "禁止"}
				key := p.Group + " · " + p.Name
				event.Before[key], event.After[key] = labels[old], labels[value]
			}
			if value == "inherit" && !d.Defaults {
				_, err = tx.Exec(ctx, "DELETE FROM user_permissions WHERE user_id=$1 AND permission=$2", x.ID, p.Key)
			} else if value != "true" && value != "false" {
				web.Fail(w, r, 400, "请完整提交权限设置")
				return
			} else if d.Defaults {
				_, err = tx.Exec(ctx, "UPDATE permission_defaults SET allowed=$1 WHERE permission=$2", value == "true", p.Key)
			} else {
				_, err = tx.Exec(ctx, `INSERT INTO user_permissions VALUES($1,$2,$3) ON CONFLICT(user_id,permission) DO UPDATE SET allowed=excluded.allowed`, x.ID, p.Key, value == "true")
			}
		}
		if err == nil && root && !d.Defaults {
			var tracks []int64
			if r.PostFormValue("race.review") == "true" {
				for _, raw := range r.PostForm["review_track"] {
					id, parseErr := strconv.ParseInt(raw, 10, 64)
					if parseErr != nil || id < 1 {
						web.Fail(w, r, 400, "审核组别无效")
						return
					}
					tracks = append(tracks, id)
				}
				if len(tracks) == 0 {
					web.Fail(w, r, 400, "请至少选择一个未参赛的审核组别")
					return
				}
			}
			var previous string
			if err = tx.QueryRow(ctx, assignedTracks, x.ID).Scan(&previous); err == nil {
				_, err = tx.Exec(ctx, `UPDATE race_review_tracks SET assigned=false WHERE user_id=$1 AND assigned`, x.ID)
			}
			if err == nil && len(tracks) != 0 {
				cmd, e := tx.Exec(ctx, `INSERT INTO race_review_tracks(user_id,track_id,assigned)
 SELECT $1,t.id,true FROM race_tracks t WHERE t.id=ANY($2::bigint[])
 AND NOT EXISTS (SELECT FROM race_members WHERE user_id=$1 AND track_id=t.id)
 ON CONFLICT (user_id,track_id) DO UPDATE SET assigned=true`, x.ID, tracks)
				if e == nil && cmd.RowsAffected() != int64(len(tracks)) {
					web.Fail(w, r, 400, "组别不存在、重复或该账号已参赛，请重新选择")
					return
				}
				err = e
			}
			if err == nil {
				var current string
				err = tx.QueryRow(ctx, assignedTracks, x.ID).Scan(&current)
				if previous != current {
					event.Before["审核组别"], event.After["审核组别"] = previous, current
				}
			}
		}
	case action == "profile" && d.CanEdit:
		event.Action = "修改资料"
		get := func(k string) string { return strings.TrimSpace(r.PostFormValue(k)) }
		x.Name = get("name")
		x.StudentID = strings.ToLower(get("student_id"))
		x.Class = get("class")
		x.Grade = get("grade")
		x.QQ = get("qq")
		x.Email = strings.ToLower(get("email"))
		x.Phone = get("phone")
		if msg := accounts.ProfileError(x.User); msg != "" {
			web.Fail(w, r, 400, msg)
			return
		}
		if x.StudentID == "admin" {
			web.Fail(w, r, 400, "该学号为系统保留账号")
			return
		}
		_, err = tx.Exec(ctx, `UPDATE users SET name=$1,student_id=$2,class=$3,grade=$4,qq=$5,email_verified=email_verified AND email=$6,email=$6,phone=$7 WHERE id=$8`, x.Name, x.StudentID, x.Class, x.Grade, x.QQ, x.Email, x.Phone, x.ID)
		if err != nil {
			web.Fail(w, r, 409, "无法保存，请检查学号、QQ 或邮箱是否已被使用")
			return
		}
	case action == "disable" && d.CanEdit:
		disabled := r.PostFormValue("disabled") == "true"
		status := map[bool]string{false: "正常", true: "已停用"}
		event.Action = "更改账号状态"
		event.Before, event.After = web.AuditState{"账号状态": status[x.Disabled]}, web.AuditState{"账号状态": status[disabled]}
		_, err = tx.Exec(ctx, "UPDATE users SET disabled=$1 WHERE id=$2", disabled, x.ID)
	default:
		web.Fail(w, r, 403, "没有修改权限")
		return
	}
	if err == nil && (action == "disable" || action == "profile") {
		_, err = tx.Exec(ctx, "DELETE FROM sessions WHERE user_id=$1", x.ID)
	}
	if err == nil {
		err = adminCommit(ctx, tx, u.ID, event)
	}
	if err != nil {
		adminFail(w, r)
		return
	}
	http.Redirect(w, r, r.URL.Path+"?saved=1", 303)
}

const assignedTracks = `SELECT coalesce(string_agg(r.title||' · '||t.name||' #'||t.id, '、' ORDER BY t.id),'无')
 FROM race_review_tracks v JOIN race_tracks t ON t.id=v.track_id JOIN races r ON r.id=t.race_id
 WHERE v.user_id=$1 AND v.assigned`

func adminCommit(ctx context.Context, tx pgx.Tx, actor int64, event web.AuditEvent) error {
	if err := event.Record(ctx, tx, actor); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
