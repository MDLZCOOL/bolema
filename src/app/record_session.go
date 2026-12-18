package app

import (
	"context"
	"fmt"
	"time"
)

type recordingSession struct {
	started, held   bool
	first, last     time.Time
	size, seconds   int64
	parts, failures int
	media, reason   string
}

// Called with m.mu held. A short transport outage and any subsequent
// fresh-URL retries share one alert timer until media flows again.
func (m *monitor) reconnectStatus(s *streamer, n int, reason string) {
	task := m.jobs[s.ID]
	if task == nil || s.Stopping {
		return
	}
	s.Reconnecting = n
	if n == 0 {
		if task.alarm != nil {
			task.alarm.Stop()
			task.alarm = nil
		}
		if task.alerted {
			m.event(*s, "recovered", "直播流已恢复，继续录制")
			task.alerted = false
		}
		return
	}
	if task.alarm != nil {
		return
	}
	id := s.ID
	var timer *time.Timer
	timer = time.AfterFunc(2*time.Minute, func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		current := m.find(id)
		if m.jobs[id] != task || current == nil || task.alarm != timer || current.Stopping {
			return
		}
		task.alerted = true
		m.event(*current, "recordError", reason+"，仍在尝试重连")
		m.save()
	})
	task.alarm = timer
}

func (m *monitor) capture(ctx context.Context, r streamer, manual bool, p VideoPrefs, loc location) {
	var session recordingSession
	id := r.ID
	for ctx.Err() == nil {
		if !m.capturePart(ctx, r, manual, p, loc, &session) || ctx.Err() != nil {
			break
		}
		m.mu.Lock()
		s := m.find(id)
		if s == nil || s.Since != r.Since || !s.Monitor || s.Stopping || ctx.Err() != nil {
			m.mu.Unlock()
			break
		}
		m.reconnectStatus(s, max(1, session.failures), session.reason)
		s.RecBytes, s.RecSeconds = 0, 0
		m.mu.Unlock()
		if !waitRetry(ctx, retryDelay(session.failures, session.held)) {
			break
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	task := m.jobs[id]
	if task.alarm != nil {
		task.alarm.Stop()
	}
	task.cancel()
	defer delete(m.jobs, id)
	defer close(task.finished)
	if session.parts > 0 {
		r.RecMedia = session.media
		summary := recordingSummary(session.first, session.last, session.seconds, session.size)
		if session.parts > 1 {
			summary = fmt.Sprintf("共 %d 段，", session.parts) + summary
		}
		m.event(r, "end", summary)
	}
	if s := m.find(id); s != nil && s.Rec == r.Rec {
		s.RecMedia = ""
		s.Rec, s.RecBytes, s.RecSeconds = 0, 0, 0
		s.Reconnecting = 0
		s.Stopping = false
	}
	m.save()
}
