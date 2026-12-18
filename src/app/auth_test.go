package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAdminSession(t *testing.T) {
	db, err := openStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.db.Close()
	if err = initAdmin(db.db); err != nil {
		t.Fatal(err)
	}
	host := "127.0.0.1:17321"
	h := newService(db, network()).handler()
	call := func(path, body string, c *http.Cookie, status int) *http.Cookie {
		t.Helper()
		method := "POST"
		if body == "" {
			method = "GET"
		}
		r := httptest.NewRequest(method, "http://"+host+path, strings.NewReader(body))
		r.Header.Set("Origin", "http://"+host)
		r.Header.Set("X-Bolema", "settings")
		r.Header.Set("Content-Type", "application/json")
		if c != nil {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s: got %d, want %d", path, w.Code, status)
		}
		if cookies := w.Result().Cookies(); len(cookies) > 0 {
			return cookies[0]
		}
		return nil
	}
	const auth = "/api/auth"
	const login = `{"op":"login","username":"admin","password":"password","remember":true}`
	const read = `{"op":"read"}`
	call("/media/a", "", nil, 401)
	call("/media/a.xml", "", nil, 401)
	call("/api/rooms", read, nil, 401)
	call(auth, `{"op":"update","username":"x","password":"password"}`, nil, 401)
	if !usesDefaultLogin(db.db) {
		t.Fatal("missing first login hint")
	}
	first := call(auth, login, nil, 200)
	if first == nil || !first.HttpOnly || first.MaxAge <= 0 || first.SameSite != http.SameSiteStrictMode {
		t.Fatal("invalid cookie")
	}
	call("/api/integrations", read, first, 200)
	call(auth, `{"op":"update","username":"x","password":"bad"}`, first, 400)
	next := call(auth, `{"op":"update","username":"x","password":"password","newPassword":"updated-test"}`, first, 200)
	call("/api/integrations", read, first, 401)
	call("/api/integrations", read, next, 200)
	if err := initAdmin(db.db); err != nil {
		t.Fatal(err)
	}
	if usesDefaultLogin(db.db) {
		t.Fatal("stale login hint")
	}
	call(auth, login, nil, 400)
	call(auth, `{"op":"logout"}`, next, 200)
	call("/api/integrations", read, next, 401)
	call(auth, `{"op":"login","username":"x","password":"updated-test"}`, nil, 200)
}
