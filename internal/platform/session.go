// Package platform keeps public visitor sessions separate from user credentials.
package platform

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	Bili   = "bili"
	Douyin = "douyin"
)

type Credential struct {
	Cookie  string
	Expired bool
}
type Outcome struct {
	Status        int
	Body          []byte
	UsedLogin     bool
	Expired       bool
	HasGuest      bool
	LoginRequired bool
}
type Session struct {
	client   *http.Client
	platform string
	mu       sync.Mutex
	jar      *cookiejar.Jar
	until    time.Time
}

func New(p string, client *http.Client) *Session { return &Session{platform: p, client: client} }
func ValidCookie(raw string) bool {
	if raw == "" || len(raw) > 16384 || strings.ContainsAny(raw, "\r\n") {
		return false
	}
	items, err := http.ParseCookie(raw)
	if err != nil || len(items) == 0 {
		return false
	}
	for _, item := range items {
		if item.Valid() != nil {
			return false
		}
	}
	return true
}
func (s *Session) allowed(u *url.URL) bool {
	if u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return false
	}
	switch s.platform {
	case Bili:
		return u.Host == "api.live.bilibili.com" || u.Host == "api.bilibili.com" || u.Host == "live.bilibili.com"
	case Douyin:
		return u.Host == "www.douyin.com" || u.Host == "live.douyin.com"
	}
	return false
}
func (s *Session) fetch(ctx context.Context, u *url.URL, jar *cookiejar.Jar, raw string) (Outcome, error) {
	if !s.allowed(u) {
		return Outcome{}, errors.New("平台域名不匹配")
	}
	req, err := http.NewRequestWithContext(ctx, "GET", u.String(), nil)
	if err != nil {
		return Outcome{}, err
	}
	if raw != "" {
		if !ValidCookie(raw) {
			return Outcome{}, errors.New("凭证格式无效")
		}
		req.Header.Set("Cookie", raw)
	}
	client := *s.client
	client.Jar = nil
	if jar != nil {
		client.Jar = jar
	}
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	res, err := client.Do(req)
	if err != nil {
		return Outcome{}, errors.New("平台连接失败")
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if err != nil {
		return Outcome{}, errors.New("平台响应不完整")
	}
	out := Outcome{Body: data, Status: res.StatusCode, UsedLogin: raw != ""}
	if jar != nil {
		out.HasGuest = len(jar.Cookies(u)) > 0
	}
	return out, nil
}

func (s *Session) visitor(ctx context.Context) (*cookiejar.Jar, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	home, _ := url.Parse("https://live.douyin.com/")
	if s.jar != nil && time.Now().Before(s.until) {
		if s.platform == Bili {
			return s.jar, nil
		}
		for _, c := range s.jar.Cookies(home) {
			if c.Name == "ttwid" && c.Value != "" {
				return s.jar, nil
			}
		}
		// Avoid repeated homepage requests when the server issues no visitor cookie.
		if time.Until(s.until) <= time.Minute {
			return s.jar, nil
		}
	}
	jar, _ := cookiejar.New(nil)
	ttl := 6 * time.Hour
	if s.platform == Douyin {
		r, err := s.fetch(ctx, home, jar, "")
		if err != nil {
			return nil, err
		}
		if r.Status >= 400 {
			return nil, errors.New("访客会话暂不可用")
		}
		ttl = time.Minute
		for _, c := range jar.Cookies(home) {
			if c.Name == "ttwid" && c.Value != "" {
				ttl = 6 * time.Hour
			}
		}
	}
	s.jar = jar
	s.until = time.Now().Add(ttl)
	return jar, nil
}

type Access int

const (
	Unknown Access = iota
	Public
	NeedsLogin
	InvalidLogin
)

// Get first tries a visitor session. The caller classifies explicit platform responses.
// Network failures, rate limits and generic forbidden responses are never proof of expiry.
func (s *Session) Get(ctx context.Context, endpoint string, cred Credential, inspect func(Outcome) Access) (Outcome, error) {
	u, err := url.Parse(endpoint)
	if err != nil || !s.allowed(u) {
		return Outcome{}, errors.New("不支持的请求地址")
	}
	jar, err := s.visitor(ctx)
	if err != nil {
		return Outcome{}, err
	}
	guest, err := s.fetch(ctx, u, jar, "")
	if err != nil {
		return Outcome{}, err
	}
	switch inspect(guest) {
	case NeedsLogin, InvalidLogin:
		guest.LoginRequired = true
	default:
		return guest, nil
	}
	if cred.Cookie == "" || cred.Expired {
		return guest, nil
	}
	logged, err := s.fetch(ctx, u, nil, cred.Cookie)
	if err != nil {
		return Outcome{}, err
	}
	switch inspect(logged) {
	case InvalidLogin:
		guest.Expired = true
		return guest, nil
	case NeedsLogin:
		logged.LoginRequired = true
	}
	return logged, nil
}

type Check struct {
	Text     string `json:"text"`
	Expired  bool   `json:"expired"`
	Verified bool   `json:"verified"`
}

func (s *Session) Check(ctx context.Context, c Credential) (Check, error) {
	if c.Cookie == "" || c.Expired {
		jar, err := s.visitor(ctx)
		if err != nil {
			return Check{}, err
		}
		if s.platform == Douyin {
			home, _ := url.Parse("https://live.douyin.com/")
			for _, item := range jar.Cookies(home) {
				if item.Name == "ttwid" && item.Value != "" {
					return Check{Text: "已获取抖音访客 Cookie", Verified: true}, nil
				}
			}
			return Check{Text: "平台未返回访客标识，稍后可重试"}, nil
		}
		u, _ := url.Parse("https://live.bilibili.com/")
		r, err := s.fetch(ctx, u, jar, "")
		if err != nil {
			return Check{}, err
		}
		if r.Status != 200 {
			return Check{}, errors.New("未确认访客连接")
		}
		return Check{Text: "访客已连接 B 站直播首页", Verified: true}, nil
	}
	endpoint := "https://api.bilibili.com/x/web-interface/nav"
	if s.platform == Douyin {
		endpoint = "https://www.douyin.com/aweme/v1/web/user/profile/self/"
	}
	u, _ := url.Parse(endpoint)
	r, err := s.fetch(ctx, u, nil, c.Cookie)
	if err != nil {
		return Check{}, err
	}
	unknown := Check{Text: "平台未明确返回登录信息，已保留配置"}
	if r.Status != 200 {
		return unknown, nil
	}
	if s.platform == Bili {
		var result struct {
			Code *int
			Data struct{ IsLogin *bool }
		}
		if json.Unmarshal(r.Body, &result) != nil || result.Code == nil {
			return unknown, nil
		}
		if *result.Code == -101 {
			return Check{Text: "登录已失效，已回退至游客模式", Expired: true}, nil
		}
		if *result.Code == 0 && result.Data.IsLogin != nil && *result.Data.IsLogin {
			return Check{Text: "平台已确认登录", Verified: true}, nil
		}
	} else {
		var result struct {
			Code    *int   `json:"status_code"`
			Message string `json:"status_msg"`
			User    struct {
				UID string `json:"uid"`
			} `json:"user"`
		}
		if json.Unmarshal(r.Body, &result) != nil || result.Code == nil {
			return unknown, nil
		}
		if *result.Code == 0 && result.User.UID != "" && result.User.UID != "0" {
			return Check{Text: "平台已确认登录", Verified: true}, nil
		}
		if *result.Code != 0 && (result.Message == "请先登录" || result.Message == "登录已过期" || result.Message == "未登录") {
			return Check{Text: "登录已失效，已回退至游客模式", Expired: true}, nil
		}
	}
	return unknown, nil
}
