package web

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMeOfHidesPrivateFields(t *testing.T) {
	if MeOf(nil) != nil {
		t.Fatal("guest should stay nil")
	}
	me := MeOf(&User{
		ID: 7, Name: "张三", QQ: "12345678", Role: "user", Email: "a@b.local",
		Grade: "25级", StudentID: "025-x9", Class: "自动化一班", Phone: "13800000000",
		Grants: map[string]bool{"race.read": true},
	})
	raw, err := json.Marshal(me)
	if err != nil {
		t.Fatal(err)
	}
	body := string(raw)
	for _, secret := range []string{"12345678", "a@b.local", "25级", "025-x9", "自动化一班", "13800000000"} {
		if strings.Contains(body, secret) {
			t.Fatalf("private field leaked: %s in %s", secret, body)
		}
	}
	for _, want := range []string{`"id":7`, `"name":"张三"`, `"role":"user"`, `"race.read":true`} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %s in %s", want, body)
		}
	}
}

func TestAPIEnvelope(t *testing.T) {
	a := new(App)
	r := WithUser(httptest.NewRequest("GET", "/api/races", nil), a, &User{ID: 1, Name: "n", Role: "root", Phone: "13800000000"})
	rec := httptest.NewRecorder()
	a.API(rec, r, 200, map[string]string{"hello": "world"})
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatal(ct)
	}
	var out struct {
		Me   *Me              `json:"me"`
		Data map[string]string `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Me == nil || out.Me.ID != 1 || out.Me.Role != "root" || out.Data["hello"] != "world" {
		t.Fatalf("unexpected envelope %s", rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "13800000000") {
		t.Fatal("private field leaked")
	}
}
