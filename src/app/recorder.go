package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type recordTask struct {
	alarm     *time.Timer
	alerted   bool
	finished  chan struct{}
	mediaInfo chan string
	saved     bool // Read only after finished closes.
	cancel    context.CancelFunc
	storage   location
	ready     chan struct{}
	done      <-chan struct{}
	since     int64
}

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
	m.jobs[r.ID] = &recordTask{mediaInfo: make(chan string, 1), finished: make(chan struct{}), cancel: cancel, storage: loc, ready: make(chan struct{}), done: ctx.Done(), since: r.Since}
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
func (m *monitor) capturePart(ctx context.Context, r streamer, manual bool, p VideoPrefs, loc location, session *recordingSession) (retry bool) {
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
	started := func() {
		if good {
			return
		}
		good = true
		task := m.jobs[id]
		if !session.started {
			close(task.ready)
		}
		r.RecMedia = strings.TrimSpace(quality + " " + media)
		if s := m.find(id); s != nil && s.Since == r.Since {
			s.RecordedSince = r.Since
			s.RecordedStorage = loc
		}
		how := "开始自动录制"
		if manual {
			how = "开始手动录制"
		}
		if !session.started {
			session.started = true
			m.event(r, "start", how)
		}
	}
	defer func() {
		ended := time.Now()
		m.mu.Lock()
		defer m.mu.Unlock()
		aborted := ctx.Err() != nil
		task := m.jobs[id]
		session.failures++
		if file, err := os.Stat(dest); err == nil && file.Size() > 2048 {
			task.saved = true
			started()
			r.RecMedia = strings.TrimSpace(quality + " " + media)
			elapsed := max(1, int64(ended.Sub(began).Seconds()))
			c := clip{Storage: loc, ID: fileID, Name: r.Name, Title: r.Title, Art: r.Art, Platform: r.Platform, Start: began.UnixMilli(), Seconds: elapsed, Size: float64(file.Size()) / 1e9, Quality: quality, Media: media, Danmu: chat.saved, Comments: chat.count}
			if media == "" {
				go m.fillClip(fileID, loc)
			}
			m.data.Clips = append([]clip{c}, m.data.Clips...)
			if session.parts == 0 {
				session.first = began
			}
			session.last = ended
			session.size += file.Size()
			session.seconds += elapsed
			session.parts++
			session.media = r.RecMedia
		} else {
			os.Remove(dest)
			if chat.saved {
				os.Remove(xmlPath)
			}
			if good {
				reason = "直播流过短或编码无法封装"
			}
		}
		if low {
			m.event(r, "disk", "空间不足或存储盘离线，录制已结束")
			m.retry[id] = time.Now().Add(time.Hour)
		} else if !aborted {
			session.reason = reason
			retry = true
		}
		m.save()
	}()
	m.mu.Lock()
	reserve := m.data.Reserve
	m.mu.Unlock()
	if !loc.online() {
		low = true
		return
	}
	if free, _ := disk(loc.Path); free <= float64(reserve) {
		low = true
		return
	}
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
	if len(sources) == 0 {
		return
	}
	open := func(c context.Context, index int) io.ReadCloser {
		path := mediaURL(sources[index%len(sources)])
		if path == "" {
			return nil
		}
		req, err := http.NewRequestWithContext(c, "GET", path, nil)
		if err != nil {
			return nil
		}
		req.Header.Set("Referer", r.Link)
		req.Header.Set("User-Agent", danmuUA)

		requestCtx, cancel := context.WithCancel(c)
		timer := time.AfterFunc(10*time.Second, cancel)
		resp, err := client.Do(req.WithContext(requestCtx))
		timer.Stop()
		if err != nil {
			cancel()
			return nil
		}
		if resp.StatusCode != 200 {
			resp.Body.Close()
			cancel()
			return nil
		}
		return &streamBody{resp.Body, cancel}
	}
	for i := 0; i < min(3, len(sources)); i++ {
		if ctx.Err() != nil {
			return
		}
		body := open(feed, i)
		if body == nil {
			continue
		}
		if !loc.online() {
			body.Close()
			low = true
			return
		}
		cmd := exec.Command(bin, "-nostdin", "-loglevel", "error", "-protocol_whitelist", "pipe", "-f", "flv", "-i", "pipe:0", "-map", "0:v:0?", "-map", "0:a:0?", "-c", "copy", "-movflags", "+frag_keyframe+empty_moov+default_base_moof", "-frag_duration", "2000000", "-f", "mp4", "-n", dest)
		pipe, err := cmd.StdinPipe()
		if err != nil {
			body.Close()
			return
		}
		cmd.WaitDelay = time.Second
		if err := cmd.Start(); err != nil {
			body.Close()
			reason = "FFmpeg 无法启动"
			return
		}
		relayDone := make(chan struct{})
		go func() {
			defer close(relayDone)
			relayFLV(feed, pipe, body, func(c context.Context, n int) io.ReadCloser { return open(c, i+n) }, func(n int) {
				m.mu.Lock()
				defer m.mu.Unlock()
				if s := m.find(id); s != nil && s.Rec == r.Rec {
					m.reconnectStatus(s, n, "直播流中断")
				}
			})
		}()
		defer func() { disconnect(); <-relayDone }()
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
		stable := false
		var size int64
		probe := make(chan string, 1)
		attempt := int64(0)
		reason = "直播流中断"
		for {
			select {
			case <-done:
				body.Close()
				return
			case media = <-probe:
				if media != "" {
					m.mu.Lock()
					select {
					case m.jobs[id].mediaInfo <- media:
					default:
					}
					m.mu.Unlock()
				}
				continue
			case <-tick.C:
				if size > 2048 && media == "" && size > attempt {
					attempt = size + 2000000
					go func() { probe <- probeVideo(ctx, dest) }()
				}
				if f, err := os.Stat(dest); err == nil && f.Size() > size {
					last = time.Now()
					if !stable && time.Since(began) >= 5*time.Second && f.Size() > 2048 {
						stable = true
						session.held = true
						session.failures = 0
					}
					size = f.Size()
					if size > 2048 && !good {
						m.mu.Lock()
						started()
						m.save()
						m.mu.Unlock()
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
				if !low && time.Since(last) < 60*time.Second {
					continue
				}
			case <-ctx.Done():
			}
			disconnect()
			body.Close()
			select {
			case <-done:
			case <-time.After(3 * time.Second):
				cmd.Process.Kill()
				<-done
			}
			return
		}
	}
	return
}

func recordingSummary(start, end time.Time, seconds, size int64) string {
	zone := time.FixedZone("CST", 8*3600)
	const layout = "2006年1月2日15时04分05秒"
	amount := fmt.Sprintf("%.2f MB", float64(size)/1e6)
	if size >= 1e9 {
		amount = fmt.Sprintf("%.2f GB", float64(size)/1e9)
	} else if size < 1e6 {
		amount = fmt.Sprintf("%.2f KB", float64(size)/1e3)
	}
	return fmt.Sprintf("已保存录像，文件大小 %s\n录制时间：%s 至 %s\n录制时长：%d小时%02d分%02d秒", amount, start.In(zone).Format(layout), end.In(zone).Format(layout), seconds/3600, seconds/60%60, seconds%60)
}
