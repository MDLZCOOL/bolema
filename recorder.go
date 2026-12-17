package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type recordTask struct{ cancel context.CancelFunc }

func (m *monitor) stop(r *streamer) {
	if t := m.jobs[r.ID]; t != nil {
		r.Stopping = true
		t.cancel()
	}
}
func (m *monitor) start(r *streamer, manual bool) {
	if m.jobs[r.ID] != nil || !r.Monitor || r.Since == 0 {
		return
	}
	loc := m.target(m.data.Storage)
	if !loc.online() {
		m.event(*r, "disk", "录像存储盘离线，请检查挂载")
		m.retry[r.ID] = time.Now().Add(time.Minute)
		return
	}
	if free, _ := disk(loc.Path); free <= float64(m.data.Reserve) {
		m.event(*r, "disk", "剩余空间不足，未开始录制")
		m.retry[r.ID] = time.Now().Add(time.Hour)
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.jobs[r.ID] = &recordTask{cancel}
	r.Stopping = false
	r.RecBytes, r.RecSeconds = 0, 0
	r.Rec = time.Now().UnixMilli()
	r.RecMedia = ""
	go m.capture(ctx, *r, manual, m.data.VideoPrefs, loc)
}
func mediaURL(raw string) string {
	u, e := url.Parse(raw)
	if e != nil || u.User != nil || u.Port() != "" || (u.Scheme != "https" && u.Scheme != "http") {
		return ""
	}
	for _, d := range []string{".bilivideo.com", ".bilivideo.cn", ".bilibili.com"} {
		if strings.HasSuffix(u.Hostname(), d) {
			u.Scheme = "https"
			return u.String()
		}
	}
	return ""
}
func (m *monitor) capture(ctx context.Context, r streamer, manual bool, p VideoPrefs, loc location) {
	quality, media := "", ""
	id := r.ID
	token := make([]byte, 12)
	rand.Read(token)
	fileID := hex.EncodeToString(token)
	dest := filepath.Join(loc.Path, fileID+".mp4")
	var chat chatResult
	xmlPath := filepath.Join(loc.Path, fileID+".xml")
	good, low := false, false
	began := time.Now()
	reason := "无法取得可用直播流"
	defer func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		aborted := ctx.Err() != nil
		m.jobs[id].cancel()
		delete(m.jobs, id)
		if file, err := os.Stat(dest); err == nil && file.Size() > 2048 {
			elapsed := max(1, int64(time.Since(began).Seconds()))
			c := clip{Storage: loc, ID: fileID, Name: r.Name, Title: r.Title, Art: r.Art, Platform: r.Platform, Start: began.UnixMilli(), Seconds: elapsed, Size: float64(file.Size()) / 1e9, Quality: quality, Media: media, Danmu: chat.saved, Comments: chat.count}
			if media == "" {
				go m.fillClip(fileID, loc)
			}
			m.data.Clips = append([]clip{c}, m.data.Clips...)
			m.event(r, "end", fmt.Sprintf("已保存录像 · %d 秒", elapsed))
		} else {
			os.Remove(dest)
			if chat.saved {
				os.Remove(xmlPath)
			}
			if good {
				reason = "直播流过短或编码无法封装"
			}
		}
		if s := m.find(id); s != nil {
			s.RecMedia = ""
			s.Rec = 0
			s.RecBytes, s.RecSeconds = 0, 0
			s.Stopping = false
			if low {
				m.event(r, "disk", "空间不足，录制已结束")
				m.retry[id] = time.Now().Add(time.Hour)
			} else if !aborted {
				if s.Auto {
					s.Checked = 0
					m.retry[id] = time.Now().Add(15 * time.Second)
				}
				m.event(r, "recordError", reason)
			}
		}
		m.save()
	}()
	exe, err := os.Executable()
	if err != nil {
		return
	}
	bin := filepath.Join(filepath.Dir(exe), "ffmpeg")
	if _, err := os.Stat(bin); err != nil {
		bin, err = exec.LookPath("ffmpeg")
		if err != nil {
			reason = "未安装 FFmpeg"
			return
		}
	}
	if r.Preferred != "" {
		p.Quality = r.Preferred
	}
	quality, sources, err := m.svc.selectStream(ctx, strings.TrimPrefix(r.ID, "bili-"), p)
	if err != nil {
		reason = err.Error()
		return
	}
	transport := m.svc.sender.Client.Transport.(*http.Transport).Clone()
	transport.ResponseHeaderTimeout = 8 * time.Second
	defer transport.CloseIdleConnections()
	client := http.Client{Transport: transport, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) > 3 || req.URL.Scheme != "https" || mediaURL(req.URL.String()) == "" {
			return http.ErrUseLastResponse
		}
		return nil
	}}
	feed, disconnect := context.WithCancel(ctx)
	defer disconnect()
	for i, raw := range sources {
		if ctx.Err() != nil || i >= 3 {
			return
		}
		path := mediaURL(raw)
		if path == "" {
			continue
		}
		req, _ := http.NewRequestWithContext(feed, "GET", path, nil)
		req.Header.Set("Referer", r.Link)
		req.Header.Set("User-Agent", danmuUA)
		resp, err := client.Do(req)
		if err != nil {
			continue
		}
		if resp.StatusCode != 200 {
			resp.Body.Close()
			continue
		}
		if !loc.online() {
			resp.Body.Close()
			reason = "录像存储盘离线"
			return
		}
		cmd := exec.Command(bin, "-nostdin", "-loglevel", "error", "-protocol_whitelist", "pipe", "-f", "flv", "-i", "pipe:0", "-map", "0:v:0?", "-map", "0:a:0?", "-c", "copy", "-movflags", "+frag_keyframe+empty_moov+default_base_moof", "-frag_duration", "2000000", "-f", "mp4", "-n", dest)
		cmd.Stdin = &flvReader{src: resp.Body}
		cmd.WaitDelay = time.Second
		if err := cmd.Start(); err != nil {
			resp.Body.Close()
			reason = "FFmpeg 无法启动"
			return
		}
		began = time.Now()
		if r.Platform == bili && r.Danmu != nil && *r.Danmu {
			chatCtx, stopChat := context.WithCancel(ctx)
			result := make(chan chatResult, 1)
			go func() { result <- m.captureChat(chatCtx, r, xmlPath, began) }()
			defer func() { stopChat(); chat = <-result }()
		}
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		last := began
		var size int64
		probe := make(chan string, 1)
		attempt := int64(0)
		reason = "直播流中断"
		for {
			select {
			case <-done:
				resp.Body.Close()
				return
			case media = <-probe:
				continue
			case <-tick.C:
				if size > 2048 && media == "" && size > attempt {
					attempt = size + 2000000
					go func() { probe <- probeVideo(ctx, dest) }()
				}
				if f, err := os.Stat(dest); err == nil && f.Size() > size {
					last = time.Now()
					size = f.Size()
					if size > 2048 && !good {
						m.mu.Lock()
						how := "开始自动录制"
						if manual {
							how = "开始手动录制"
						}
						m.event(r, "start", how)
						m.save()
						m.mu.Unlock()
						good = true
					}
				}
				m.mu.Lock()
				reserve := m.data.Reserve
				if s := m.find(id); s != nil && s.Rec == r.Rec {
					s.RecSeconds = int64(time.Since(began) / time.Second)
					s.RecBytes = size
					s.RecMedia = strings.TrimSpace(quality + " " + media)
				}
				m.mu.Unlock()
				free, _ := disk(loc.Path)
				low = (loc.Identity != "" && filesystemID(loc.Path) != loc.Identity) || free < float64(reserve)
				if !low && time.Since(last) < 30*time.Second {
					continue
				}
			case <-ctx.Done():
			}
			disconnect()
			resp.Body.Close()
			select {
			case <-done:
			case <-time.After(3 * time.Second):
				cmd.Process.Kill()
				<-done
			}
			return
		}
	}
}
