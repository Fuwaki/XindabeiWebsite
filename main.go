package main

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed *.sql templates/*.html static/*
var files embed.FS

var china = time.FixedZone("CST", 8*3600)

func (a *App) initDB(ctx context.Context) error {
	tx, err := a.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(128517103)"); err != nil {
		return err
	}
	for _, name := range []string{"core.sql", "auth.sql", "forum.sql", "race.sql"} {
		sql, err := files.ReadFile(name)
		if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, string(sql)); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	for _, p := range permissions {
		if _, err = tx.Exec(ctx, "INSERT INTO permission_defaults VALUES ($1,$2) ON CONFLICT DO NOTHING", p.Key, p.Default); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func main() {
	if len(os.Args) == 2 && os.Args[1] == "keygen" {
		key := make([]byte, 32)
		rand.Read(key)
		fmt.Println(hex.EncodeToString(key))
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if path := os.Getenv("SMARTCAR_CONFIG"); path != "" {
		if err := readConfig(path); err != nil {
			log.Fatal(err)
		}
	} else if os.Getenv("DATABASE_URL") == "" {
		if err := readConfig("/etc/smartcar/config.env"); err != nil {
			log.Fatal(err)
		}
	}
	if os.Getenv("DATABASE_URL") == "" {
		log.Fatal("缺少 DATABASE_URL")
	}
	cfg, err := pgxpool.ParseConfig(os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal("DATABASE_URL 格式错误")
	}
	cfg.MaxConns = 10
	cfg.MinConns = 1
	cfg.ConnConfig.ConnectTimeout = 5 * time.Second
	cfg.ConnConfig.RuntimeParams["timezone"] = "Asia/Shanghai"
	cfg.ConnConfig.RuntimeParams["statement_timeout"] = "15000"
	cfg.ConnConfig.RuntimeParams["idle_in_transaction_session_timeout"] = "15000"
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	a := &App{db: db}
	if err = a.initDB(ctx); err != nil {
		log.Fatal(err)
	}
	if len(os.Args) > 1 {
		output, err := a.adminCommand(ctx, os.Args[1:])
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(output)
		return
	}
	a.secret, err = hex.DecodeString(os.Getenv("APP_SECRET"))
	if err != nil || len(a.secret) != 32 {
		log.Fatal("请使用 smartcar keygen 生成 APP_SECRET")
	}
	a.origin = strings.TrimSuffix(os.Getenv("ORIGIN"), "/")
	u, err := url.Parse(a.origin)
	if err != nil || u.Host == "" || u.Path != "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || !(u.Scheme == "https" || u.Scheme == "http" && (u.Hostname() == "localhost" || net.ParseIP(u.Hostname()).IsLoopback())) {
		log.Fatal("ORIGIN 应为 https://域名 或本地开发地址")
	}
	a.secure = u.Scheme == "https"
	addr := os.Getenv("LISTEN")
	if addr == "" {
		addr = "127.0.0.1:8090"
	}
	host, _, err := net.SplitHostPort(addr)
	if err != nil || !net.ParseIP(host).IsLoopback() {
		log.Fatal("LISTEN 请使用回环地址")
	}
	srv := &http.Server{Addr: addr, Handler: a.routes(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 40 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16384, BaseContext: func(net.Listener) context.Context { return ctx }}
	go a.mailWorker(ctx)
	done := make(chan struct{})
	go func() {
		<-ctx.Done()
		c, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		srv.Shutdown(c)
		close(done)
	}()
	log.Printf("%s %s [%s]", siteName, a.origin, addr)
	if err = srv.ListenAndServe(); err != http.ErrServerClosed {
		log.Fatal(err)
	}
	<-done
}
