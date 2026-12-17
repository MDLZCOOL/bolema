package main

import (
	"context"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestDestinationSwitch(t *testing.T) {
	dir := t.TempDir()
	db, e := openStore(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer db.db.Close()
	svc := newService(db, network())
	m, e := newMonitor(svc, dir)
	if e != nil {
		t.Fatal(e)
	}
	root := volumeFor(dir, volumes())
	t.Log("volume", root)
	change := func(path string) {
		t.Helper()
		if e := m.action(context.Background(), op{Op: "storage", Path: path, Mount: root}); e != nil {
			t.Fatal(e)
		}
	}
	m.data.Reserve = 1
	for _, id := range []string{"old", "new"} {
		loc := m.data.Storage
		if e := os.WriteFile(filepath.Join(m.target(loc).Path, id+".mp4"), []byte(id), 0600); e != nil {
			t.Fatal(e)
		}
		m.data.Clips = append(m.data.Clips, clip{ID: id, Storage: loc})
		change(filepath.Join(dir, "folder "+id))
	}
	m, e = newMonitor(svc, dir)
	if e != nil || m.data.Storage.Path != filepath.Join(dir, "folder new") {
		t.Fatal("reload", e)
	}
	for _, id := range []string{"old", "new"} {
		w := httptest.NewRecorder()
		m.media(w, httptest.NewRequest("GET", "/media/"+id, nil))
		if w.Code != 200 || w.Body.String() != id {
			t.Fatal(id, w.Code)
		}
	}
	loc := m.data.Storage
	loc.Identity = "missing"
	if loc.online() {
		t.Fatal("expected offline")
	}
	if _, e := prepareLocation(filepath.Join(dir, "x"), "missing", 1); e == nil {
		t.Fatal("wrong drive")
	}
}
