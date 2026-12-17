package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBiliQR(t *testing.T) {
	db, err := openStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.db.Close()
	if err = initAdmin(db.db); err != nil {
		t.Fatal(err)
	}
	const host = "127.0.0.1:17321"
	code := 86101
	svc := newService(db, &http.Client{Transport: localTransport(func(r *http.Request) (*http.Response, error) {
		if !strings.HasPrefix(r.URL.String(), passport) || r.Header.Get("Cookie") != "" {
			t.Fatal("unexpected request")
		}
		header := make(http.Header)
		body := `{"code":0,"data":{"qrcode_key":"private-key","url":"https://account.bilibili.com/login?test=1"}}`
		if strings.HasSuffix(r.URL.Path, "/poll") {
			if r.URL.Query().Get("qrcode_key") != "private-key" {
				t.Fatal("wrong key")
			}
			body = fmt.Sprintf(`{"code":0,"data":{"code":%d,"refresh_token":"private-refresh"}}`, code)
			if code == 0 {
				header.Add("Set-Cookie", "SESSDATA=private-session; HttpOnly; Secure; Path=/")
				header.Add("Set-Cookie", "DedeUserID=123; Path=/")
			}
		}
		return &http.Response{StatusCode: 200, Header: header, Body: io.NopCloser(strings.NewReader(body))}, nil
	})})
	h := svc.handler(host)
	call := func(cookie *http.Cookie, path, body string, status int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest("POST", "http://"+host+path, strings.NewReader(body))
		if cookie != nil {
			r.AddCookie(cookie)
		}
		r.Header.Set("Origin", "http://"+host)
		r.Header.Set("X-Bolema", "settings")
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status || bytes.Contains(w.Body.Bytes(), []byte("private-")) {
			t.Fatalf("invalid response %d", w.Code)
		}
		return w
	}
	const endpoint = "/api/bili-login"
	call(nil, endpoint, `{"op":"generate"}`, 401)
	login := func() *http.Cookie {
		return call(nil, "/api/auth", `{"op":"login","username":"admin","password":"password"}`, 200).Result().Cookies()[0]
	}
	user, other := login(), login()
	qr := func(c *http.Cookie, op, id string) qrStatus {
		t.Helper()
		w := call(c, endpoint, fmt.Sprintf(`{"op":"%s","id":"%s"}`, op, id), 200)
		var v qrStatus
		if json.Unmarshal(w.Body.Bytes(), &v) != nil || w.Header().Get("Set-Cookie") != "" {
			t.Fatal("invalid QR response")
		}
		return v
	}
	first := qr(user, "generate", "")
	if first.ID == "" || !strings.HasPrefix(first.Image, "data:image/png;base64,") {
		t.Fatal("no QR image")
	}
	if qr(other, "poll", first.ID).State != "expired" || qr(user, "poll", first.ID).State != "waiting" {
		t.Fatal("session isolation")
	}
	code = 86090
	if qr(user, "poll", first.ID).State != "scanned" {
		t.Fatal("scan not detected")
	}
	qr(user, "cancel", first.ID)
	code = 0
	if qr(user, "poll", first.ID).State != "expired" {
		t.Fatal("cancel not honored")
	}
	cfg, _ := db.read()
	if cfg.Accounts["bili"].Cookie != "" {
		t.Fatal("premature save")
	}
	second := qr(user, "generate", "")
	if qr(user, "poll", second.ID).State != "success" || qr(user, "poll", second.ID).State != "expired" {
		t.Fatal("not single use")
	}
	cfg, _ = db.read()
	if cfg.Accounts["bili"].Cookie != "SESSDATA=private-session; DedeUserID=123" {
		t.Fatal("missing login")
	}
	call(user, "/api/integrations", `{"op":"read"}`, 200)
	code = 86038
	third := qr(user, "generate", "")
	if qr(user, "poll", third.ID).State != "expired" {
		t.Fatal("expiry")
	}
	after, _ := db.read()
	if after.Accounts["bili"] != cfg.Accounts["bili"] {
		t.Fatal("previous credentials lost")
	}
}
