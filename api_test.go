package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"smartcar/internal/testkit"
	"smartcar/internal/web"
)

func getJSONAs(t *testing.T, h http.Handler, id int, path string, want int) string {
	t.Helper()
	req := httptest.NewRequest("GET", path, nil)
	req.RemoteAddr = fmt.Sprintf("[2001:db8::%x]:1234", id)
	browserChecked(req)
	req.Header.Set("Accept", "application/json")
	if id != 0 {
		req.AddCookie(&http.Cookie{Name: web.SessionCookie, Value: fmt.Sprint("race-test-session-id-", id)})
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != want {
		t.Fatalf("%s expected %d got %d: %s", path, want, rec.Code, rec.Body.String())
	}
	if want == 200 && !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("%s content type %q", path, rec.Header().Get("Content-Type"))
	}
	return rec.Body.String()
}

// The JSON twins must expose exactly what the rendered pages expose.
func TestRaceAPI(t *testing.T) {
	a := testkit.New(t)
	seedUsers(t, a, 3)
	h := routes(a)
	if _, err := a.DB.Exec(t.Context(), `INSERT INTO races(title,details,reg_start,reg_end,minimum,maximum,fields,board,self_submit,submit_start,submit_end)
 VALUES ('信达杯','比赛地点：信息学院创新中心。',now()-interval '1 day',now()+interval '2 days',1,3,'{}',true,true,now()-interval '1 hour',now()+interval '2 days');
 INSERT INTO race_tracks(race_id,name,unit,ascending) VALUES (1,'电磁组','秒',true);
 INSERT INTO race_teams(track_id,name,score) VALUES (1,'追风队',5.12);
 INSERT INTO race_members(track_id,team_id,user_id,position,answers) SELECT 1,1,id,id,'{}' FROM users WHERE id<=2`); err != nil {
		t.Fatal(err)
	}

	body := getJSONAs(t, h, 0, "/api/races", 200)
	var page struct {
		Me   *web.Me `json:"me"`
		Data struct {
			Races []struct {
				Title  string `json:"title"`
				Status string `json:"status"`
				Open   bool   `json:"open"`
				Tracks []struct {
					Name string `json:"name"`
				} `json:"tracks"`
			} `json:"races"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(body), &page); err != nil {
		t.Fatal(err, body)
	}
	if page.Me != nil {
		t.Fatal("guest must not receive a session summary")
	}
	if len(page.Data.Races) != 1 || page.Data.Races[0].Title != "信达杯" || !page.Data.Races[0].Open || page.Data.Races[0].Status != "报名中" || len(page.Data.Races[0].Tracks) != 1 {
		t.Fatalf("unexpected races payload %s", body)
	}
	for _, secret := range []string{"025-a", "100001", "@test.local", "成员1"} {
		if strings.Contains(body, secret) {
			t.Fatalf("races payload leaked %q: %s", secret, body)
		}
	}

	// The board twin keeps the HTML permission rules and the same ranking.
	getJSONAs(t, h, 0, "/api/tracks/1/board", 303)
	board := getJSONAs(t, h, 1, "/api/tracks/1/board", 200)
	var snap struct {
		Data struct {
			Version int64 `json:"version"`
			Rows    []struct {
				Rank  int    `json:"rank"`
				Team  string `json:"team"`
				Score string `json:"score"`
			} `json:"rows"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(board), &snap); err != nil {
		t.Fatal(err, board)
	}
	if len(snap.Data.Rows) != 1 || snap.Data.Rows[0].Team != "追风队" || snap.Data.Rows[0].Score != "5.12" || snap.Data.Rows[0].Rank != 1 {
		t.Fatalf("unexpected board payload %s", board)
	}
	for _, secret := range []string{"025-a", "100001", "@test.local", "自动化"} {
		if strings.Contains(board, secret) {
			t.Fatalf("board payload leaked %q: %s", secret, board)
		}
	}

	// A disabled leaderboard stays a 404 for JSON clients too.
	if _, err := a.DB.Exec(t.Context(), "UPDATE races SET board=false"); err != nil {
		t.Fatal(err)
	}
	getJSONAs(t, h, 1, "/api/tracks/1/board", 404)
}
