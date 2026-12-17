package main

import (
	"context"
	"encoding/xml"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCaptureLive(t *testing.T) {
	room := os.Getenv("BOLEMA_TEST_ROOM")
	if !number.MatchString(room) {
		t.Skip()
	}
	dir := t.TempDir()
	db, err := openStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.db.Close()
	svc := newService(db, network())
	m, err := newMonitor(svc, dir)
	if err != nil {
		t.Fatal(err)
	}
	if os.Getenv("BOLEMA_HEVC") != "" {
		m.data.Codec = "H.265"
	}
	ctx := context.Background()
	if err = m.action(ctx, op{Op: "add", Link: liveOrigin + "/" + room, Monitor: true}); err != nil {
		t.Fatal(err)
	}
	r := m.data.Rooms[0]
	if r.Since == 0 {
		t.Skip("offline")
	}
	if err = m.action(ctx, op{Op: "start", ID: r.ID, Since: r.Since}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 180; i++ {
		time.Sleep(time.Second)
		m.mu.Lock()
		active := r.Rec != 0
		m.mu.Unlock()
		if os.Getenv("BOLEMA_VIDEO_TEST") != "" && i >= 16 {
			break
		}
		if !active {
			break
		}
		files, _ := filepath.Glob(filepath.Join(m.dir, "*.xml"))
		if len(files) > 0 && i >= 12 {
			f, _ := os.Stat(files[0])
			if f != nil && f.Size() > 170 {
				break
			}
		}
	}
	m.mu.Lock()
	stop := op{Op: "stop", ID: r.ID, Since: r.Since, Rec: r.Rec}
	m.mu.Unlock()
	if stop.Rec != 0 {
		if err = m.action(ctx, stop); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 60; i++ {
		time.Sleep(100 * time.Millisecond)
		m.mu.Lock()
		done := len(m.jobs) == 0
		m.mu.Unlock()
		if done {
			break
		}
	}
	if len(m.data.Clips) != 1 {
		t.Fatal("no recording", m.data.Logs)
	}
	c := m.data.Clips[0]
	t.Log(c.Quality, c.Media, "seconds", c.Seconds, "GB", c.Size, "chat", c.Danmu, "count", c.Comments)
	if os.Getenv("BOLEMA_VIDEO_TEST") != "" {
		if c.Seconds < 10 || c.Media == "" || stop.Rec == 0 {
			t.Fatal("incomplete capture")
		}
		return
	}
	w := httptest.NewRecorder()
	m.media(w, httptest.NewRequest("GET", "/media/"+c.ID+".xml", nil))
	var doc struct {
		D []string `xml:"d"`
	}
	if !c.Danmu || w.Code != 200 || xml.Unmarshal(w.Body.Bytes(), &doc) != nil || len(doc.D) != c.Comments {
		t.Fatal("invalid XML", m.data.Logs)
	}
	if err = m.action(ctx, op{Op: "delete", ID: c.ID}); err != nil {
		t.Fatal(err)
	}
	for _, ext := range []string{".xml", ".mp4"} {
		if _, e := os.Stat(filepath.Join(m.dir, c.ID+ext)); !os.IsNotExist(e) {
			t.Fatal("cleanup")
		}
	}
}
