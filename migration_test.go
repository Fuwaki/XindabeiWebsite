package main

import (
	"smartcar/internal/schema"
	"smartcar/internal/testkit"
	"smartcar/internal/web"
	"testing"
)

func TestMigrationFromLegacy(t *testing.T) {
	a := testkit.New(t)
	ctx := t.Context()
	seedUsers(t, a, 2)
	if _, err := a.DB.Exec(ctx, `UPDATE permission_defaults SET allowed=false WHERE permission='tech.post';
 INSERT INTO forum_posts(board,author_id,title,body) VALUES('tech',2,'保留','旧数据');
 DROP TABLE smartcar_migrations`); err != nil {
		t.Fatal(err)
	}
	if err := schema.Check(ctx, a.DB, web.Defaults()); err != nil {
		t.Fatal(err)
	}
	var ok bool
	if err := a.DB.QueryRow(ctx, "SELECT to_regclass('smartcar_migrations') IS NULL").Scan(&ok); err != nil || !ok {
		t.Fatal("check committed a migration", err)
	}
	for range 2 {
		if err := schema.Apply(ctx, a.DB, web.Defaults()); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.DB.QueryRow(ctx, `SELECT (SELECT count(*) FROM forum_posts WHERE title='保留')=1 AND
 (SELECT count(*) FROM smartcar_migrations)>=4 AND NOT has_permission(2,'tech.post')`).Scan(&ok); err != nil || !ok {
		t.Fatal("legacy data not preserved", err)
	}
	if _, err := a.DB.Exec(ctx, "UPDATE smartcar_migrations SET checksum='altered' WHERE version=1"); err != nil {
		t.Fatal(err)
	}
	if err := schema.Apply(ctx, a.DB, web.Defaults()); err == nil {
		t.Fatal("changed history accepted")
	}
}
