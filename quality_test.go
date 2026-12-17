package main

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestQualitySelection(t *testing.T) {
	dir := t.TempDir()
	db, e := openStore(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer db.db.Close()
	client := network()
	client.Transport = localTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Query().Get("qn") != "10000" {
			t.Fatal("wrong target")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"data":{"playurl_info":{"playurl":{"stream":[{"format":[{"format_name":"flv","codec":[{"current_qn":250,"codec_name":"avc","base_url":"/test","url_info":[{"host":"https://live.bilivideo.com"}]}]}]}]}}}}`))}, nil
	})
	s := newService(db, client)
	ctx := context.Background()
	p := VideoPrefs{Quality: "原画", Codec: "H.264"}
	if _, _, err := s.selectStream(ctx, "1", p); err == nil {
		t.Fatal("unexpected downgrade")
	}
	p.Fallback = true
	if q, u, err := s.selectStream(ctx, "1", p); err != nil || q != "超清" || len(u) != 1 {
		t.Fatal(q, err)
	}
	m, e := newMonitor(s, dir)
	if e != nil {
		t.Fatal(e)
	}
	if e = m.action(ctx, op{Op: "video", Video: &p}); e != nil {
		t.Fatal(e)
	}
	m, e = newMonitor(s, dir)
	if e != nil || m.data.VideoPrefs != p {
		t.Fatal("settings lost", e)
	}
}
