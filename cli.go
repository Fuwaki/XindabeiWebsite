package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"

	"smartcar/internal/web"
)

// systemd supplies EnvironmentFile. Local admin commands read the same file
// directly, without evaluating its contents as shell input.
func readConfig(path string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	for i, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok || strings.ContainsAny(val, "\"'\\") || strings.TrimSpace(val) != val {
			return fmt.Errorf("配置文件第 %d 行应为 KEY=value，请将连接串特殊字符做 URL 编码", i+1)
		}
		switch key {
		case "DATABASE_URL", "ORIGIN", "APP_SECRET", "LISTEN", "FORUM_ENABLED", "VIDEO_DIR", "VIDEO_QUOTA_MIB", "S3_ENDPOINT", "S3_STYLE", "S3_REGION", "S3_BUCKET", "S3_ACCESS_KEY", "S3_SECRET_KEY":
			if _, exists := os.LookupEnv(key); !exists {
				if err := os.Setenv(key, val); err != nil {
					return err
				}
			}
		default:
			return fmt.Errorf("未知配置项 %s", key)
		}
	}
	return nil
}

func adminCommand(ctx context.Context, a *web.App, args []string) (string, error) {
	if len(args) < 2 || args[0] != "admin" || !(args[1] == "init" && len(args) == 2 || args[1] == "reset" && len(args) <= 3) {
		return "", errors.New("用法 smartcar admin init 或 smartcar admin reset [学号]")
	}
	login := "admin"
	if len(args) == 3 {
		login = strings.ToLower(strings.TrimSpace(args[2]))
	}
	password := rand.Text()
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	err = pgx.BeginFunc(ctx, a.DB, func(tx pgx.Tx) error {
		var id int64
		if args[1] == "init" {
			err := tx.QueryRow(ctx, `INSERT INTO users(name,qq,nickname,role,email,grade,student_id,class,phone,password_hash,temp_until)
 VALUES ('','','站务','root','','','admin','','',$1,now()+interval '24 hours')
 ON CONFLICT DO NOTHING RETURNING id`, string(hash)).Scan(&id)
			if err == pgx.ErrNoRows {
				return errors.New("最高管理员或 admin 账号已存在，不会覆盖原密码")
			}
			if err != nil {
				return err
			}
		} else {
			err := tx.QueryRow(ctx, `UPDATE users SET password_hash=$1,temp_until=now()+interval '24 hours'
 WHERE student_id=$2 AND NOT disabled RETURNING id`, string(hash), login).Scan(&id)
			if err == pgx.ErrNoRows {
				return errors.New("账号不存在或已停用")
			}
			if err != nil {
				return err
			}
			if _, err = tx.Exec(ctx, "DELETE FROM sessions WHERE user_id=$1", id); err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, "INSERT INTO audit_log(actor,action,detail) VALUES(0,$1,$2)", "本地命令 "+args[1], fmt.Sprintf("用户 #%d", id))
		return err
	})
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("登录账号 %s\n临时密码 %s\n请在 24 小时内登录并修改密码。", login, password), nil
}
