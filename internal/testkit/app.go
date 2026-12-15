package testkit

import (
	"context"
	"crypto/rand"
	"fmt"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"smartcar/internal/schema"
	"smartcar/internal/web"
)

func New(t *testing.T) *web.App {
	t.Helper()
	a := Empty(t)
	if err := schema.Apply(t.Context(), a.DB, web.Defaults()); err != nil {
		t.Fatal(err)
	}
	return a
}

// Empty creates an isolated, unversioned schema for migration tests.
func Empty(t *testing.T) *web.App {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set TEST_DATABASE_URL to run PostgreSQL integration tests")
	}
	ctx := context.Background()
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 12)
	rand.Read(b)
	namespace := fmt.Sprintf("sc_test_%x", b)
	cfg.ConnConfig.RuntimeParams["search_path"] = namespace
	cfg.MaxConns = 10
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(ctx, "CREATE SCHEMA "+namespace); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		defer db.Close()
		if _, err := db.Exec(ctx, "DROP SCHEMA "+namespace+" CASCADE"); err != nil {
			t.Error(err)
		}
	})
	a := &web.App{DB: db, Secret: make([]byte, 32), Origin: "http://localhost"}
	rand.Read(a.Secret)
	return a
}
