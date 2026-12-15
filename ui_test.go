package main

import (
	"net/http/httptest"
	"os"
	"os/exec"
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
	srv := httptest.NewUnstartedServer(routes(a))
	a.Origin = "http://" + srv.Listener.Addr().String()
	srv.Start()
	defer srv.Close()
	cmd := exec.Command("node", "testdata/forms.cjs", srv.URL)
	cmd.Stdin = strings.NewReader(strings.Fields(info)[3])
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("browser: %v %s", err, out)
	}
}
