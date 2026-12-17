package app

import (
	"bolema/src/internal/notify"
	"bolema/src/internal/platform"
	"bolema/src/web"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type service struct {
	qr       qrLogin
	auth     authState
	live     *monitor
	db       *store
	sessions map[string]*platform.Session
	sender   notify.Sender
}

func newService(db *store, c *http.Client) *service {
	return &service{db: db, sender: notify.Sender{Client: c}, sessions: map[string]*platform.Session{
		"bili": platform.New(platform.Bili, c),
	}}
}

func publicAddr(s string) bool {
	ip, err := netip.ParseAddrPort(s)
	if err != nil || ip.Port() != 443 {
		return false
	}
	a := ip.Addr().Unmap()
	if !a.IsGlobalUnicast() || a.IsPrivate() || a.IsLoopback() || a.Zone() != "" {
		return false
	}
	if a.Is6() && !netip.MustParsePrefix("2000::/3").Contains(a) {
		return false
	}
	for _, prefix := range []string{"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "198.18.0.0/15", "240.0.0.0/4", "2001::/32", "2002::/16"} {
		if netip.MustParsePrefix(prefix).Contains(a) {
			return false
		}
	}
	return true
}
func network() *http.Client {
	// Check the address at dial time, not just the user-supplied hostname.
	dial := net.Dialer{Timeout: 5 * time.Second, ControlContext: func(_ context.Context, _, addr string, _ syscall.RawConn) error {
		if !publicAddr(addr) {
			return errors.New("仅支持公网 HTTPS 地址")
		}
		return nil
	}}
	return &http.Client{Transport: &http.Transport{DialContext: dial.DialContext, TLSHandshakeTimeout: 5 * time.Second, IdleConnTimeout: 60 * time.Second, MaxIdleConns: 10},
		Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

type command struct {
	Op      string        `json:"op"`
	ID      string        `json:"id"`
	Value   string        `json:"value"`
	Chat    string        `json:"chat"`
	Enabled bool          `json:"enabled"`
	Policy  notify.Policy `json:"policy"`
}
type view struct {
	Configured bool `json:"configured"`
	Enabled    bool `json:"enabled"`
	Expired    bool `json:"expired"`
}
type response struct {
	Channels map[string]view `json:"channels"`
	Accounts map[string]view `json:"accounts"`
	Policy   notify.Policy   `json:"policy"`
	Message  string          `json:"message"`
	OK       bool            `json:"ok"`
}

func (s *service) snapshot(msg string, ok bool) (response, error) {
	c, err := s.db.read()
	if err != nil {
		return response{}, err
	}
	data := response{map[string]view{}, map[string]view{}, c.Policy, msg, ok}
	for _, id := range notify.IDs() {
		ch := c.Channels[id]
		data.Channels[id] = view{Configured: ch.Secret != "", Enabled: ch.Enabled}
	}
	for id := range s.sessions {
		a := c.Accounts[id]
		data.Accounts[id] = view{Configured: a.Cookie != "", Expired: a.Expired}
	}
	return data, nil
}

var invalid = errors.New("配置无效，请核对格式")

func (s *service) save(cmd command) error {
	if cmd.Op == "account" || cmd.Op == "removeAccount" {
		s.qr.mu.Lock()
		defer s.qr.mu.Unlock()
		s.qr.current = nil
	}
	return s.db.update(func(c *settings) error {
		id := cmd.ID
		switch cmd.Op {
		case "account":
			if s.sessions[id] == nil || !platform.ValidCookie(cmd.Value) {
				return invalid
			}
			c.Accounts[id] = account{Cookie: cmd.Value}
		case "removeAccount":
			if s.sessions[id] == nil {
				return invalid
			}
			delete(c.Accounts, id)
		case "channel":
			ch := notify.Channel{Secret: cmd.Value, Enabled: cmd.Enabled}
			if id == "telegram" {
				ch.Chat = cmd.Chat
			}
			if !notify.Valid(id, ch) {
				return invalid
			}
			c.Channels[id] = ch
		case "enable":
			ch := c.Channels[id]
			if !notify.Valid(id, ch) {
				return invalid
			}
			ch.Enabled = cmd.Enabled
			c.Channels[id] = ch
		case "removeChannel":
			delete(c.Channels, id)
		case "policy":
			if strings.TrimSpace(cmd.Policy.Template) == "" || len(cmd.Policy.Template) > 4096 {
				return invalid
			}
			c.Policy = cmd.Policy
		default:
			return invalid
		}
		return nil
	})
}

// Only invalidate the credential checked by this request, never its replacement.
func (s *service) expire(id, raw string) (bool, error) {
	changed := false
	err := s.db.update(func(c *settings) error {
		entry := c.Accounts[id]
		if raw != "" && entry.Cookie == raw && !entry.Expired {
			entry.Expired = true
			c.Accounts[id] = entry
			changed = true
		}
		return nil
	})
	return changed, err
}

// PlatformGet is the entry point for future room and stream adapters.
func (s *service) PlatformGet(ctx context.Context, id, endpoint string, inspect func(platform.Outcome) platform.Access) (platform.Outcome, error) {
	sess := s.sessions[id]
	if sess == nil {
		return platform.Outcome{}, invalid
	}
	cfg, err := s.db.read()
	if err != nil {
		return platform.Outcome{}, err
	}
	a := cfg.Accounts[id]
	out, err := sess.Get(ctx, endpoint, platform.Credential(a), inspect)
	if err == nil && out.Expired {
		changed, saveErr := s.expire(id, a.Cookie)
		if saveErr != nil {
			return out, saveErr
		}
		if changed {
			s.sender.Deliver(ctx, cfg.Policy, cfg.Channels, notify.Event{Kind: "expired", Platform: id, Detail: "已切换至游客模式，请在平台账号中更新登录信息。"})
		}
	}
	return out, err
}

func (s *service) execute(ctx context.Context, q command) (response, error) {
	q.Value = strings.TrimSpace(q.Value)
	q.Chat = strings.TrimSpace(q.Chat)
	switch q.Op {
	case "read":
		return s.snapshot("", true)
	case "test", "check":
		c, err := s.db.read()
		if err != nil {
			return response{}, err
		}
		if q.Op == "test" {
			ch := c.Channels[q.ID]
			if !notify.Valid(q.ID, ch) {
				return response{}, invalid
			}
			result := s.sender.Test(ctx, q.ID, ch)
			return s.snapshot(result.Text, result.OK)
		}
		session := s.sessions[q.ID]
		if session == nil {
			return response{}, invalid
		}
		a := c.Accounts[q.ID]
		result, err := session.Check(ctx, platform.Credential(a))
		if err != nil {
			return s.snapshot("暂时无法连接平台，已保留原配置", false)
		}
		if result.Expired {
			if _, err = s.expire(q.ID, a.Cookie); err != nil {
				return response{}, err
			}
		}
		return s.snapshot(result.Text, result.Verified)
	default:
		if err := s.save(q); err != nil {
			return response{}, err
		}
		return s.snapshot("配置已保存", true)
	}
}

func (s *service) handler(host string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; connect-src 'self'; img-src https: data:; media-src 'self'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; frame-ancestors 'none'; form-action 'none'; base-uri 'none'")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if r.Host != host {
			http.Error(w, "仅支持本机访问", 403)
			return
		}
		if r.Method == "GET" && r.URL.Path == "/" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Write(web.Index)
			return
		}
		if (r.Method == "GET" || r.Method == "HEAD") && strings.HasPrefix(r.URL.Path, "/media/") {
			if !s.requireLogin(w, r) {
				return
			}
			if s.live == nil {
				http.NotFound(w, r)
				return
			}
			s.live.media(w, r)
			return
		}
		if r.URL.Path != "/api/integrations" && r.URL.Path != "/api/rooms" && r.URL.Path != "/api/auth" && r.URL.Path != "/api/bili-login" {
			http.NotFound(w, r)
			return
		}
		if r.Method != "POST" || r.Header.Get("Origin") != "http://"+host || r.Header.Get("X-Bolema") != "settings" || r.Header.Get("Content-Type") != "application/json" {
			http.Error(w, "仅允许同源设置请求", 403)
			return
		}
		if r.URL.Path == "/api/auth" {
			s.authAPI(w, r)
			return
		}
		if !s.requireLogin(w, r) {
			return
		}
		if r.URL.Path == "/api/bili-login" {
			s.qrAPI(w, r)
			return
		}
		if r.URL.Path == "/api/rooms" && s.live != nil {
			s.live.api(w, r)
			return
		}
		var q command
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 48<<10))
		d.DisallowUnknownFields()
		if d.Decode(&q) != nil {
			http.Error(w, "请求格式无效", 400)
			return
		}
		out, err := s.execute(r.Context(), q)
		if errors.Is(err, invalid) {
			http.Error(w, invalid.Error(), 400)
			return
		}
		if err != nil {
			http.Error(w, "配置存储失败", 500)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		json.NewEncoder(w).Encode(out)
	})
}

// Run starts the HTTP server and background monitoring jobs.
func Run() {
	lan := flag.String("lan", "", "LAN IPv4 address")
	passFile := flag.String("password-file", "", "administrator password file")
	port := flag.Int("port", 17321, "本机端口")
	data := flag.String("data", "data", "配置与密钥目录")
	flag.Parse()
	if *port < 1 || *port > 65535 {
		log.Fatal("端口无效")
	}
	db, err := openStore(*data)
	if err != nil {
		log.Fatal(err)
	}
	defer db.db.Close()
	if err := initAdmin(db.db); err != nil {
		log.Fatal(err)
	}
	addr := "127.0.0.1:" + strconv.Itoa(*port)
	svc := newService(db, network())
	svc.live, err = newMonitor(svc, *data)
	if err != nil {
		log.Fatal(err)
	}
	go svc.live.loop()
	go svc.live.backfill()
	if *lan != "" {
		ip, e := netip.ParseAddr(*lan)
		if e != nil || !ip.Is4() || !ip.IsPrivate() {
			log.Fatal("仅允许私有 IPv4 地址")
		}
		buf, e := os.ReadFile(*passFile)
		password := strings.TrimSpace(string(buf))
		if *passFile != "" && (e != nil || len(password) < 16) {
			log.Fatal("管理员密钥未配置")
		}
		host := net.JoinHostPort(*lan, strconv.Itoa(*port))
		next := svc.handler(host)
		subnet := netip.PrefixFrom(ip, 24)
		protected := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			client, e := netip.ParseAddrPort(r.RemoteAddr)
			if e != nil || !subnet.Contains(client.Addr()) || r.Host != host {
				http.Error(w, "仅限内网", 403)
				return
			}
			name, pass, ok := r.BasicAuth()
			if *passFile != "" && (!ok || name != "admin" || subtle.ConstantTimeCompare([]byte(pass), []byte(password)) != 1) {
				w.Header().Set("WWW-Authenticate", `Basic realm="BoLeMa", charset="UTF-8"`)
				http.Error(w, "请使用管理员账号登录", 401)
				return
			}
			next.ServeHTTP(w, r)
		})
		remote := http.Server{Addr: host, Handler: protected, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second}
		go func() { log.Fatal(remote.ListenAndServe()) }()
	}
	server := http.Server{Addr: addr, Handler: svc.handler(addr), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 8 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second}
	fmt.Println("播了吗 · 本机设置服务 http://" + addr)
	log.Print(server.ListenAndServe())
}
