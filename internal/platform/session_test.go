package platform

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func response(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}
}
func TestVisitorRefreshAndFallback(t *testing.T) {
	homes, guests, logins := 0, 0, 0
	client := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/" {
			homes++
			if r.Header.Get("Cookie") != "" {
				t.Fatal("credentials mixed")
			}
			x := response(200, "")
			x.Header.Set("Set-Cookie", "ttwid=visitor; Path=/; Secure")
			return x, nil
		}
		switch r.Header.Get("Cookie") {
		case "ttwid=visitor":
			guests++
			return response(200, "login"), nil
		case "session=test":
			logins++
			return response(200, "expired"), nil
		default:
			t.Fatal("unexpected cookies")
		}
		return nil, nil
	})}
	s := New(Douyin, client)
	endpoint := "https://live.douyin.com/123"
	inspect := func(r Outcome) Access {
		if string(r.Body) == "expired" {
			return InvalidLogin
		}
		return NeedsLogin
	}
	fetch := func(c Credential, fn func(Outcome) Access) Outcome {
		out, err := s.Get(context.Background(), endpoint, c, fn)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	c := Credential{Cookie: "session=test"}
	if r := fetch(c, func(Outcome) Access { return Public }); r.UsedLogin || logins != 0 {
		t.Fatal("expected visitor first")
	}
	if r := fetch(c, inspect); !r.Expired || r.UsedLogin || !r.LoginRequired {
		t.Fatal("expiry did not preserve guest")
	}
	c.Expired = true
	fetch(c, inspect)
	if homes != 1 || guests != 3 || logins != 1 {
		t.Fatal(homes, guests, logins)
	}
	s.until = time.Now().Add(-time.Second)
	fetch(c, inspect)
	if homes != 2 {
		t.Fatal("session not refreshed")
	}
	if _, err := s.Get(context.Background(), "https://live.bilibili.com/1", c, inspect); err == nil {
		t.Fatal("wrong host allowed")
	}
}
func TestUncertainIsNotExpired(t *testing.T) {
	for _, tc := range []struct {
		status   int
		body     string
		expired  bool
		verified bool
	}{
		{403, "", false, false}, {429, "", false, false}, {200, "invalid", false, false}, {200, `{"code":-101}`, true, false},
		{200, `{"code":0,"data":{"isLogin":true}}`, false, true},
	} {
		s := New(Bili, &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) { return response(tc.status, tc.body), nil })})
		res, err := s.Check(context.Background(), Credential{Cookie: "session=test"})
		if err != nil || res.Expired != tc.expired || res.Verified != tc.verified {
			t.Fatal(res, err)
		}
	}
	if ValidCookie("a=1\r\nOther: header") || ValidCookie("not-a-cookie") {
		t.Fatal("invalid cookie accepted")
	}
}
