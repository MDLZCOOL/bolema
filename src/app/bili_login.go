package app

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"bolema/src/internal/platform"
	qrcode "github.com/skip2/go-qrcode"
)

const passport = "https://passport.bilibili.com/x/passport-login/web/qrcode/"

// Only the administrator session which requested the QR may poll it.
// The Bilibili polling key and login cookies never leave the service.
type qrLogin struct {
	mu      sync.Mutex
	current *qrAttempt
}
type qrAttempt struct {
	owner, id, key string
	expires        time.Time
	polling        bool
}
type passportReply struct {
	Code *int
	Data struct {
		URL  string
		Key  string `json:"qrcode_key"`
		Code *int
	}
}
type qrStatus struct {
	State string `json:"state"`
	ID    string `json:"id,omitempty"`
	Image string `json:"image,omitempty"`
}

func (s *service) passportRequest(ctx context.Context, endpoint string) (passportReply, []*http.Cookie, error) {
	var reply passportReply
	req, err := http.NewRequestWithContext(ctx, "GET", passport+endpoint, nil)
	if err != nil {
		return reply, nil, err
	}
	req.Header.Set("User-Agent", danmuUA)
	req.Header.Set("Referer", "https://passport.bilibili.com/")
	res, err := s.sender.Client.Do(req)
	if err != nil {
		return reply, nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&reply) != nil || reply.Code == nil || *reply.Code != 0 {
		return reply, nil, invalid
	}
	return reply, res.Cookies(), nil
}
func loginCookie(cookies []*http.Cookie) string {
	var pairs []string
	hasSession := false
	for _, c := range cookies {
		if c.Value == "" || c.MaxAge < 0 || c.Valid() != nil {
			continue
		}
		switch c.Name {
		case "SESSDATA", "DedeUserID", "DedeUserID__ckMd5", "bili_jct", "buvid3", "buvid4":
			pairs = append(pairs, c.Name+"="+c.Value)
			if c.Name == "SESSDATA" {
				hasSession = true
			}
		}
	}
	value := strings.Join(pairs, "; ")
	if !hasSession || !platform.ValidCookie(value) {
		return ""
	}
	return value
}
func (s *service) qrAPI(w http.ResponseWriter, r *http.Request) {
	var q struct{ Op, ID string }
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&q) != nil {
		http.Error(w, "请求无效", 400)
		return
	}
	send := func(v qrStatus) { w.Header().Set("Content-Type", "application/json"); json.NewEncoder(w).Encode(v) }
	state := func(v string) { send(qrStatus{State: v}) }
	owner := string(sessionKey(r))
	flow := &s.qr
	if q.Op == "generate" {
		reply, _, err := s.passportRequest(r.Context(), "generate")
		data := reply.Data
		u, e := url.Parse(data.URL)
		if err != nil || e != nil || u.Scheme != "https" || u.User != nil || (u.Host != "account.bilibili.com" && u.Host != "passport.bilibili.com") || data.Key == "" {
			http.Error(w, "暂时无法获取 B 站二维码，请稍后重试", 502)
			return
		}
		png, e := qrcode.Encode(data.URL, qrcode.Medium, 384)
		if e != nil {
			http.Error(w, "二维码生成失败", 502)
			return
		}
		a := &qrAttempt{owner: owner, id: rand.Text(), key: data.Key, expires: time.Now().Add(180 * time.Second)}
		flow.mu.Lock()
		flow.current = a
		flow.mu.Unlock()
		time.AfterFunc(time.Until(a.expires), func() {
			flow.mu.Lock()
			defer flow.mu.Unlock()
			if flow.current == a {
				flow.current = nil
			}
		})
		send(qrStatus{State: "waiting", ID: a.id, Image: "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)})
		return
	}
	flow.mu.Lock()
	a := flow.current
	if a == nil || a.owner != owner || q.ID != a.id || time.Now().After(a.expires) {
		flow.mu.Unlock()
		state("expired")
		return
	}
	if q.Op == "cancel" {
		flow.current = nil
		flow.mu.Unlock()
		state("cancelled")
		return
	}
	if q.Op != "poll" || a.polling {
		flow.mu.Unlock()
		http.Error(w, "无效的登录请求", 400)
		return
	}
	a.polling = true
	flow.mu.Unlock()
	reply, cookies, err := s.passportRequest(r.Context(), "poll?qrcode_key="+url.QueryEscape(a.key))
	flow.mu.Lock()
	defer flow.mu.Unlock()
	a.polling = false
	if flow.current != a || time.Now().After(a.expires) {
		state("expired")
		return
	}
	if err != nil || reply.Data.Code == nil {
		http.Error(w, "暂时无法查询扫码状态", 502)
		return
	}
	switch *reply.Data.Code {
	case 86101:
		state("waiting")
	case 86090:
		state("scanned")
	case 86038:
		flow.current = nil
		state("expired")
	case 0:
		flow.current = nil
		if !s.requireLogin(w, r) || r.Context().Err() != nil {
			return
		}
		value := loginCookie(cookies)
		if value == "" {
			http.Error(w, "未收到有效的登录凭证，请重新扫码", 422)
			return
		}
		if err := s.db.update(func(c *settings) error { c.Accounts["bili"] = account{Cookie: value}; return nil }); err != nil {
			http.Error(w, "登录凭证保存失败，请重新扫码", 500)
			return
		}
		state("success")
	default:
		flow.current = nil
		state("failed")
	}
}
