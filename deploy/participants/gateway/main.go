// The SSH server restricts each participant key to one gateway listener.
// The administrator reaches the application directly on 127.0.0.1:8090.
package main

import (
	"context"
	"encoding/hex"
	"flag"
	"io"
	"log"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const (
	backend = "127.0.0.1:8090"
	port    = "18090"
)

var quiet = log.New(io.Discard, "", 0)

func deviceIP(id string) string {
	if len(id) != 12 || id != strings.ToLower(id) {
		return ""
	}
	d, err := hex.DecodeString(id)
	if err != nil {
		return ""
	}
	return netip.AddrFrom4([4]byte{127, 64 + d[2]%64, d[0], d[1]}).String()
}

// Only names of regular files grant access. Ignore symlinks and temporary
// files. An unreadable directory closes all listeners. Disable both sides
// of a collision, regardless of the order in which the files appear.
func activeDevices(dir string) map[string]string {
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	active := make(map[string]string)
	for _, entry := range entries {
		ip := deviceIP(entry.Name())
		if ip == "" {
			continue
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		if _, used := active[ip]; used {
			active[ip] = ""
		} else {
			active[ip] = entry.Name()
		}
	}
	return active
}

type device struct {
	id       string
	listener net.Listener
	server   *http.Server
	done     chan struct{}
}

func (d *device) stop() {
	// Close, not Shutdown: even an open event stream must end on revocation.
	d.server.Close()
	d.listener.Close() // Serve may not yet have registered the listener.
	<-d.done
}

type gateway struct {
	dir       string
	until     time.Time
	devices   map[string]*device
	transport *http.Transport
}

func (g *gateway) update(active map[string]string) {
	for ip, d := range g.devices {
		if d.id == active[ip] {
			select {
			case <-d.done: // a failed listener needs to be replaced
			default:
				continue
			}
		}
		d.stop()
		delete(g.devices, ip)
	}
	for ip, id := range active {
		if id == "" || g.devices[ip] != nil || !time.Now().Before(g.until) {
			continue
		}
		ln, err := net.Listen("tcp4", net.JoinHostPort(ip, port))
		if err != nil {
			continue // retry next second without logging device identifiers
		}
		server := &http.Server{
			Handler:           guestHandler(ip, filepath.Join(g.dir, id), g.until, g.transport),
			ErrorLog:          quiet,
			ReadHeaderTimeout: 5 * time.Second,
			ReadTimeout:       30 * time.Second,
			IdleTimeout:       time.Minute,
			MaxHeaderBytes:    16 << 10,
		}
		d := &device{id, ln, server, make(chan struct{})}
		g.devices[ip] = d
		go func() {
			defer close(d.done)
			server.Serve(ln)
		}()
	}
}

func (g *gateway) run(ctx context.Context) {
	g.devices = make(map[string]*device)
	tick := time.NewTicker(time.Second)
	end := time.NewTimer(time.Until(g.until))
	defer tick.Stop()
	defer end.Stop()
	defer g.transport.CloseIdleConnections()
	defer g.update(nil)
	for ctx.Err() == nil && time.Now().Before(g.until) {
		g.update(activeDevices(g.dir))
		select {
		case <-ctx.Done():
			return
		case <-end.C:
			return
		case <-tick.C:
		}
	}
}

func main() {
	dir := flag.String("dir", "/etc/smartcar-guests/active", "directory of active device IDs")
	until := flag.Int64("until", 1800288000, "exclusive Unix deadline (default 2027-01-19 00:00 +08)")
	flag.Parse()
	if flag.NArg() != 0 || !filepath.IsAbs(*dir) || *until <= 0 {
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	g := gateway{
		dir: *dir, until: time.Unix(*until, 0),
		transport: &http.Transport{
			DisableCompression:    true,
			ResponseHeaderTimeout: 40 * time.Second,
			IdleConnTimeout:       45 * time.Second,
			MaxIdleConnsPerHost:   16,
		},
	}
	g.run(ctx)
}
