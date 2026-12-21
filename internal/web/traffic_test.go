package web

import (
	"net/http/httptest"
	"testing"
)

func TestTrafficBudgets(t *testing.T) {
	a := new(App)
	r := httptest.NewRequest("POST", "/login", nil)
	r.RemoteAddr = "127.0.0.1:3498"
	r.Header.Set("X-Forwarded-For", "127.0.0.1, 10.100.0.4")
	for i := 0; i < 10; i++ {
		if !a.allowTraffic(r) {
			t.Fatal("normal login blocked")
		}
	}
	if a.allowTraffic(r) {
		t.Fatal("excessive login allowed")
	}
	r.URL.Path = "/videos/1/chunk"
	for i := 0; i < 350; i++ {
		if !a.allowTraffic(r) {
			t.Fatal("video blocked")
		}
	}
	r.URL.Path = "/login"
	r.Header.Set("X-Forwarded-For", "10.100.0.5")
	if !a.allowTraffic(r) {
		t.Fatal("second phone blocked")
	}
}
