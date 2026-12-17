package app

import (
	"bolema/src/internal/platform"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type localTransport func(*http.Request) (*http.Response, error)

func (f localTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestStorageAndExpiry(t *testing.T) {
	dir := t.TempDir()
	db, err := openStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	sent := 0
	svc := newService(db, &http.Client{Transport: localTransport(func(r *http.Request) (*http.Response, error) {
		txt := "login"
		if r.Header.Get("Cookie") != "" {
			txt = "expired"
		}
		if r.URL.Host == "sctapi.ftqq.com" {
			sent++
			txt = `{"code":0}`
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(txt))}, nil
	})})
	ctx := context.Background()
	for _, q := range []command{{Op: "account", ID: "bili", Value: "session=testPrivate123"}, {Op: "channel", ID: "serverchan", Enabled: true, Value: "SCTtestPrivate123"}} {
		res, err := svc.execute(ctx, q)
		b, _ := json.Marshal(res)
		if err != nil || bytes.Contains(b, []byte("testPrivate123")) {
			t.Fatal("output contains secret or failed", err)
		}
	}
	db.db.Close()
	file, _ := os.ReadFile(filepath.Join(dir, "integrations.db"))
	if len(file) == 0 || bytes.Contains(file, []byte("testPrivate123")) {
		t.Fatal("plaintext or missing db")
	}
	svc.db, err = openStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer svc.db.db.Close()
	for i := 0; i < 2; i++ {
		_, err = svc.PlatformGet(ctx, "bili", "https://api.live.bilibili.com/room", func(r platform.Outcome) platform.Access {
			if string(r.Body) == "expired" {
				return platform.InvalidLogin
			}
			return platform.NeedsLogin
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if sent != 1 {
		t.Fatal("expected single alert", sent)
	}
	cfg, _ := svc.db.read()
	if !cfg.Accounts["bili"].Expired {
		t.Fatal("not persisted")
	}
	if err = svc.save(command{Op: "account", ID: "bili", Value: "new=test"}); err != nil {
		t.Fatal(err)
	}
	if changed, _ := svc.expire("bili", "session=testPrivate123"); changed {
		t.Fatal("stale check changed new login")
	}
	host := "127.0.0.1:17321"
	h := svc.handler(host)
	for _, origin := range []string{"https://invalid.example", "http://" + host} {
		r := httptest.NewRequest("POST", "http://"+host+"/api/integrations", strings.NewReader(`{"op":"read"}`))
		r.Header.Set("X-Bolema", "settings")
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", origin)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if (origin == "http://"+host && w.Code != 401) || (origin != "http://"+host && w.Code != 403) {
			t.Fatal(w.Code)
		}
	}
}
func TestOutbound(t *testing.T) {
	for _, a := range []string{"127.0.0.1:443", "192.168.1.1:443", "[::1]:443", "[::ffff:10.0.0.1]:443", "169.254.169.254:443", "1.1.1.1:80"} {
		if publicAddr(a) {
			t.Fatal(a)
		}
	}
	if !publicAddr("1.1.1.1:443") {
		t.Fatal("public IP rejected")
	}
}
