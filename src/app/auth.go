package app

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

const cookieName = "bolema_session"

type attempts struct {
	count int
	until time.Time
}
type authState struct {
	mu       sync.Mutex
	failures map[string]attempts
}

func passwordHash(password string, salt []byte) []byte {
	hash, err := pbkdf2.Key(sha256.New, password, salt, 600000, 32)
	if err != nil {
		panic(err)
	}
	return hash
}
func initAdmin(db *sql.DB) error {
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS administrator(id INTEGER PRIMARY KEY CHECK(id=1),name TEXT NOT NULL,salt BLOB NOT NULL,hash BLOB NOT NULL);
 CREATE TABLE IF NOT EXISTS web_sessions(token BLOB PRIMARY KEY,expires INTEGER NOT NULL,remember INTEGER NOT NULL)`)
	if err != nil {
		return err
	}
	var id int
	err = db.QueryRow("SELECT id FROM administrator WHERE id=1").Scan(&id)
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	salt := make([]byte, 16)
	rand.Read(salt)
	_, err = db.Exec("INSERT INTO administrator VALUES(1,?,?,?)", "admin", salt, passwordHash("password", salt))
	return err
}
func sessionKey(r *http.Request) []byte {
	c, err := r.Cookie(cookieName)
	if err != nil || len(c.Value) < 32 {
		return nil
	}
	hash := sha256.Sum256([]byte(c.Value))
	return hash[:]
}
func (s *service) current(r *http.Request) (string, bool) {
	key := sessionKey(r)
	if key == nil {
		return "", false
	}
	var name string
	var remember bool
	err := s.db.db.QueryRow("SELECT name,remember FROM administrator,web_sessions WHERE id=1 AND token=? AND expires>?", key, time.Now().Unix()).Scan(&name, &remember)
	if err != nil {
		return "", false
	}
	return name, remember
}
func (s *service) requireLogin(w http.ResponseWriter, r *http.Request) bool {
	if name, _ := s.current(r); name != "" {
		return true
	}
	http.Error(w, "请先登录", 401)
	return false
}
func (s *service) authAPI(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Op, Username, Password, NewPassword string
		Remember                            bool
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	d.DisallowUnknownFields()
	if d.Decode(&q) != nil {
		http.Error(w, "无效请求", 400)
		return
	}
	respond := func(name string) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"username": name})
	}
	if q.Op == "session" {
		name, _ := s.current(r)
		respond(name)
		return
	}
	if q.Op != "login" && q.Op != "update" && q.Op != "logout" {
		http.Error(w, "无效请求", 400)
		return
	}
	s.auth.mu.Lock()
	defer s.auth.mu.Unlock()
	db := s.db.db
	cookie := &http.Cookie{Name: cookieName, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: r.TLS != nil}
	failure := func() { http.Error(w, "账号保存失败，请稍后重试", 500) }
	if q.Op == "logout" {
		if _, err := db.Exec("DELETE FROM web_sessions WHERE token=?", sessionKey(r)); err != nil {
			failure()
			return
		}
		cookie.MaxAge = -1
		http.SetCookie(w, cookie)
		respond("")
		return
	}
	if q.Op == "update" {
		name, remember := s.current(r)
		if name == "" {
			http.Error(w, "请重新登录", 401)
			return
		}
		q.Remember = remember
	}
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	if s.auth.failures == nil {
		s.auth.failures = make(map[string]attempts)
	}
	for addr, a := range s.auth.failures {
		if time.Now().After(a.until) {
			delete(s.auth.failures, addr)
		}
	}
	a := s.auth.failures[ip]
	if a.count >= 5 {
		http.Error(w, "尝试次数过多，请一分钟后重试", 429)
		return
	}
	var name string
	var salt, hash []byte
	if err := db.QueryRow("SELECT name,salt,hash FROM administrator WHERE id=1").Scan(&name, &salt, &hash); err != nil {
		failure()
		return
	}
	q.Username = strings.TrimSpace(q.Username)
	if subtle.ConstantTimeCompare(passwordHash(q.Password, salt), hash) != 1 || (q.Op == "login" && name != q.Username) {
		s.auth.failures[ip] = attempts{a.count + 1, time.Now().Add(time.Minute)}
		if q.Op == "login" {
			http.Error(w, "用户名或密码错误", 400)
		} else {
			http.Error(w, "当前密码错误", 400)
		}
		return
	}
	delete(s.auth.failures, ip)
	if q.Op == "update" {
		if q.Username == "" || utf8.RuneCountInString(q.Username) > 32 || strings.IndexFunc(q.Username, unicode.IsControl) != -1 {
			http.Error(w, "请输入 1 至 32 个字符的用户名", 400)
			return
		}
		name = q.Username
		if q.NewPassword != "" {
			if utf8.RuneCountInString(q.NewPassword) < 8 || utf8.RuneCountInString(q.NewPassword) > 128 || strings.TrimSpace(q.NewPassword) == "" {
				http.Error(w, "新密码长度应为 8 至 128 个字符", 400)
				return
			}
			rand.Read(salt)
			hash = passwordHash(q.NewPassword, salt)
		}
	}
	tx, err := db.Begin()
	if err != nil {
		failure()
		return
	}
	defer tx.Rollback()
	if q.Op == "update" {
		_, err = tx.Exec("UPDATE administrator SET name=?,salt=?,hash=? WHERE id=1", name, salt, hash)
		if err == nil {
			_, err = tx.Exec("DELETE FROM web_sessions")
		}
	} else {
		_, err = tx.Exec("DELETE FROM web_sessions WHERE expires<=? OR token=?", time.Now().Unix(), sessionKey(r))
	}
	if err != nil {
		failure()
		return
	}
	cookie.Value = rand.Text() + rand.Text()
	token := sha256.Sum256([]byte(cookie.Value))
	life := 24 * time.Hour
	if q.Remember {
		life = 30 * 24 * time.Hour
		cookie.MaxAge = int(life.Seconds())
	}
	_, err = tx.Exec("INSERT INTO web_sessions VALUES(?,?,?)", token[:], time.Now().Add(life).Unix(), q.Remember)
	if err != nil || tx.Commit() != nil {
		failure()
		return
	}
	http.SetCookie(w, cookie)
	respond(name)
}

func usesDefaultLogin(db *sql.DB) bool {
	var salt, hash []byte
	err := db.QueryRow("SELECT salt,hash FROM administrator WHERE id=1 AND name='admin'").Scan(&salt, &hash)
	return err == nil && subtle.ConstantTimeCompare(passwordHash("password", salt), hash) == 1
}
