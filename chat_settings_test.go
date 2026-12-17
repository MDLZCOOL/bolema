package main

import (
	"context"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestChatSettings(t *testing.T) {
	dir := t.TempDir()
	db, err := openStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.db.Close()
	svc := newService(db, network())
	load := func() *monitor {
		m, e := newMonitor(svc, dir)
		if e != nil {
			t.Fatal(e)
		}
		return m
	}
	m := load()
	m.data.Rooms = []*streamer{{roomInfo: roomInfo{ID: "bili-1", Platform: bili}, Monitor: true}}
	m.data.Clips = []clip{{ID: "old"}}
	if err = m.save(); err != nil {
		t.Fatal(err)
	}
	m = load()
	if !*m.data.Rooms[0].Danmu {
		t.Fatal("legacy room defaults")
	}
	if err = m.action(context.Background(), op{Op: "danmu", ID: "bili-1"}); err != nil {
		t.Fatal(err)
	}
	m = load()
	if *m.data.Rooms[0].Danmu {
		t.Fatal("toggle not saved")
	}
	for _, ext := range []string{".mp4", ".xml"} {
		if err = os.WriteFile(filepath.Join(m.dir, "old"+ext), []byte("fixture"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for path, status := range map[string]int{"/media/old": 200, "/media/old.xml": 404, "/media/other.xml": 404} {
		w := httptest.NewRecorder()
		m.media(w, httptest.NewRequest("GET", path, nil))
		if w.Code != status {
			t.Fatal(path, w.Code)
		}
	}
}
