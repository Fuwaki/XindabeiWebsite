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
)

func TestRaceSort(t *testing.T) {
	rows := []raceRow{{ID: 4}, {ID: 3, Score: "10", Value: 10}, {ID: 2, Score: "10", Value: 10}, {ID: 1, Score: "0"}}
	raceSort(rows, false)
	if rows[0].ID != 2 || rows[1].Rank != 1 || rows[2].Rank != 3 || rows[3].Rank != 0 {
		t.Fatal(rows)
	}
	raceSort(rows, true)
	if rows[0].ID != 1 || rows[2].Rank != 2 || rows[3].Rank != 0 {
		t.Fatal(rows)
	}
}
func TestRaceHub(t *testing.T) {
	var h raceHub
	slow := h.add(1)
	other := h.add(2)
	for range 9 {
		h.publish(1, raceEvent{version: 1})
	}
	if h.total != 1 || len(other) > 0 {
		t.Fatal("incorrect backpressure or track isolation")
	}
	h.remove(1, slow)
	h.remove(2, other)
	if len(h.listeners) != 0 || h.total != 0 {
		t.Fatal("leaked listeners")
	}
}
func raceSeed(t *testing.T, a *App, n int) {
	t.Helper()
	ctx := t.Context()
	_, err := a.db.Exec(ctx, `INSERT INTO users(name,qq,nickname,email,grade,student_id,class,phone,password_hash,role)
 SELECT '成员'||i, (100000+i)::text, '用户'||i, i||'@test.local','25',i::text,'A','1','-',CASE WHEN i=1 THEN 'root' ELSE 'user' END FROM generate_series(1,$1::int) i`, n)
	if err != nil {
		t.Fatal(err)
	}
	_, err = a.db.Exec(ctx, `INSERT INTO sessions(token_hash,user_id,expires_at)
 SELECT sha256(convert_to('race-test-session-id-'||id,'UTF8')),id,now()+interval '1 hour' FROM users WHERE id<=1000`)
	if err != nil {
		t.Fatal(err)
	}
}
func raceHTTP(t *testing.T, a *App, h http.Handler, id int, path string, values url.Values, want int) string {
	t.Helper()
	method := "GET"
	if values != nil {
		method = "POST"
	}
	req := httptest.NewRequest(method, path, strings.NewReader(values.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if id != 0 {
		token := fmt.Sprint("race-test-session-id-", id)
		req.AddCookie(&http.Cookie{Name: authCookie, Value: token})
		mac := hmac.New(sha256.New, a.secret)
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
	a := testApp(t)
	raceSeed(t, a, 3)
	h := a.routes()
	run := func(uid int, path string, v url.Values, code int) string {
		return raceHTTP(t, a, h, uid, path, v, code)
	}
	run(1, "/races/new", nil, 200)
	form := url.Values{"title": {"信达杯"}, "start": {"2020-01-01T09:00"}, "end": {"2098-12-25T08:00"}, "min": {"1"}, "max": {"2"}, "track": {"甲", "乙"}, "unit": {"s", "分"}, "order": {"asc", "desc"}, "fields": {"学号"}, "board": {"on"}}
	run(2, "/races/new", form, 403)
	run(1, "/races/new", form, 303)
	run(1, "/races/1/edit", nil, 200)
	run(0, "/races", nil, 200)
	run(2, "/tracks/1/signup", nil, 200)
	v := url.Values{"team": {"甲队"}, "name1": {"成员2"}, "qq1": {"100002"}, "f1_0": {"学号二"}, "name2": {"成员3"}, "qq2": {"错误"}, "f2_0": {"学号三"}}
	run(2, "/tracks/1/signup", v, 400)
	v.Set("qq2", "100003")
	v.Set("name3", "成员1")
	run(2, "/tracks/1/signup", v, 400)
	v.Del("name3")
	run(2, "/tracks/1/signup", v, 303)
	v.Set("team", "新队")
	run(2, "/tracks/1/signup", v, 400)
	run(2, "/tracks/2/signup", v, 303)
	var queued int
	if err := a.db.QueryRow(t.Context(), "SELECT count(*) FROM mail_queue").Scan(&queued); err != nil || queued != 4 {
		t.Fatalf("queue %d %v", queued, err)
	}
	if !strings.Contains(run(3, "/races", nil, 200), "甲队") {
		t.Fatal("missing teammate registration")
	}
	run(0, "/tracks/1/board", nil, 303)
	run(2, "/tracks/1/entries", nil, 403)
	if !strings.Contains(run(1, "/tracks/1/entries", nil, 200), "学号三") {
		t.Fatal("missing data")
	}
	run(1, "/tracks/1/score", nil, 200)
	var team int64
	if err := a.db.QueryRow(t.Context(), "SELECT id FROM race_teams WHERE track_id=1").Scan(&team); err != nil {
		t.Fatal(err)
	}
	run(1, "/tracks/1/score", url.Values{"team": {fmt.Sprint(team)}, "score": {"5.120"}}, 303)
	board := run(2, "/tracks/1/board", nil, 200)
	if !strings.Contains(board, "5.12") || strings.Contains(board, "学号三") || strings.Contains(board, "100003") {
		t.Fatal("board missing score or showing private data")
	}
	for _, uid := range []int{3, 2} {
		run(uid, "/tracks/1/withdraw", url.Values{}, 303)
		run(1, "/tracks/1/entries", nil, 200)
		run(1, "/tracks/1/entries", url.Values{"team": {fmt.Sprint(team)}, "user": {fmt.Sprint(uid)}, "decision": {"approve"}}, 303)
	}
	if strings.Contains(run(2, "/tracks/1/board", nil, 200), "甲队") {
		t.Fatal("captain withdrawal")
	}
	form.Del("board")
	run(1, "/races/1/edit", form, 303)
	run(1, "/tracks/1/board", nil, 404)
}

// Optional loopback fan-out measurement; heap includes all HTTP clients.
func TestRaceSSELoad(t *testing.T) {
	if os.Getenv("TEST_RACE_LOAD") != "1" {
		t.Skip("set TEST_RACE_LOAD=1 for 1000 clients")
	}
	a := testApp(t)
	raceSeed(t, a, 30000)
	_, err := a.db.Exec(t.Context(), `INSERT INTO forum_posts(board,author_id,title,body) SELECT 'tech',id,'技术交流'||id,repeat('测试正文',100) FROM users;
 INSERT INTO races(title,details,reg_start,reg_end,minimum,maximum,fields,board) VALUES ('信达杯','',now(),now()+interval '1 day',1,3,'{}',true);
 INSERT INTO race_tracks(race_id,name,unit,ascending) VALUES (1,'赛道','s',true);
 INSERT INTO race_teams(track_id,name) SELECT 1,'队'||i FROM generate_series(1,100) i;
 INSERT INTO race_members(track_id,team_id,user_id,position,answers) SELECT 1,id,id,1,'{}' FROM race_teams;`)
	if err != nil {
		t.Fatal(err)
	}
	h := a.routes()
	measure := func(path string, assets ...string) {
		start := time.Now()
		html := raceHTTP(t, a, h, 1, path, nil, 200)
		duration := time.Since(start)
		var compressed bytes.Buffer
		total := 0
		for _, name := range append([]string{""}, assets...) {
			content := []byte(html)
			if name != "" {
				var e error
				content, e = files.ReadFile("static/" + name)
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
	measure("/tech", "site.css", "forum.css", "site.js", "mark.svg")
	measure("/tracks/1/board", "site.css", "race.css", "site.js", "race.js", "mark.svg")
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
			req.AddCookie(&http.Cookie{Name: authCookie, Value: fmt.Sprint("race-test-session-id-", user)})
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
					if scanner.Text() != `data:[1,"17.123"]` {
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
	raceHTTP(t, a, h, 1, "/tracks/1/score", url.Values{"team": {"1"}, "score": {"17.123"}}, 303)
	for range clients {
		if err := <-received; err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("30k users + 30k posts, %d SSE clients, connect %v, score to all %v, combined HeapAlloc %.1f MiB, Sys %.1f MiB", clients, connect, time.Since(start), float64(mem.HeapAlloc)/(1<<20), float64(mem.Sys)/(1<<20))
}
