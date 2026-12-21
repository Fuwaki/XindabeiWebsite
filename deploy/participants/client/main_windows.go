// Smartcar participant entry. It has no remote shell or configurable targets.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/crypto/ssh"
)

const (
	server   = "192.0.2.10:22"
	serverPK = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIII4540FMeaAjVNhHEBflEFfW46sXum+jiWJEDsEGFCd"
	local    = "127.0.0.1:8090"
	origin   = "http://" + local
	version  = "1.2.0"
)

var (
	denied   = errors.New("该电脑尚未获准访问，或授权已撤销。请联系比赛负责人确认。")
	wrongKey = errors.New("服务器身份不匹配，已停止连接。请联系比赛负责人。")
	lost     = errors.New("连接已断开，请检查网络或联系负责人确认授权。")
	notReady = errors.New("竞赛网站未就绪或版本不匹配，请稍后重试。")
)

func sshConfig(i identity) (*ssh.ClientConfig, error) {
	host, _, _, _, err := ssh.ParseAuthorizedKey([]byte(serverPK))
	if err != nil {
		return nil, wrongKey
	}
	verify := ssh.FixedHostKey(host)
	return &ssh.ClientConfig{
		User: "scg" + i.id, Auth: []ssh.AuthMethod{ssh.PublicKeys(i.signer)},
		HostKeyAlgorithms: []string{ssh.KeyAlgoED25519},
		HostKeyCallback: func(name string, remote net.Addr, key ssh.PublicKey) error {
			if verify(name, remote, key) != nil {
				return wrongKey
			}
			return nil
		},
	}, nil
}

func connect(ctx context.Context, i identity) (*ssh.Client, error) {
	cfg, err := sshConfig(i)
	if err != nil {
		return nil, err
	}
	d := net.Dialer{Timeout: 10 * time.Second, KeepAlive: 25 * time.Second}
	conn, err := d.DialContext(ctx, "tcp4", server)
	if err != nil {
		return nil, errors.New("无法连接竞赛服务器，请检查网络后重试。")
	}
	conn.SetDeadline(time.Now().Add(15 * time.Second))
	c, channels, requests, err := ssh.NewClientConn(conn, server, cfg)
	if err != nil {
		conn.Close()
		switch {
		case errors.Is(err, wrongKey):
			return nil, wrongKey
		case strings.Contains(err.Error(), "unable to authenticate"):
			return nil, denied
		default:
			return nil, errors.New("连接验证未完成，请检查网络或联系比赛负责人。")
		}
	}
	conn.SetDeadline(time.Time{})
	return ssh.NewClient(c, channels, requests), nil
}

// Reserve the port before authentication. Never navigate to an existing local
// process, even if it happens to serve a page with the correct version.
func listen(ctx context.Context, addr string) (net.Listener, error) {
	conf := net.ListenConfig{Control: func(_, _ string, c syscall.RawConn) error {
		var setErr error
		if err := c.Control(func(fd uintptr) {
			const exclusiveAddrUse = ^syscall.SO_REUSEADDR
			setErr = syscall.SetsockoptInt(syscall.Handle(fd), syscall.SOL_SOCKET, exclusiveAddrUse, 1)
		}); err != nil {
			return err
		}
		return setErr
	}}
	return conf.Listen(ctx, "tcp4", addr)
}

func handler(upstream http.RoundTripper) http.Handler {
	proxy := &httputil.ReverseProxy{
		Transport: upstream,
		ErrorLog:  log.New(io.Discard, "", 0),
		Rewrite: func(r *httputil.ProxyRequest) {
			// Rewrite mode strips client-supplied forwarding headers.
			r.Out.URL.Scheme, r.Out.URL.Host, r.Out.Host = "http", local, local
			r.Out.Header.Del("X-Real-IP")
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, err error) {
			var e *ssh.OpenChannelError
			if errors.As(err, &e) && e.Reason == ssh.Prohibited {
				http.Error(w, "访问未获授权", http.StatusForbidden)
				return
			}
			http.Error(w, "网站连接中断，请检查参赛入口窗口。", http.StatusBadGateway)
		},
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != local || r.URL.IsAbs() || r.URL.Host != "" || r.Header.Get("Upgrade") != "" ||
			(r.Method != "GET" && r.Method != "HEAD" && r.Method != "POST") {
			http.Error(w, "只允许本机竞赛网站请求", http.StatusBadRequest)
			return
		}
		if from := r.Header.Get("Origin"); (from != "" && from != origin) || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			http.Error(w, "请求来源不符", http.StatusForbidden)
			return
		}
		proxy.ServeHTTP(w, r)
	})
}

func checkSite(ctx context.Context, endpoint string) error {
	client := &http.Client{
		Timeout:       12 * time.Second,
		Transport:     &http.Transport{DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	req, err := http.NewRequestWithContext(ctx, "GET", endpoint+"/readyz", nil)
	if err != nil {
		return notReady
	}
	res, err := client.Do(req)
	if err != nil {
		return notReady
	}
	defer res.Body.Close()
	if res.StatusCode == 401 || res.StatusCode == 403 {
		return denied
	}
	if res.StatusCode != 204 || res.Header.Get("X-Smartcar-Version") != version {
		return notReady
	}
	return nil
}

func openBrowser() bool {
	action, _ := syscall.UTF16PtrFromString("open")
	url, _ := syscall.UTF16PtrFromString(origin + "/")
	code, _, _ := systemDLL("shell32.dll").NewProc("ShellExecuteW").Call(
		0, uintptr(unsafe.Pointer(action)), uintptr(unsafe.Pointer(url)), 0, 0, 1)
	return code > 32
}

func serve(ctx context.Context, i identity, check, hold bool) (bool, error) {
	ln, err := listen(ctx, local)
	if err != nil {
		return false, errors.New("本机 8090 端口不可用。请先关闭旧入口或占用该端口的程序。")
	}
	defer ln.Close()
	client, err := connect(ctx, i)
	if err != nil {
		return false, err
	}
	defer client.Close()
	upstream := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
			defer cancel()
			return client.DialContext(ctx, "tcp", i.target)
		},
		DisableCompression: true, IdleConnTimeout: 60 * time.Second, ResponseHeaderTimeout: 45 * time.Second,
	}
	defer upstream.CloseIdleConnections()
	srv := &http.Server{Handler: handler(upstream), ReadHeaderTimeout: 8 * time.Second,
		ReadTimeout: 45 * time.Second, IdleTimeout: 75 * time.Second, MaxHeaderBytes: 32768,
		ErrorLog: log.New(io.Discard, "", 0)}
	defer srv.Close()
	done := make(chan struct{}, 2)
	go func() { srv.Serve(ln); done <- struct{}{} }()
	go func() { client.Wait(); done <- struct{}{} }()
	if err := checkSite(ctx, origin); err != nil {
		return false, err
	}
	fmt.Println("READY", origin+"/", version)
	if check && !hold {
		return true, nil
	}
	if !check && !openBrowser() {
		fmt.Println("请在浏览器中打开", origin+"/")
	}
	fmt.Println("已连接。请保留本窗口，结束时先退出网站账号，再关闭窗口断开连接。")
	tick := time.NewTicker(20 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return true, nil
		case <-done:
			return true, lost
		case <-tick.C:
			if err := checkSite(ctx, origin); err != nil {
				return true, err
			}
		}
	}
}

func showRequest(i identity) error {
	exe, _ := os.Executable()
	home, _ := os.UserHomeDir()
	path, err := i.request(filepath.Dir(exe), home)
	if err != nil {
		return err
	}
	fmt.Println("参赛申请文件已保存到")
	fmt.Println(path)
	fmt.Println("只将这个 .txt 文件发给比赛负责人。获准后，在本台电脑的同一 Windows 账户下再次双击程序。")
	return nil
}

func run(ctx context.Context, request, check, hold bool) (bool, error) {
	i, fresh, err := loadIdentity()
	if err != nil {
		return false, errors.New("无法读取或保存本机专用密钥。请使用原 Windows 账户，勿删除密钥或转发账户文件。")
	}
	fmt.Println("id=" + i.id)
	if request || fresh {
		err := showRequest(i)
		if err == nil && check {
			err = denied
		}
		return false, err
	}
	fmt.Println("正在连接竞赛网站…")
	opened, err := serve(ctx, i, check, hold)
	if !opened && errors.Is(err, denied) {
		if e := showRequest(i); e != nil {
			fmt.Println(e)
		}
	}
	return opened, err
}

func main() {
	request := flag.Bool("request", false, "仅导出参赛申请，不连接网络")
	check := flag.Bool("check", false, "检查授权和网站版本，不启动浏览器、不等待按键")
	hold := flag.Bool("hold", false, "与 -check 一起使用，检查通过后保持连接")
	flag.Parse()
	if flag.NArg() != 0 || (*hold && !*check) || (*check && *request) {
		flag.Usage()
		os.Exit(2)
	}
	fmt.Println("智能车竞赛 · 参赛入口")
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	opened, err := run(ctx, *request, *check, *hold)
	interrupted := ctx.Err() != nil
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
	if !*check && !*request && !interrupted {
		if opened {
			time.Sleep(3 * time.Second)
		} else {
			fmt.Println("按回车键关闭窗口。")
			bufio.NewReader(os.Stdin).ReadString('\n')
		}
	}
	if err != nil {
		if errors.Is(err, denied) {
			os.Exit(3)
		}
		os.Exit(1)
	}
}
