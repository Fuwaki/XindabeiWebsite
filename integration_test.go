package main

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"smartcar/internal/testkit"
	"smartcar/internal/web"
)

func seedUsers(t *testing.T, a *web.App, n int) {
	t.Helper()
	ctx := t.Context()
	_, err := a.DB.Exec(ctx, `INSERT INTO users(name,qq,email,grade,student_id,class,phone,password_hash,role)
 SELECT '成员'||i, (100000+i)::text, i||'@test.local','25','025-a'||i,'A','1','-',CASE WHEN i=1 THEN 'root' ELSE 'user' END FROM generate_series(1,$1::int) i`, n)
	if err != nil {
		t.Fatal(err)
	}
	_, err = a.DB.Exec(ctx, `INSERT INTO sessions(token_hash,user_id,expires_at)
 SELECT sha256(convert_to('race-test-session-id-'||id,'UTF8')),id,now()+interval '1 hour' FROM users WHERE id<=1000`)
	if err != nil {
		t.Fatal(err)
	}
}
func browserChecked(r *http.Request) {
	r.AddCookie(&http.Cookie{Name: "sc_codec", Value: "avc1"})
}

func requestAs(t *testing.T, a *web.App, h http.Handler, id int, path string, values url.Values, want int) string {
	t.Helper()
	method := "GET"
	if values != nil {
		method = "POST"
	}
	req := httptest.NewRequest(method, path, strings.NewReader(values.Encode()))
	// Give each participant a separate IP budget in multi-user workflows.
	req.RemoteAddr = fmt.Sprintf("[2001:db8::%x]:1234", id)
	browserChecked(req)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if id != 0 {
		token := fmt.Sprint("race-test-session-id-", id)
		req.AddCookie(&http.Cookie{Name: web.SessionCookie, Value: token})
		mac := hmac.New(sha256.New, a.Secret)
		mac.Write([]byte("session:" + token))
		req.Header.Set("X-CSRF-Token", base64.RawURLEncoding.EncodeToString(mac.Sum(nil)))
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != want {
		t.Fatalf("%s expected %d got %d: %s", path, want, rec.Code, rec.Body.String())
	}
	return rec.Body.String()
}
func TestRaceRegistration(t *testing.T) {
	a := testkit.New(t)
	seedUsers(t, a, 3)
	h := routes(a)
	run := func(uid int, path string, v url.Values, code int) string {
		return requestAs(t, a, h, uid, path, v, code)
	}
	run(1, "/races/new", nil, 200)
	form := url.Values{"title": {"信达杯"}, "start": {"2020-01-01T09:00"}, "end": {"2098-12-25T08:00"}, "min": {"1"}, "max": {"2"}, "track": {"甲", "乙"}, "unit": {"s", "分"}, "order": {"asc", "desc"}, "fields": {"学号"}, "board": {"on"}}
	run(2, "/races/new", form, 403)
	run(1, "/races/new", form, 400)
	form.Set("fields", "专业班级")
	run(1, "/races/new", form, 303)
	run(1, "/races/1/edit", nil, 200)
	run(0, "/races", nil, 200)
	run(2, "/tracks/1/signup", nil, 200)
	v := url.Values{"team": {"甲队"}, "name1": {"成员2"}, "student_id1": {"025-a2"}, "f1_0": {"自动化二班"}, "name2": {"成员3"}, "f2_0": {"自动化三班"}}
	run(2, "/tracks/1/signup", v, 400)
	v.Set("student_id2", "100003") // A matching QQ is not a student ID.
	run(2, "/tracks/1/signup", v, 400)
	v.Set("student_id2", "025-a1")
	run(2, "/tracks/1/signup", v, 400)
	v.Set("student_id2", " 025-A3 ")
	v.Set("name3", "成员1")
	run(2, "/tracks/1/signup", v, 400)
	v.Del("name3")
	run(2, "/tracks/1/signup", v, 303)
	v.Set("team", "新队")
	run(2, "/tracks/1/signup", v, 400)
	if _, err := a.DB.Exec(t.Context(), "UPDATE users SET email='' WHERE id=3"); err != nil {
		t.Fatal(err)
	}
	run(2, "/tracks/2/signup", v, 303)
	var recipients string
	if err := a.DB.QueryRow(t.Context(), "SELECT string_agg(recipient,',' ORDER BY recipient) FROM mail_queue").Scan(&recipients); err != nil || recipients != "2@test.local,2@test.local,3@test.local" {
		t.Fatalf("queue %q %v", recipients, err)
	}
	for _, uid := range []int{2, 3} {
		mine := run(uid, "/races", nil, 200)
		if !strings.Contains(mine, "甲队") || strings.Contains(mine, "申请退出") {
			t.Fatal("registration missing or withdrawal still offered")
		}
		run(uid, "/tracks/1/withdraw", url.Values{}, 404)
	}
	run(0, "/tracks/1/board", nil, 303)
	if strings.Contains(run(2, "/tracks/1/board", nil, 200), "甲队") {
		t.Fatal("unscored team listed")
	}
	run(2, "/tracks/1/entries", nil, 403)
	entries := run(1, "/tracks/1/entries", nil, 200)
	if !strings.Contains(entries, "025-a3") || !strings.Contains(entries, "自动化三班") || strings.Contains(entries, "100003") {
		t.Fatal("roster should contain the registered student ID and extra answers, not QQ")
	}
	if strings.Contains(run(1, "/tracks/1/score", nil, 200), "025-a3") {
		t.Fatal("student ID visible to scorer")
	}
	var team int64
	if err := a.DB.QueryRow(t.Context(), "SELECT id FROM race_teams WHERE track_id=1").Scan(&team); err != nil {
		t.Fatal(err)
	}
	run(1, "/tracks/1/score", url.Values{"team": {fmt.Sprint(team)}, "score": {"5.120"}}, 303)
	board := run(2, "/tracks/1/board", nil, 200)
	if !strings.Contains(board, "5.12") || strings.Contains(board, "自动化三班") || strings.Contains(board, "025-a3") || strings.Contains(board, "100003") {
		t.Fatal("board missing score or showing private data")
	}
	remove := url.Values{"team": {fmt.Sprint(team)}, "user": {"3"}, "decision": {"remove"}}
	run(2, "/tracks/1/entries", remove, 403)
	run(3, "/tracks/1/entries", remove, 403)
	run(1, "/tracks/2/entries", remove, 400)
	run(1, "/tracks/1/entries", remove, 303)
	board = run(2, "/tracks/1/board", nil, 200)
	if !strings.Contains(board, "5.12") || strings.Contains(board, "成员3") || strings.Contains(run(3, "/races", nil, 200), "甲队") {
		t.Fatal("removing one teammate must preserve the team's score and revoke membership")
	}
	remove.Set("user", "2")
	run(1, "/tracks/1/entries", remove, 400)
	remove.Set("decision", "dissolve")
	run(1, "/tracks/1/entries", remove, 303)
	if strings.Contains(run(2, "/tracks/1/board", nil, 200), "甲队") {
		t.Fatal("dissolved team still ranked")
	}
	form.Del("board")
	run(1, "/races/1/edit", form, 303)
	run(1, "/tracks/1/board", nil, 404)
}

func TestMinimumTeamRemoval(t *testing.T) {
	a := testkit.New(t)
	seedUsers(t, a, 4)
	h := routes(a)
	_, err := a.DB.Exec(t.Context(), `INSERT INTO races(title,details,reg_start,reg_end,minimum,maximum,fields,board) VALUES ('竞赛','',now(),now()+interval '1 day',2,3,'{}',true);
 INSERT INTO race_tracks(race_id,name,unit,ascending) VALUES (1,'赛道','s',true);
 INSERT INTO race_teams(track_id,name,score) VALUES (1,'三人队',0);
 INSERT INTO race_members(track_id,team_id,user_id,position,answers) SELECT 1,1,i,i-1,'{}' FROM generate_series(2,4) i;`)
	if err != nil {
		t.Fatal(err)
	}
	const path = "/tracks/1/entries"
	remove := url.Values{"team": {"1"}, "user": {"4"}, "decision": {"remove"}}
	requestAs(t, a, h, 1, path, remove, 303)
	// An administrator still viewing the three-person roster cannot silently disband the team.
	remove.Set("user", "3")
	requestAs(t, a, h, 1, path, remove, 400)
	if !strings.Contains(requestAs(t, a, h, 2, "/tracks/1/board", nil, 200), `data-score="0"`) {
		t.Fatal("zero score should remain ranked")
	}
	remove.Set("decision", "dissolve")
	requestAs(t, a, h, 1, path, remove, 303)
	if strings.Contains(requestAs(t, a, h, 1, path, nil, 200), "三人队") {
		t.Fatal("below-minimum team still registered")
	}
}

// Optional loopback fan-out measurement; heap includes all HTTP clients.
func TestRaceSSELoad(t *testing.T) {
	if os.Getenv("TEST_RACE_LOAD") != "1" {
		t.Skip("set TEST_RACE_LOAD=1 for 1000 clients")
	}
	a := testkit.New(t)
	seedUsers(t, a, 30000)
	_, err := a.DB.Exec(t.Context(), `INSERT INTO forum_posts(board,author_id,title,body) SELECT 'tech',id,'技术交流'||id,repeat('测试正文',100) FROM users;
 INSERT INTO races(title,details,reg_start,reg_end,minimum,maximum,fields,board) VALUES ('信达杯','',now(),now()+interval '1 day',1,3,'{}',true);
 INSERT INTO race_tracks(race_id,name,unit,ascending) VALUES (1,'赛道','s',true);
 INSERT INTO race_teams(track_id,name) SELECT 1,'队'||i FROM generate_series(1,100) i;
 INSERT INTO race_members(track_id,team_id,user_id,position,answers) SELECT 1,id,id,1,'{}' FROM race_teams;`)
	if err != nil {
		t.Fatal(err)
	}
	h := routes(a)
	measure := func(path string, assets ...string) {
		start := time.Now()
		html := requestAs(t, a, h, 1, path, nil, 200)
		duration := time.Since(start)
		var compressed bytes.Buffer
		total := 0
		for _, name := range append([]string{""}, assets...) {
			content := []byte(html)
			if name != "" {
				var e error
				content, e = web.Asset(name)
				if e != nil {
					t.Fatal(e)
				}
			}
			total += len(content)
			z := gzip.NewWriter(&compressed)
			if _, e := z.Write(content); e != nil {
				t.Fatal(e)
			}
			if e := z.Close(); e != nil {
				t.Fatal(e)
			}
		}
		t.Logf("%s first request %v, HTML + assets %d bytes, gzip %d bytes", path, duration, total, compressed.Len())
	}
	measure("/races", "site.css", "race.css", "site.js", "browser.js", "mark.svg")
	measure("/tracks/1/board", "site.css", "race.css", "site.js", "browser.js", "race.js", "mark.svg")
	server := httptest.NewServer(h)
	defer server.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	const clients = 1000
	ready := make(chan error, clients)
	received := make(chan error, clients)
	dials := make(chan struct{}, 32)
	start := time.Now()
	for i := 1; i <= clients; i++ {
		dials <- struct{}{}
		go func(user int) {
			req, _ := http.NewRequestWithContext(ctx, "GET", server.URL+"/tracks/1/events?v=0", nil)
			browserChecked(req)
			req.AddCookie(&http.Cookie{Name: web.SessionCookie, Value: fmt.Sprint("race-test-session-id-", user)})
			res, err := server.Client().Do(req)
			<-dials
			if err != nil {
				ready <- err
				return
			}
			defer res.Body.Close()
			scanner := bufio.NewScanner(res.Body)
			if !scanner.Scan() || scanner.Text() != "retry:3000" {
				ready <- fmt.Errorf("failed to start %s %v", res.Status, scanner.Err())
				return
			}
			ready <- nil
			for scanner.Scan() {
				if strings.HasPrefix(scanner.Text(), "data:") {
					if scanner.Text() != `data:[1,"17.123","","队1","成员1"]` {
						received <- fmt.Errorf("wrong event %q", scanner.Text())
						return
					}
					received <- nil
					return
				}
			}
			received <- fmt.Errorf("disconnected %v", scanner.Err())
		}(i)
	}
	for range clients {
		if err := <-ready; err != nil {
			t.Fatal(err)
		}
	}
	connect := time.Since(start)
	time.Sleep(26 * time.Second) // span one heartbeat and permission recheck
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	start = time.Now()
	requestAs(t, a, h, 1, "/tracks/1/score", url.Values{"team": {"1"}, "score": {"17.123"}}, 303)
	for range clients {
		if err := <-received; err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("30k users + 30k posts, %d SSE clients, connect %v, score to all %v, combined HeapAlloc %.1f MiB, Sys %.1f MiB", clients, connect, time.Since(start), float64(mem.HeapAlloc)/(1<<20), float64(mem.Sys)/(1<<20))
}
