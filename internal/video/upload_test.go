package video

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"smartcar/internal/testkit"
	"smartcar/internal/web"
)

func TestUploadEnvelope(t *testing.T) {
	valid := []byte("\x00\x00\x00\x10ftypisom\x00\x00\x00\x00")
	if !containerHeader(valid) || containerHeader([]byte("demo")) || containerHeader(valid[:15]) || containerHeader([]byte("\x00\x00\x00\x10ftypheic\x00\x00\x00\x00")) {
		t.Fatal("invalid first-block detection")
	}
}

func TestVideoLifecycle(t *testing.T) {
	a := testkit.New(t)
	a.VideoDir = t.TempDir()
	ctx := context.Background()
	run := func(sql string, args ...any) {
		t.Helper()
		if _, err := a.DB.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	run(`INSERT INTO users (name,qq,email,grade,student_id,class,phone,password_hash)
 VALUES('名','12345','name@example.org','25','12345','1班','13800000000','test');
 INSERT INTO races(title,details,reg_start,reg_end,minimum,maximum,fields,board,self_submit,submit_start,submit_end,submit_limit)
 VALUES('测试','',now()-interval '1 day',now()+interval '1 day',1,3,'{}',true,true,now()-interval '1 hour',now()+interval '1 hour',2);
 INSERT INTO race_tracks(race_id,name,unit,ascending) VALUES(1,'主赛道','秒',true);
 INSERT INTO race_teams(track_id,name) VALUES(1,'一队');
 INSERT INTO race_members(track_id,team_id,user_id,position,answers) VALUES(1,1,1,1,'{}')`)
	mux := http.NewServeMux()
	s := service{App: a, slots: make(chan struct{}, 1), ready: func() bool { return true }}
	mux.HandleFunc("POST /videos/{team}/begin", s.write)
	mux.HandleFunc("POST /videos/{team}/chunk", s.write)
	mux.HandleFunc("GET /videos/{id}/status", s.status)
	mux.HandleFunc("GET /videos/{id}", s.play)
	member := &web.User{ID: 1, Grants: map[string]bool{"race.submit": true}}
	spectator := &web.User{ID: 2, Grants: map[string]bool{"race.submit": true, "race.board": true}}
	request := func(u *web.User, r *http.Request, status int) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, web.WithUser(r, a, u))
		if status != w.Code {
			t.Fatalf("%s got %d want %d: %s", r.URL, w.Code, status, w.Body.String())
		}
		return w
	}
	raw := make([]byte, chunkSize+32)
	copy(raw, []byte("\x00\x00\x00\x10ftypisom\x00\x00\x00\x00"))
	begin := func(u *web.User, status int) upload {
		t.Helper()
		form := url.Values{"size": {strconv.Itoa(len(raw))}, "fingerprint": {strings.Repeat("a", 64)}}
		r := httptest.NewRequest("POST", "/videos/1/begin", strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := request(u, r, status)
		var v upload
		if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	chunk := func(u *web.User, id string, start int, b []byte, status int) {
		t.Helper()
		r := httptest.NewRequest("POST", "/videos/1/chunk", bytes.NewReader(b))
		r.Header.Set("Content-Type", "application/octet-stream")
		r.Header.Set("Upload-ID", id)
		r.Header.Set("Upload-Offset", strconv.Itoa(start))
		request(u, r, status)
	}
	play := func(u *web.User, id string, status int) {
		t.Helper()
		r := httptest.NewRequest("GET", "/videos/"+id, nil)
		r.Header.Set("Range", "bytes=1-3")
		w := request(u, r, status)
		if status == 206 && (w.Body.String() != "bcd" || w.Header().Get("Content-Range") != "bytes 1-3/6") {
			t.Fatal("partial playback")
		}
	}
	begin(nil, 403)
	begin(spectator, 403)
	for _, tc := range []struct{ size, status int }{{50 << 20, 200}, {50<<20 + 1, 400}} {
		form := url.Values{"size": {strconv.Itoa(tc.size)}, "fingerprint": {strings.Repeat("b", 64)}}
		r := httptest.NewRequest("POST", "/videos/1/begin", strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := request(member, r, tc.status)
		if tc.status == 400 && !strings.Contains(w.Body.String(), "50 MiB") {
			t.Fatal(w.Body.String())
		}
	}
	a.VideoQuotaMiB = 1
	begin(member, 507)
	a.VideoQuotaMiB = 10240
	v := begin(member, 200)
	run("UPDATE race_videos SET total=$1 WHERE id=$2", 50<<20+1, v.ID)
	chunk(member, v.ID, 0, raw[:chunkSize], 400)
	run("UPDATE race_videos SET total=$1 WHERE id=$2", len(raw), v.ID)
	chunk(member, v.ID, 0, make([]byte, chunkSize), 400)
	chunk(spectator, v.ID, 0, raw[:chunkSize], 403)
	chunk(member, v.ID, 0, raw[:chunkSize], 200)
	v2 := begin(member, 200)
	if v2.ID != v.ID || v2.Received != chunkSize {
		t.Fatal("resume position", v2)
	}
	chunk(member, v.ID, 0, raw[:chunkSize], 409)
	run("UPDATE races SET self_submit=false")
	chunk(member, v.ID, chunkSize, raw[chunkSize:], 403)
	run("UPDATE races SET self_submit=true")
	chunk(member, v.ID, chunkSize, raw[chunkSize:], 200)
	play(member, v.ID, 404)
	processed, err := processNext(ctx, a, func(ctx context.Context, a *web.App, src, dst string) error {
		b, err := os.ReadFile(src)
		if err != nil || !bytes.Equal(raw, b) {
			t.Fatal("source differs", err)
		}
		return os.WriteFile(dst, []byte("abcdef"), 0600)
	})
	if !processed || err != nil {
		t.Fatal("worker", err)
	}
	request(spectator, httptest.NewRequest("GET", "/videos/"+v.ID+"/status", nil), 404)
	if !begin(member, 200).Complete {
		t.Fatal("expected completed draft")
	}
	play(member, v.ID, 206)
	play(spectator, v.ID, 404)
	reviewer := &web.User{ID: 3, Grants: map[string]bool{"race.review": true}}
	play(reviewer, v.ID, 404)
	run("INSERT INTO race_submissions(team_id,video_id,score,user_id) VALUES (1,$1,1.2,1)", v.ID)
	play(reviewer, v.ID, 404)
	run(`INSERT INTO users(id,name,qq,grade,student_id,class,phone,password_hash) VALUES(3,'裁判','23456','25','23456','1班','13800000001','test');
 INSERT INTO race_review_tracks(user_id,track_id,assigned) VALUES(3,1,true)`)
	play(reviewer, v.ID, 206)
	run(`INSERT INTO race_teams(track_id,name) VALUES(1,'另一队');
 INSERT INTO race_members(track_id,team_id,user_id,position,answers) VALUES(1,2,3,1,'{}')`)
	play(reviewer, v.ID, 404)
	run("DELETE FROM race_teams WHERE id=2")
	play(spectator, v.ID, 404)
	run("UPDATE race_submissions SET review_status='approved',valid=true")
	play(reviewer, v.ID, 404)
	run("UPDATE race_teams SET current_submission=1")
	run("UPDATE races SET public_videos=true")
	play(spectator, v.ID, 404)
	run("UPDATE race_submissions SET consent=true")
	play(spectator, v.ID, 206)
	play(nil, v.ID, 404)
	play(&web.User{ID: 3}, v.ID, 404)
	run("UPDATE races SET public_videos=false")
	play(spectator, v.ID, 404)
	play(member, v.ID, 206)
	run("UPDATE races SET public_videos=true, xinda=true")
	play(spectator, v.ID, 206)
	run("UPDATE race_submissions SET consent=false")
	play(spectator, v.ID, 404)
	run("UPDATE race_submissions SET consent=true")
	play(spectator, v.ID, 206)
	run("UPDATE races SET board=false")
	play(spectator, v.ID, 404)
	run("UPDATE races SET board=true")
	run("UPDATE race_submissions SET valid=false")
	play(spectator, v.ID, 404)
	run("UPDATE races SET submit_limit=1")
	begin(member, 403)
	run("UPDATE races SET submit_limit=2")
	draft := begin(member, 200)
	if draft.ID == v.ID {
		t.Fatal("cannot replace a submitted video")
	}
	chunk(member, draft.ID, 0, raw[:chunkSize], 200)
	run("UPDATE race_videos SET updated_at=now()-interval '25 hours'")
	if err = prune(ctx, a); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(a.VideoDir, draft.ID+".raw")); !os.IsNotExist(err) {
		t.Fatal("abandoned upload not cleaned")
	}
	play(member, v.ID, 206)
}
