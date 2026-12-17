package app

import (
	"bolema/src/internal/notify"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	_ "modernc.org/sqlite"
	"os"
	"path/filepath"
	"sync"
)

type account struct {
	Cookie  string
	Expired bool
}
type settings struct {
	Channels map[string]notify.Channel
	Accounts map[string]account
	Policy   notify.Policy
}
type store struct {
	mu     sync.Mutex
	db     *sql.DB
	cipher cipher.AEAD
}

func openStore(dir string) (*store, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "integrations.key")
	dbPath := filepath.Join(dir, "integrations.db")
	key, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		if _, statErr := os.Stat(dbPath); !errors.Is(statErr, os.ErrNotExist) {
			return nil, errors.New("缺少原密钥，保留数据库并停止启动")
		}
		key = make([]byte, 32)
		rand.Read(key)
		f, e := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if e != nil {
			return nil, e
		}
		_, err = f.Write(key)
		if e = f.Close(); e != nil {
			return nil, e
		}
	}
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	box, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err = db.Exec("CREATE TABLE IF NOT EXISTS integrations (id INTEGER PRIMARY KEY, data BLOB NOT NULL)"); err != nil {
		db.Close()
		return nil, err
	}
	s := &store{db: db, cipher: box}
	if _, err = s.read(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}
func (s *store) read() (settings, error) {
	cfg := settings{Channels: map[string]notify.Channel{}, Accounts: map[string]account{}, Policy: notify.Policy{Warning: true, Template: "{主播} 在{平台}开播了！\n{标题}\n{链接}"}}
	var blob []byte
	err := s.db.QueryRow("SELECT data FROM integrations WHERE id=1").Scan(&blob)
	if errors.Is(err, sql.ErrNoRows) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	plain, err := s.cipher.Open(nil, nil, blob, nil)
	if err != nil {
		return cfg, err
	}
	err = json.Unmarshal(plain, &cfg)
	return cfg, err
}
func (s *store) update(fn func(*settings) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := s.read()
	if err != nil {
		return err
	}
	if err = fn(&c); err != nil {
		return err
	}
	plain, err := json.Marshal(c)
	if err != nil {
		return err
	}
	_, err = s.db.Exec("INSERT OR REPLACE INTO integrations(id,data) VALUES(1,?)", s.cipher.Seal(nil, nil, plain, nil))
	return err
}
