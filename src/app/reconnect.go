package app

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"time"
)

type streamBody struct {
	io.ReadCloser
	cancel context.CancelFunc
}

func (b *streamBody) Close() error { b.cancel(); return b.ReadCloser.Close() }

// A single FFmpeg input spans multiple HTTP responses. Keep the output clock
// running across gaps so wall-clock danmu stays aligned with playback.
type flvTimeline struct {
	header, video bool
	configs       [2][]byte
	last          time.Time
	dts, offset   uint32
}

func (t *flvTimeline) forward(ctx context.Context, body io.ReadCloser, out io.Writer, recovered func(), stall time.Duration) {
	defer body.Close()
	stop := context.AfterFunc(ctx, func() { body.Close() })
	defer stop()
	reader := flvReader{src: body}
	timer := time.AfterFunc(stall, func() { body.Close() })
	defer timer.Stop()
	header, err := reader.next()
	if err != nil {
		return
	}
	if !t.header {
		if _, err = out.Write(header); err != nil {
			return
		}
		t.header = true
		t.video = header[4]&1 != 0
	} else if t.video != (header[4]&1 != 0) {
		return
	}
	resume := !t.last.IsZero()
	first := true
	for ctx.Err() == nil {
		b, err := reader.next()
		if err != nil {
			return
		}
		if binary.BigEndian.Uint32(b[len(b)-4:]) != uint32(len(b)-4) {
			return
		}
		kind := b[0] & 31
		if kind != 8 && kind != 9 {
			if !resume && t.offset == 0 && kind == 18 {
				if _, err = out.Write(b); err != nil {
					return
				}
			}
			continue
		}
		data := b[11 : len(b)-4]
		if len(data) < 2 {
			return
		}
		video := kind == 9
		enhanced := video && data[0]&128 != 0
		config := video && ((enhanced && data[0]&15 == 0) || (!enhanced && data[1] == 0)) || !video && data[0]>>4 == 10 && data[1] == 0
		if video && (enhanced && data[0]&15 == 2 || !enhanced && data[1] == 2) {
			continue
		}
		if config {
			prev := &t.configs[kind-8]
			if *prev != nil && !bytes.Equal(*prev, data) {
				t.last = time.Time{} // Restart the muxer on a codec configuration change.
				return
			}
			if resume {
				continue
			}
			*prev = bytes.Clone(data)
		}
		ts := binary.BigEndian.Uint32(b[4:8])
		ts = ts>>8 | ts<<24
		if resume {
			// Ignore duplicated sequence headers and partial GOPs after reconnect.
			if t.video && (!video || (data[0]>>4)&7 != 1) {
				continue
			}
			t.offset = t.dts + uint32(max(1, time.Since(t.last).Milliseconds())) - ts
			resume = false
		}
		stamp := ts + t.offset
		binary.BigEndian.PutUint32(b[4:8], stamp<<8|stamp>>24)
		if _, err = out.Write(b); err != nil {
			return
		}
		if !config {
			if t.last.IsZero() || int32(stamp-t.dts) > 0 {
				t.dts = stamp
			}
			t.last = time.Now()
			timer.Reset(stall)
			if first {
				recovered()
				first = false
			}
		}
	}
}

func waitRetry(ctx context.Context, delay time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(delay):
		return ctx.Err() == nil
	}
}

func retryDelay(failures int, held bool) time.Duration {
	limit := 60 * time.Second
	if held {
		limit = 15 * time.Second
	}
	return min(limit, 5*time.Second<<min(4, max(0, failures-1)))
}

func relayFLV(ctx context.Context, out io.WriteCloser, body io.ReadCloser, open func(context.Context, int) io.ReadCloser, status func(int)) {
	defer out.Close()
	var timeline flvTimeline
	timeline.forward(ctx, body, out, func() { status(0) }, 30*time.Second)
	for attempt := 1; ctx.Err() == nil && !timeline.last.IsZero(); attempt++ {
		last := timeline.last
		remaining := 54*time.Second - time.Since(last)
		delay := time.Duration(min(attempt, 5)) * time.Second
		if remaining <= delay {
			return
		}
		status(attempt)
		if !waitRetry(ctx, delay) {
			return
		}
		conn, cancel := context.WithCancel(ctx)
		deadline := time.AfterFunc(time.Until(last.Add(54*time.Second)), cancel)
		if next := open(conn, attempt); next != nil {
			timeline.forward(conn, next, out, func() { deadline.Stop(); status(0) }, 30*time.Second)
		}
		deadline.Stop()
		cancel()
		if timeline.last != last {
			attempt = 0
		}
	}
}
