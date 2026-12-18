package app

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"net/http"
	"os/exec"
	"testing"
	"time"
)

func TestTaskRetryDelay(t *testing.T) {
	for _, held := range []bool{false, true} {
		for i, want := range []int{5, 10, 20, 40, 60, 60} {
			if held {
				want = min(want, 15)
			}
			if got := retryDelay(i+1, held); got != time.Duration(want)*time.Second {
				t.Fatal(i, held, got)
			}
		}
	}
}

type closeBuffer struct{ bytes.Buffer }

func (*closeBuffer) Close() error { return nil }

func TestFLVReconnect(t *testing.T) {
	header := []byte{'F', 'L', 'V', 1, 1, 0, 0, 0, 9, 0, 0, 0, 0}
	tag := func(kind, flag, packet byte, stamp uint32) []byte {
		b := []byte{kind, 0, 0, 3, 0, 0, 0, 0, 0, 0, 0, flag, packet, 1, 0, 0, 0, 14}
		binary.BigEndian.PutUint32(b[4:], stamp<<8|stamp>>24)
		return b
	}
	config := tag(9, 0x17, 0, 0)
	key := tag(9, 0x17, 1, 0)
	first := bytes.Join([][]byte{header, config, tag(9, 0x17, 1, 0x1000010), key[:12]}, nil)
	next := bytes.Join([][]byte{header, tag(18, 0, 0, 0), config, tag(9, 0x27, 1, 0), key, tag(9, 0x27, 1, 40)}, nil)
	var out closeBuffer
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	opened := 0
	relayFLV(ctx, &out, io.NopCloser(bytes.NewReader(first)), func(context.Context, int) io.ReadCloser {
		opened++
		return io.NopCloser(bytes.NewReader(next))
	}, func(n int) {
		if n > 0 && opened > 0 {
			cancel()
		}
	})
	raw := out.Bytes()
	if opened != 1 || len(raw) != len(header)+4*len(key) || bytes.Count(raw, header) != 1 {
		t.Fatal(opened, len(raw))
	}
	stamp := func(i int) uint32 { u := binary.BigEndian.Uint32(raw[len(header)+i*len(key)+4:]); return u>>8 | u<<24 }
	if stamp(2) <= stamp(1) || stamp(3)-stamp(2) != 40 {
		t.Fatal(stamp(1), stamp(2), stamp(3))
	}
}

func TestFFmpegFLVContinuity(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg unavailable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	raw, err := exec.CommandContext(ctx, "ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=size=160x90:rate=10", "-f", "lavfi", "-i", "sine=frequency=440", "-t", "2", "-c:v", "libx264", "-bf", "0", "-g", "10", "-c:a", "aac", "-f", "flv", "pipe:1").Output()
	if err != nil {
		t.Fatal(err)
	}
	var timeline flvTimeline
	var joined bytes.Buffer
	for _, part := range [][]byte{raw[:len(raw)-3], raw} {
		timeline.forward(ctx, io.NopCloser(bytes.NewReader(part)), &joined, func() {}, time.Second)
	}
	cmd := exec.CommandContext(ctx, "ffmpeg", "-v", "error", "-xerror", "-f", "flv", "-i", "pipe:0", "-c", "copy", "-movflags", "+frag_keyframe+empty_moov+default_base_moof", "-f", "mp4", "pipe:1")
	cmd.Stdin = &joined
	var log bytes.Buffer
	cmd.Stderr = &log
	mp4, err := cmd.Output()
	if err != nil {
		t.Fatal(err, log.String())
	}
	decode := exec.CommandContext(ctx, "ffmpeg", "-v", "error", "-xerror", "-i", "pipe:0", "-map", "0:v", "-fps_mode", "passthrough", "-f", "framemd5", "pipe:1")
	decode.Stdin = bytes.NewReader(mp4)
	decode.Stderr = &log
	frames, err := decode.Output()
	if err != nil || bytes.Count(frames, []byte("\n0,")) != 40 {
		t.Fatal(err, log.String(), bytes.Count(frames, []byte("\n0,")))
	}
}

func TestStopDuringTaskRetry(t *testing.T) {
	for _, mode := range []string{"manual", "offline"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			db, err := openStore(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer db.db.Close()
			client := &http.Client{Transport: localTransport(func(*http.Request) (*http.Response, error) { return nil, io.ErrUnexpectedEOF })}
			m, err := newMonitor(newService(db, client), dir)
			if err != nil {
				t.Fatal(err)
			}
			m.data.Reserve = 0
			r := &streamer{roomInfo: roomInfo{Platform: bili, ID: "bili-1", Since: 123}, Monitor: true, Auto: mode == "offline"}
			m.data.Rooms = []*streamer{r}
			m.mu.Lock()
			m.start(r, !r.Auto)
			job := m.jobs[r.ID]
			stop := op{Op: "stop", ID: r.ID, Since: r.Since, Rec: r.Rec}
			m.mu.Unlock()
			if job == nil {
				t.Fatal("missing job")
			}
			deadline := time.Now().Add(3 * time.Second)
			for {
				m.mu.Lock()
				waiting := r.Reconnecting > 0
				m.mu.Unlock()
				if waiting {
					break
				}
				if time.Now().After(deadline) {
					job.cancel()
					t.Fatal("not retrying")
				}
				time.Sleep(10 * time.Millisecond)
			}
			if mode == "manual" {
				if err = m.action(context.Background(), stop); err != nil {
					t.Fatal(err)
				}
			} else {
				m.mu.Lock()
				m.update(r, roomInfo{}, io.ErrUnexpectedEOF)
				m.update(r, roomInfo{ID: r.ID, Platform: bili}, nil)
				if r.Stopping || r.Since == 0 {
					t.Error("premature offline")
				}
				m.update(r, roomInfo{ID: r.ID, Platform: bili}, nil)
				m.mu.Unlock()
			}
			select {
			case <-job.finished:
			case <-time.After(time.Second):
				t.Fatal("retry was not cancelled")
			}
			m.mu.Lock()
			defer m.mu.Unlock()
			if r.Rec != 0 || r.Reconnecting != 0 || m.jobs[r.ID] != nil {
				t.Fatal("stale task")
			}
		})
	}
}
