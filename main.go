package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/jackc/pgx/v5/pgxpool"

	"smartcar/internal/accounts"
	"smartcar/internal/admin"
	"smartcar/internal/forum"
	"smartcar/internal/race"
	"smartcar/internal/schema"
	"smartcar/internal/video"
	"smartcar/internal/web"
)

var version = "dev"

func routes(a *web.App) http.Handler {
	return a.Handler(accounts.Register, forum.Register, race.Register, admin.Register, video.Register)
}

func main() {
	if len(os.Args) == 2 && os.Args[1] == "version" {
		fmt.Println(version)
		return
	}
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
	a := &web.App{DB: db, Version: version}
	if len(os.Args) > 1 && os.Args[1] == "admin" {
		if err = schema.Apply(ctx, db, web.Defaults()); err != nil {
			log.Fatal(err)
		}
		output, err := adminCommand(ctx, a, os.Args[1:])
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(output)
		return
	}
	a.Secret, err = hex.DecodeString(os.Getenv("APP_SECRET"))
	if err != nil || len(a.Secret) != 32 {
		log.Fatal("请使用 smartcar keygen 生成 APP_SECRET")
	}
	a.Origin = strings.TrimSuffix(os.Getenv("ORIGIN"), "/")
	u, err := url.Parse(a.Origin)
	if err != nil || u.Host == "" || u.Path != "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || !(u.Scheme == "https" || u.Scheme == "http" && (u.Hostname() == "localhost" || net.ParseIP(u.Hostname()).IsLoopback())) {
		log.Fatal("ORIGIN 应为 https://域名 或本地开发地址")
	}
	a.Secure = u.Scheme == "https"
	addr := os.Getenv("LISTEN")
	if addr == "" {
		addr = "127.0.0.1:8090"
	}
	host, _, err := net.SplitHostPort(addr)
	if err != nil || !net.ParseIP(host).IsLoopback() {
		log.Fatal("LISTEN 请使用回环地址")
	}

	if err := configureFeatures(a); err != nil {
		log.Fatal(err)
	}
	handler := routes(a)
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "prepare-xinda":
			if len(os.Args) != 2 {
				log.Fatal("用法 smartcar prepare-xinda")
			}
			if err = schema.Apply(ctx, db, web.Defaults()); err == nil {
				var id int64
				id, err = race.PrepareXinda(ctx, db)
				if err == nil {
					fmt.Printf("信达杯场次 /races/%d/edit\n", id)
				}
			}
		case "check":
			err = schema.Check(ctx, db, web.Defaults())
		case "probe", "live":
			err = probe(addr, os.Args[1] == "probe")
		default:
			err = errors.New("用法 smartcar [version|prepare-xinda|check|probe|live|admin|keygen]")
		}
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(version, "OK")
		return
	}
	if err = schema.Apply(ctx, db, web.Defaults()); err != nil {
		log.Fatal(err)
	}
	srv := &http.Server{
		Addr: addr, Handler: handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      40 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16384,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}
	go accounts.New(a).MailWorker(ctx)
	var workers sync.WaitGroup
	workers.Go(func() { video.Cleanup(ctx, a) })
	workers.Go(func() { video.CleanRemote(ctx, a) })
	done := make(chan struct{})
	go func() {
		<-ctx.Done()
		c, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		srv.Shutdown(c)
		close(done)
	}()
	log.Printf("%s %s [%s]", web.SiteName+" "+version, a.Origin, addr)
	if err = srv.ListenAndServe(); err != http.ErrServerClosed {
		log.Fatal(err)
	}
	<-done
	workers.Wait()
}

func probe(addr string, ready bool) error {
	path := "/healthz"
	if ready {
		path = "/readyz"
	}
	client := http.Client{Timeout: 2 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Get("http://" + addr + path)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 204 || ready && resp.Header.Get("X-Smartcar-Version") != version {
		return errors.New("服务尚未就绪或版本不一致")
	}
	return nil
}
