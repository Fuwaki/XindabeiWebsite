package main

import (
	"fmt"
	"net/url"
	"smartcar/internal/race"
	"smartcar/internal/testkit"
	"strings"
	"testing"
)

func TestCupLifecycle(t *testing.T) {
	a := testkit.New(t)
	seedUsers(t, a, 4)
	ctx := t.Context()
	for range 2 {
		id, err := race.PrepareXinda(ctx, a.DB)
		if id != 1 || err != nil {
			t.Fatal(id, err)
		}
	}
	h := routes(a)
	run := func(user int, path string, v url.Values, status int) string {
		t.Helper()
		return requestAs(t, a, h, user, path, v, status)
	}
	require := func(s string, items ...string) {
		t.Helper()
		for _, v := range items {
			if !strings.Contains(s, v) {
				t.Fatalf("missing %q", v)
			}
		}
	}
	forbid := func(s string, items ...string) {
		t.Helper()
		for _, v := range items {
			if strings.Contains(s, v) {
				t.Fatalf("unexpected %q", v)
			}
		}
	}
	home := run(0, "/races", nil, 200)
	require(home, "待开放", "光电组", "电磁组", "镜头组")
	forbid(home, "1970", "立即报名")
	run(2, "/tracks/1/signup", nil, 400)
	run(2, "/tracks/1/board", nil, 404)
	edit := run(1, "/races/1/edit", nil, 200)
	forbid(edit, "1970", "0001-01-01")
	f := url.Values{"title": {"湖南科技大学第十二届“童派－信达杯”智能汽车竞赛"}, "start": {"2020-01-01T00:00"}, "end": {"2098-01-01T00:00"}, "board": {"on"}, "self_submit": {"on"}, "submit_start": {"2020-01-01T00:00"}, "submit_end": {"2098-01-01T00:00"}}
	run(1, "/races/1/edit", f, 400)
	f.Set("submit_limit", "10")
	run(1, "/races/1/edit", f, 303)
	for i := 1; i <= 3; i++ {
		signup := fmt.Sprintf("/tracks/%d/signup", i)
		run(2, signup, url.Values{"team": {"一队"}, "name1": {"成员2"}, "student_id1": {"025-a2"}}, 303)
		form := run(2, fmt.Sprintf("/tracks/%d/submit", i), nil, 200)
		require(form, "raw_seconds", "missed_loops", "wrong_crossings", "parking_fault", "timing.js")
		for key, track := range map[string]int{"own_driver": 1, "obstacle_removed": 2} {
			if strings.Contains(form, key) != (i == track) {
				t.Fatalf("track %d / %s", i, key)
			}
		}
	}
	run(3, "/tracks/1/signup", url.Values{"team": {"二队"}, "name1": {"成员3"}, "student_id1": {"025-a3"}}, 303)
	post := func(n, uid, team int, v url.Values) string {
		t.Helper()
		vid := fmt.Sprintf("abcdefghijklmnopqrstuvwxy%d", n)
		_, err := a.DB.Exec(ctx, `INSERT INTO race_videos(id,team_id,complete,total,received,fingerprint) VALUES($1,$2,true,100,100,repeat('b',64))`, vid, team)
		if err != nil {
			t.Fatal(err)
		}
		v.Set("video", vid)
		v.Set("team", fmt.Sprint(team))
		run(uid, "/tracks/1/submit", v, 303)
		return vid
	}
	v := post(1, 2, 1, url.Values{"raw_seconds": {"35.001"}, "own_driver": {"on"}, "consent": {"on"}})
	post(2, 2, 1, url.Values{"raw_seconds": {"15.123"}, "parking_fault": {"on"}})
	post(3, 3, 4, url.Values{"raw_seconds": {"30.001"}})
	board := func() string { return run(4, "/tracks/1/board", nil, 200) }
	forbid(board(), "一队", "二队", "30.001", "35.123")
	require(run(1, "/admin/reviews", nil, 200), "自制驱动", "停车", "35.001", "30.001")
	approve := func(id string) {
		t.Helper()
		run(1, "/tracks/1/review", url.Values{"submission": {id}, "decision": {"approve"}}, 303)
	}
	run(1, "/tracks/2/review", url.Values{"submission": {"1"}, "decision": {"approve"}}, 400)
	approve("2")
	require(board(), "35.123")
	approve("1")
	approve("3")
	b := board()
	require(b, "30.001", "一队", "二队")
	forbid(b, v, "成员2", "35.123")
	if strings.Count(b, "<td>1</td>") != 2 {
		t.Fatal("not tied")
	}
	manage := func(id, action string, status int) {
		t.Helper()
		run(1, "/tracks/1/score", url.Values{"submission": {id}, "decision": {action}}, status)
	}
	require(run(1, "/tracks/1/score", nil, 200), "自制驱动", "停车", "35.001")
	manage("2", "publish", 400)
	manage("1", "unpublish", 400)
	forbid(board(), v)
	f.Set("public_videos", "on")
	run(1, "/races/1/edit", f, 303)
	require(board(), v)
	f.Del("public_videos")
	run(1, "/races/1/edit", f, 303)
	forbid(board(), v)
	f.Set("public_videos", "on")
	run(1, "/races/1/edit", f, 303)
	require(board(), v)
	manage("1", "void", 303)
	require(board(), "35.123")
	forbid(board(), v)
	manage("2", "void", 303)
	forbid(board(), "一队")
	require(board(), "二队", "30.001")
	manage("2", "restore", 303)
	require(board(), "一队", "35.123")
	manage("1", "restore", 303)
	require(board(), v)
	forbid(board(), "35.123")
	run(1, "/tracks/1/score", url.Values{"team": {"1"}, "score": {"1"}}, 400)
	post(4, 2, 1, url.Values{"raw_seconds": {"29.999"}})
	require(board(), v)
	forbid(board(), "29.999")
	approve("4")
	require(board(), "29.999")
	forbid(board(), v, "/videos/")
	require(run(2, "/tracks/1/submit", nil, 200), "当前成绩", "35.123", "35.001", "自制驱动")
	// The latest tied result owns both the video and its consent, in either direction.
	latest := post(5, 2, 1, url.Values{"raw_seconds": {"34.999"}, "own_driver": {"on"}, "consent": {"on"}})
	forbid(board(), latest)
	approve("5")
	require(board(), "29.999", latest)
	post(6, 2, 1, url.Values{"raw_seconds": {"29.999"}})
	require(board(), latest)
	approve("6")
	forbid(board(), "/videos/")
	manage("6", "void", 303)
	require(board(), latest)
	manage("6", "restore", 303)
	forbid(board(), "/videos/")
	manage("6", "delete", 303)
	require(board(), latest)
	manage("5", "delete", 303)
	forbid(board(), "/videos/")
	run(1, "/tracks/2/score", url.Values{"submission": {"4"}, "decision": {"delete"}}, 404)
	require(board(), "29.999")
	manage("4", "delete", 303)
	require(board(), v)
	forbid(board(), "29.999", "35.123")
	require(run(2, "/tracks/1/submit", nil, 200), "已提交 2 / 10 次", "当前成绩", "35.001")
	manage("1", "delete", 303)
	require(board(), "一队", "35.123")
	manage("2", "delete", 303)
	forbid(board(), "一队")
	require(board(), "二队", "30.001")
}
