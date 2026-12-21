package race

import (
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"smartcar/internal/outbox"
	"smartcar/internal/web"
)

type racePage struct {
	Race       race
	Track      raceTrack
	Slots      []int
	Entries    []raceEntry
	Rows       []raceRow
	Scoring    bool
	History    []attempt
	Prev, Next int
}

func (s *raceApp) signup(w http.ResponseWriter, r *http.Request) {
	e, t, err := raceTrackInfo(r.Context(), s.DB, raceID(r.PathValue("id")), false)
	if err != nil {
		raceError(w, r, err)
		return
	}
	if !e.Open() {
		web.Fail(w, r, 400, "不在报名时间内")
		return
	}
	d := racePage{Race: e, Track: t}
	for i := 1; i <= e.Max; i++ {
		d.Slots = append(d.Slots, i)
	}
	s.Render(w, r, "race_signup", "队伍报名", "races", d)
}

type raceChange func(*http.Request, pgx.Tx, race, raceTrack) (int64, error)

// A track row lock serializes each roster/score edit and revision. No DB connection
// is retained while streaming. Missed or reordered notifications trigger a resync.
func (s *raceApp) change(fn raceChange) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		tx, err := s.DB.Begin(ctx)
		if err != nil {
			raceError(w, r, err)
			return
		}
		defer tx.Rollback(ctx)
		e, t, err := raceTrackInfo(ctx, tx, raceID(r.PathValue("id")), true)
		if err != nil {
			raceError(w, r, err)
			return
		}
		id, err := fn(r, tx, e, t)
		var event raceEvent
		if err == nil && id != 0 {
			_, err = tx.Exec(ctx, "UPDATE race_tracks SET revision=revision+1 WHERE id=$1", t.ID)
			if err == nil && e.Board {
				event, err = raceDelta(ctx, tx, t, id, strings.HasSuffix(r.URL.Path, "/score") || strings.HasSuffix(r.URL.Path, "/submit"))
			}
		}
		if err == nil {
			err = tx.Commit(ctx)
		}
		if err != nil {
			if pg, ok := err.(*pgconn.PgError); ok && pg.Code == "23505" {
				err = raceProblem("本赛道已有同名队伍，或队员已报名")
			}
			raceError(w, r, err)
			return
		}
		if e.Board && id != 0 {
			s.hub.publish(t.ID, event)
		}
		s.Audit(r, r.Pattern, fmt.Sprintf("track=%d team=%d member=%d approved=%t submission=%d restore=%t", t.ID, id, raceID(r.PostFormValue("user")), r.PostFormValue("decision") == "approve" && strings.HasSuffix(r.URL.Path, "entries"), raceID(r.PostFormValue("submission")), r.PostFormValue("decision") == "restore"))
		dst := "/races"
		if strings.HasSuffix(r.URL.Path, "/score") || strings.HasSuffix(r.URL.Path, "/entries") || strings.HasSuffix(r.URL.Path, "/submit") {
			dst = r.URL.Path
		}
		http.Redirect(w, r, dst, 303)
	}
}

func (s *raceApp) register(r *http.Request, tx pgx.Tx, e race, t raceTrack) (int64, error) {
	if !e.Open() {
		return 0, raceProblem("不在报名时间内")
	}
	get := func(k string) string { return strings.TrimSpace(r.PostFormValue(k)) }
	team := get("team")
	if !raceText(team, 32) {
		return 0, raceProblem("队名应为 1–32 字")
	}
	// Reject mismatched forms (including stale roster sizes) before creating a team.
	for key, values := range r.PostForm {
		if key == "team" || key == "csrf" {
			continue
		}
		k := strings.TrimPrefix(strings.TrimPrefix(key, "name"), "qq")
		if field, ok := strings.CutPrefix(key, "f"); ok {
			slot, index, found := strings.Cut(field, "_")
			n, err := strconv.Atoi(index)
			if !found || err != nil || n < 0 || n >= len(e.Fields) {
				return 0, raceProblem("附加字段不匹配，请重新打开报名表")
			}
			k = slot
		}
		if n := raceID(k); n == 0 || n > int64(e.Max) || len(values) != 1 {
			return 0, raceProblem("报名人数或字段不匹配，请重新打开报名表")
		}
	}
	ctx := r.Context()
	var id int64
	err := tx.QueryRow(ctx, "INSERT INTO race_teams(track_id,name) VALUES ($1,$2) RETURNING id", t.ID, team).Scan(&id)
	if err != nil {
		return 0, err
	}
	var recipients []string
	for i := 1; i <= e.Max; i++ {
		key := strconv.Itoa(i)
		name, qq := get("name"+key), get("qq"+key)
		answers := make([]string, len(e.Fields))
		empty := name == "" && qq == ""
		for j := range answers {
			answers[j] = get("f" + key + "_" + strconv.Itoa(j))
			empty = empty && answers[j] == ""
		}
		if i > e.Min && empty {
			continue
		}
		if !raceText(name, 80) || !raceText(qq, 20) {
			return 0, raceProblem("请完整填写队员姓名和 QQ")
		}
		for j, v := range answers {
			if !raceText(v, 128) {
				return 0, raceProblem("请填写每名队员的" + e.Fields[j] + "（限 128 字）")
			}
		}
		var uid int64
		var email string
		err = tx.QueryRow(ctx, "SELECT id,email FROM users WHERE name=$1 AND qq=$2 AND has_permission(id,'race.signup') FOR SHARE", name, qq).Scan(&uid, &email)
		if err == pgx.ErrNoRows {
			return 0, raceProblem("队员 " + key + " 的姓名和 QQ 未匹配到可报名账号")
		}
		if err != nil {
			return 0, err
		}
		if i == 1 && web.Current(r).ID != uid {
			return 0, raceProblem("队员 1 须为当前登录用户")
		}
		_, err = tx.Exec(ctx, "INSERT INTO race_members(track_id,team_id,user_id,position,answers) VALUES ($1,$2,$3,$4,$5)", t.ID, id, uid, i, answers)
		if err != nil {
			return 0, err
		}
		recipients = append(recipients, email)
	}
	body := fmt.Sprintf("你已加入“%s”，成功报名%s · %s。\n如非本人同意，请在竞赛报名页申请退出。\n%s/races", team, e.Title, t.Name, s.Origin)
	for _, email := range recipients {
		if err = outbox.Enqueue(ctx, tx, email, "竞赛报名成功", body); err != nil {
			return 0, err
		}
	}
	return id, nil
}

func (s *raceApp) withdraw(r *http.Request, tx pgx.Tx, e race, t raceTrack) (int64, error) {
	cmd, err := tx.Exec(r.Context(), "UPDATE race_members SET withdrawal='pending' WHERE track_id=$1 AND user_id=$2 AND withdrawal<>'pending'", t.ID, web.Current(r).ID)
	if err == nil && cmd.RowsAffected() != 1 {
		err = raceProblem("未报名该赛道或已有待审申请")
	}
	return 0, err
}
func (s *raceApp) decide(r *http.Request, tx pgx.Tx, e race, t raceTrack) (int64, error) {
	ctx := r.Context()
	uid := raceID(r.PostFormValue("user"))
	decision := r.PostFormValue("decision")
	if decision != "approve" && decision != "reject" {
		return 0, raceProblem("请选择审核结果")
	}
	var id int64
	var captain bool
	var count int
	err := tx.QueryRow(ctx, `SELECT team_id,position=1,(SELECT count(*) FROM race_members WHERE team_id=m.team_id)
 FROM race_members m WHERE track_id=$1 AND user_id=$2 AND withdrawal='pending' AND team_id=$3`, t.ID, uid, raceID(r.PostFormValue("team"))).Scan(&id, &captain, &count)
	if err != nil {
		return 0, err
	}
	if decision == "reject" {
		_, err = tx.Exec(ctx, "UPDATE race_members SET withdrawal='rejected' WHERE team_id=$1 AND user_id=$2", id, uid)
		return 0, err
	}
	if captain || count <= e.Min {
		_, err = tx.Exec(ctx, "DELETE FROM race_teams WHERE id=$1", id)
	} else {
		_, err = tx.Exec(ctx, "DELETE FROM race_members WHERE team_id=$1 AND user_id=$2", id, uid)
	}
	return id, err
}

var raceNumber = regexp.MustCompile(`^-?[0-9]{1,9}([.][0-9]{1,3})?$`)

func (s *raceApp) score(r *http.Request, tx pgx.Tx, e race, t raceTrack) (int64, error) {
	if r.PostFormValue("submission") != "" {
		return s.moderateSubmission(r, tx, t)
	}
	if e.Xinda {
		return 0, raceProblem("信达杯请通过视频提交记录复核成绩")
	}
	id := raceID(r.PostFormValue("team"))
	score := strings.TrimSpace(r.PostFormValue("score"))
	if score != "" && !raceNumber.MatchString(score) {
		return 0, raceProblem("成绩最多 9 位整数、3 位小数")
	}
	cmd, err := tx.Exec(r.Context(), "UPDATE race_teams SET score=nullif($1,'')::numeric,manual_score=nullif($1,'')::numeric,manual_at=clock_timestamp(),current_submission=NULL WHERE id=$2 AND track_id=$3", score, id, t.ID)
	if err == nil && cmd.RowsAffected() != 1 {
		err = raceProblem("队伍不存在")
	}
	return id, err
}

type raceEntry struct {
	ID          int64
	Team, Score string
	Members     []raceMember
}
type raceMember struct {
	ID                   int64
	Name, QQ, Withdrawal string
	Captain              bool
	Answers              []string
}

func (s *raceApp) roster(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	e, t, err := raceTrackInfo(ctx, s.DB, raceID(r.PathValue("id")), false)
	if err != nil {
		raceError(w, r, err)
		return
	}
	d := racePage{Race: e, Track: t, Scoring: strings.HasSuffix(r.URL.Path, "/score")}
	rows, err := s.DB.Query(ctx, `SELECT g.id,g.name,coalesce(trim_scale(g.score)::text,''),u.id,u.name,
 CASE WHEN $2 THEN '' ELSE u.qq END, m.withdrawal,m.position=1,CASE WHEN $2 THEN '{}'::text[] ELSE m.answers END
 FROM race_teams g JOIN race_members m ON m.team_id=g.id JOIN users u ON u.id=m.user_id
 WHERE g.track_id=$1 ORDER BY g.id,m.position`, t.ID, d.Scoring)
	if err != nil {
		raceError(w, r, err)
		return
	}
	defer rows.Close()
	var last *raceEntry
	for rows.Next() {
		var entry raceEntry
		var m raceMember
		if err = rows.Scan(&entry.ID, &entry.Team, &entry.Score, &m.ID, &m.Name, &m.QQ, &m.Withdrawal, &m.Captain, &m.Answers); err != nil {
			raceError(w, r, err)
			return
		}
		if last == nil || last.ID != entry.ID {
			d.Entries = append(d.Entries, entry)
			last = &d.Entries[len(d.Entries)-1]
		}
		last.Members = append(last.Members, m)
	}
	if rows.Err() != nil {
		raceError(w, r, rows.Err())
		return
	}
	if d.Scoring {
		if err = s.history(ctx, &d, int(raceID(r.URL.Query().Get("p")))); err != nil {
			raceError(w, r, err)
			return
		}
	}
	s.Render(w, r, "race_roster", "参赛队伍", "races", d)
}
