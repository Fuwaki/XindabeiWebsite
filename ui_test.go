package main

import (
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"smartcar/internal/video"
	"strings"
	"testing"

	"smartcar/internal/testkit"
)

// Optional UI regression against an isolated PostgreSQL schema.
func TestBrowserForms(t *testing.T) {
	if os.Getenv("TEST_BROWSER") == "" {
		t.Skip("set TEST_BROWSER to a Playwright Chromium channel")
	}
	a := testkit.New(t)
	info, err := adminCommand(t.Context(), a, []string{"admin", "init"})
	if err != nil {
		t.Fatal(err)
	}
	args := []string{"testdata/forms.cjs"}
	if _, err := exec.LookPath("ffmpeg"); err == nil {
		a.VideoDir = t.TempDir()
		src := filepath.Join(a.VideoDir, "sample.mp4")
		if data, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=size=1920x1080:rate=30:duration=4",
			"-f", "lavfi", "-i", "sine=duration=4", "-threads", "1", "-c:v", "libx264", "-preset", "ultrafast", "-c:a", "aac", src).CombinedOutput(); err != nil {
			t.Fatal(err, string(data))
		}
		args = append(args, src)
		if _, err := a.DB.Exec(t.Context(), "INSERT INTO races(title,details,reg_start,reg_end,minimum,maximum,fields,board,self_submit,submit_start,submit_end) "+
			"VALUES('信达杯校内智能车竞赛','比赛地点：信息学院创新中心。请各队提前到场检录。',now()-interval '1 day',now()+interval '2 days',1,3,'{}',true,true,now()-interval '1 hour',now()+interval '2 days'); "+
			"INSERT INTO users(name,qq,grade,student_id,class,phone,password_hash) SELECT '队员'||i,'12000'||i,'25','025-b'||i,'自动化一班','1380000000'||i,password_hash FROM users CROSS JOIN generate_series(1,3) i WHERE role='root'; "+
			"INSERT INTO race_tracks(race_id,name,unit,ascending) VALUES(1,'电磁组','秒',true),(1,'摄像头组','秒',true); "+
			"INSERT INTO race_teams(track_id,name) VALUES(1,'追风队'); "+
			"INSERT INTO race_members(track_id,team_id,user_id,position,answers) SELECT 1,1,id,1,'{}' FROM users WHERE role='root'"); err != nil {
			t.Fatal(err)
		}
		// An independent points board and cup exercise ties, opposite score
		// directions, and membership in just one of the cup's groups.
		if _, err := a.DB.Exec(t.Context(), `INSERT INTO races(title,details,reg_start,reg_end,minimum,maximum,fields,board,self_submit,submit_start,submit_end,xinda)
 VALUES ('开放挑战赛','',now()-interval '1 day',now()+interval '1 day',1,2,'{}',true,false,now(),now()+interval '1 day',false),
 ('第十二届信达杯智能车竞赛','',now()-interval '1 day',now()+interval '1 day',1,2,'{}',true,true,now(),now()+interval '1 day',true);
 INSERT INTO race_tracks(race_id,name,unit,ascending) VALUES (2,'越野障碍挑战组','分',false),(3,'光电组','秒',true),(3,'电磁组','秒',true);
 INSERT INTO race_teams(track_id,name,score) VALUES(3,'远航',90.5),(3,'星火',90.5),(3,'追风',87.499),(4,'追风',32.3);
 INSERT INTO race_members(track_id,team_id,user_id,position,answers) VALUES(3,2,1,1,'{}'),(3,3,3,1,'{}'),(3,4,2,1,'{}'),(4,5,2,1,'{}')`); err != nil {
			t.Fatal(err)
		}
		done := make(chan struct{})
		go func() { defer close(done); video.Cleanup(t.Context(), a) }()
		t.Cleanup(func() { <-done })
	}
	srv := httptest.NewUnstartedServer(routes(a))
	a.Origin = "http://" + srv.Listener.Addr().String()
	srv.Start()
	defer srv.Close()
	cmd := exec.Command("node", append(args, srv.URL)...)
	cmd.Stdin = strings.NewReader(strings.Fields(info)[3])
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("browser: %v %s", err, out)
	} else if len(out) > 0 {
		t.Log(string(out))
	}
}
