package app

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"
	"time"
)

func TestIdempotentStop(t *testing.T) {
	db, e := openStore(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer db.db.Close()
	m, e := newMonitor(newService(db, network()), t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	r := &streamer{roomInfo: roomInfo{ID: "1", Since: 101}, Monitor: true, Auto: true, Rec: 202}
	m.data.Rooms = []*streamer{r}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m.jobs["1"] = &recordTask{cancel: cancel}
	toggle := op{Op: "auto", ID: "1"}
	for _, enabled := range []bool{false, true, false, true} {
		if err := m.action(ctx, toggle); err != nil {
			t.Fatal(err)
		}
		m.update(r, r.roomInfo, nil)
		if r.Auto != enabled || r.Rec != 202 || r.Stopping || ctx.Err() != nil {
			t.Fatal("auto toggle interrupted active recording")
		}
	}
	stop := op{Op: "stop", ID: "1", Since: 101, Rec: 202}
	if m.action(ctx, stop) != nil || ctx.Err() == nil || !r.Stopping || !r.Stopped {
		t.Fatal("not cancelled")
	}
	r.Rec = 0
	r.Stopping = false
	delete(m.jobs, "1")
	if m.action(ctx, stop) != nil || r.Rec != 0 || !r.Stopped {
		t.Fatal("duplicate stop restarted recording")
	}
	m.update(r, r.roomInfo, nil)
	if r.Rec != 0 {
		t.Fatal("poll restarted recording")
	}
	r.Rec = 303
	r.Stopped = false
	if m.action(ctx, stop) != nil || r.Stopped || r.Stopping {
		t.Fatal("old stop targeted a newer job")
	}
}

func TestStopAtFLVBoundary(t *testing.T) {
	header := []byte{'F', 'L', 'V', 1, 5, 0, 0, 0, 9, 0, 0, 0, 0}
	tag := []byte{9, 0, 0, 4, 0, 0, 0, 0, 0, 0, 0, 1, 2, 3, 4, 0, 0, 0, 15}
	complete := append(header, tag...)
	for i := 0; i < len(tag); i++ {
		raw := append(append([]byte{}, complete...), tag[:i]...)
		data, err := io.ReadAll(&flvReader{src: bytes.NewReader(raw)})
		if err != nil || !bytes.Equal(data, complete) {
			t.Fatalf("truncation at %d", i)
		}
	}
}
func TestLiveTransition(t *testing.T) {
	db, err := openStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.db.Close()
	s := newService(db, network())
	m, err := newMonitor(s, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r := &streamer{roomInfo: roomInfo{Platform: dy, ID: "test", Name: "test"}, Monitor: true}
	info := r.roomInfo
	info.Since = 123
	info.Session = "one"
	m.update(r, info, nil)
	if len(m.data.Logs) != 1 {
		t.Fatal("missing start")
	}
	r.Stopped = true
	info.Since = 200
	m.update(r, info, nil)
	if !r.Stopped || r.Since != 123 || len(m.data.Logs) != 1 {
		t.Fatal("same session changed")
	}
	m.update(r, roomInfo{}, errors.New("timeout"))
	if r.Since == 0 || !r.Error {
		t.Fatal("false offline")
	}
	info.Since = 0
	m.update(r, info, nil)
	if r.Since == 0 {
		t.Fatal("missing debounce")
	}
	m.update(r, info, nil)
	if r.Since != 0 || r.Stopped {
		t.Fatal("missing session reset")
	}
	info.Since = time.Now().UnixMilli()
	info.Session = "two"
	m.update(r, info, nil)
	if r.Since != info.Since {
		t.Fatal("missing next session")
	}
}
func TestRoomAndStreamHosts(t *testing.T) {
	for _, url := range []string{"https://live.bilibili.com.evil.org/1", "https://live.douyin.com/1", "https://v.douyin.com/abc/", "http://localhost/1"} {
		if roomRE.MatchString(url) {
			t.Fatal("unexpected target")
		}
	}
	if mediaURL("https://evil.example.com/v.flv") != "" || mediaURL("https://a.douyinliving.com/v.flv") != "" || mediaURL("https://a.bilivideo.com/v.flv") == "" {
		t.Fatal("invalid stream host handling")
	}
}

func TestStoppedRecordingStatus(t *testing.T) {
	r := streamer{roomInfo: roomInfo{Since: 101}, RecordedSince: 101, Stopped: true}
	if !r.recordedThisSession() {
		t.Fatal("manual stop lost session recording")
	}
	r.Since = 202
	if r.recordedThisSession() {
		t.Fatal("prior recording leaked into next broadcast")
	}
}
