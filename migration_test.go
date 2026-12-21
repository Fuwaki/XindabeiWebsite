package main

import (
	"os"
	"smartcar/internal/schema"
	"smartcar/internal/testkit"
	"smartcar/internal/web"
	"testing"
)

func TestMigrationFromLegacy(t *testing.T) {
	a := testkit.Empty(t)
	ctx := t.Context()
	// The unversioned release predates the migration ledger and video tables.
	for _, name := range []string{"0001_core", "0002_auth", "0003_forum", "0004_race"} {
		sql, err := os.ReadFile("internal/schema/migrations/" + name + ".sql")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := a.DB.Exec(ctx, string(sql)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := a.DB.Exec(ctx, `INSERT INTO users(id,name,qq,nickname,email,grade,student_id,class,phone,password_hash)
 VALUES(2,'成员二','100002','旧作者','2@test.local','25','20250002','自动化一班','13800000000','-');
 INSERT INTO permission_defaults(permission,allowed) VALUES('tech.post',false);
 INSERT INTO forum_posts(board,author_id,title,body) VALUES('tech',2,'保留','旧数据')`); err != nil {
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
 (SELECT count(*) FROM smartcar_migrations)>=8 AND NOT has_permission(2,'tech.post')`).Scan(&ok); err != nil || !ok {
		t.Fatal("legacy data not preserved", err)
	}
	if _, err := a.DB.Exec(ctx, "UPDATE smartcar_migrations SET checksum='altered' WHERE version=1"); err != nil {
		t.Fatal(err)
	}
	if err := schema.Apply(ctx, a.DB, web.Defaults()); err == nil {
		t.Fatal("changed history accepted")
	}
}
