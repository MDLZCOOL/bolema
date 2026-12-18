package app

import (
	"bolema/src/internal/notify"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type streamer struct {
	Reconnecting    int      `json:"reconnecting"`
	RecordedSince   int64    `json:"recordedSince,omitempty"`
	RecordedStorage location `json:"recordedStorage"`
	Preferred       string   `json:"preferred"`
	RecMedia        string   `json:"recMedia"`
	RecBytes        int64    `json:"recBytes"`
	RecSeconds      int64    `json:"recSeconds"`
	Stopping        bool     `json:"stopping"`
	roomInfo
	Note    string `json:"note"`
	Monitor bool   `json:"monitor"`
	Notify  bool   `json:"notify"`
	Auto    bool   `json:"auto"`
	Danmu   *bool  `json:"danmu"`
	Rec     int64  `json:"rec"`
	Error   bool   `json:"error"`
	Reason  string `json:"reason"`
	Stopped bool   `json:"stopped"`
	Checked int64  `json:"checked"`
	Misses  int    `json:"misses"`
}
type entry struct {
	At   int64  `json:"at"`
	Name string `json:"name"`
	Kind string `json:"kind"`
	Text string `json:"text"`
}
type clip struct {
	Storage  location `json:"storage"`
	Media    string   `json:"media"`
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Title    string   `json:"title"`
	Art      string   `json:"art"`
	Platform string   `json:"platform"`
	Start    int64    `json:"start"`
	Seconds  int64    `json:"seconds"`
	Size     float64  `json:"size"`
	Quality  string   `json:"quality"`
	Danmu    bool     `json:"danmu"`
	Comments int      `json:"comments"`
}
type catalog struct {
	Storage location `json:"storage"`
	VideoPrefs
	Rooms    []*streamer `json:"streamers"`
	Logs     []entry     `json:"logs"`
	Clips    []clip      `json:"clips"`
	Interval int         `json:"interval"`
	Reserve  int         `json:"reserve"`
	Free     float64     `json:"free"`
	Total    float64     `json:"total"`
}
type monitor struct {
	mu       sync.Mutex
	svc      *service
	data     catalog
	dir      string
	jobs     map[string]*recordTask
	checking map[string]bool
	retry    map[string]time.Time
}

func newMonitor(s *service, dir string) (*monitor, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	m := &monitor{svc: s, dir: filepath.Join(dir, "recordings"), jobs: map[string]*recordTask{}, checking: map[string]bool{}, retry: map[string]time.Time{}}
	if err := os.MkdirAll(m.dir, 0700); err != nil {
		return nil, err
	}
	if _, err := s.db.db.Exec("CREATE TABLE IF NOT EXISTS catalog(id INTEGER PRIMARY KEY, state BLOB NOT NULL)"); err != nil {
		return nil, err
	}
	m.data = catalog{VideoPrefs: VideoPrefs{Quality: "最高可用", Codec: "H.264", Login: true, Fallback: true}, Rooms: []*streamer{}, Logs: []entry{}, Clips: []clip{}, Interval: 10, Reserve: 5}
	buf, err := json.Marshal(m.data)
	if err != nil {
		return nil, err
	}
	if _, err = s.db.db.Exec("INSERT OR IGNORE INTO catalog VALUES(1,?)", buf); err != nil {
		return nil, err
	}
	if err = s.db.db.QueryRow("SELECT state FROM catalog WHERE id=1").Scan(&buf); err != nil {
		return nil, err
	}
	if err = json.Unmarshal(buf, &m.data); err != nil {
		return nil, err
	}
	for _, r := range m.data.Rooms {
		if r.Danmu == nil {
			enabled := true
			r.Danmu = &enabled
		}
		if r.Platform != bili {
			r.Monitor = false
		}
		if r.Rec > 0 {
			m.addLog(r.Name, "异常", "服务重启，保留中断的录像文件")
			r.Rec = 0
		}
		r.Reconnecting = 0
		r.Stopping = false
		r.RecMedia = ""
		r.RecBytes, r.RecSeconds = 0, 0
		r.Checked = 0
	}
	return m, nil
}
func (m *monitor) save() error {
	b, err := json.Marshal(m.data)
	if err != nil {
		return err
	}
	_, err = m.svc.db.db.Exec("UPDATE catalog SET state=? WHERE id=1", b)
	return err
}
func (m *monitor) find(id string) *streamer {
	for _, r := range m.data.Rooms {
		if r.ID == id {
			return r
		}
	}
	return nil
}
func (m *monitor) addLog(name, kind, text string) {
	m.data.Logs = append([]entry{{time.Now().UnixMilli(), name, kind, text}}, m.data.Logs...)
	if len(m.data.Logs) > 500 {
		m.data.Logs = m.data.Logs[:500]
	}
}
func (r streamer) recordedThisSession() bool {
	return r.Since > 0 && (r.RecordedSince == r.Since || r.RecBytes > 2048)
}

func (m *monitor) event(r streamer, kind, msg string) {
	category := "直播"
	if kind == "start" || kind == "end" || kind == "recovered" {
		category = "录制"
	} else if kind == "disk" || kind == "recordError" {
		category = "异常"
	}
	m.addLog(r.Name, category, msg)
	task := m.jobs[r.ID]
	loc := m.target(m.data.Storage)
	if kind == "offline" && r.RecordedSince == r.Since {
		loc = m.target(r.RecordedStorage)
	}
	if task != nil {
		loc = task.storage
	}
	at := time.Now().In(time.FixedZone("CST", 8*3600))
	go func() {
		cfg, err := m.svc.db.read()
		if err != nil {
			return
		}
		ev := notify.Event{Quality: r.RecMedia, Kind: kind, Streamer: r.Name, Platform: r.Platform, Title: r.Title, Link: r.Link, NotifyLive: r.Notify, Detail: msg, At: at}
		if r.Since > 0 {
			ev.Started = time.UnixMilli(r.Since).In(at.Location())
		}
		if kind == "live" {
			ev.At = ev.Started
		}
		if !cfg.Policy.Enabled(ev) {
			return
		}
		if kind == "start" && task != nil && strings.Contains(cfg.Policy.RecordTemplate, "{画质信息}") {
			select {
			case media := <-task.mediaInfo:
				ev.Quality = strings.TrimSpace(ev.Quality + " · " + media)
			case <-task.done:
			case <-time.After(5 * time.Second):
			}
		}
		if kind == "offline" {
			ev.Recording = r.recordedThisSession()
			if task != nil && task.since == r.Since && task.finished != nil {
				select {
				case <-task.finished:
					ev.Recording = ev.Recording || task.saved
				case <-time.After(10 * time.Second):
				}
			}
		} else if task != nil && task.since == r.Since && kind == "live" && strings.Contains(cfg.Policy.Template, "{录制状态}") {
			select {
			case <-task.ready:
				ev.Recording = true
			case <-task.done:
			case <-time.After(10 * time.Second):
			}
		} else {
			ev.Recording = r.RecBytes > 2048 && !r.Stopping || kind == "start" || kind == "end"
		}
		if (kind == "live" && strings.Contains(cfg.Policy.Template, "{剩余内存}") || kind == "offline" || kind == "end") && loc.online() {
			if free, total := disk(loc.Path); total > 0 {
				ev.Space = fmt.Sprintf("%.1fGB/%.1fGB", free, total)
			}
		}
		results := m.svc.sender.Deliver(context.Background(), cfg.Policy, cfg.Channels, ev)
		if len(results) == 0 {
			return
		}
		m.mu.Lock()
		defer m.mu.Unlock()
		for _, result := range results {
			m.addLog(r.Name, "推送", result.ID+" · "+result.Text)
		}
		m.save()
	}()
}
func (m *monitor) update(r *streamer, info roomInfo, err error) {
	r.Checked = time.Now().UnixMilli()
	if err != nil {
		if !r.Error {
			m.addLog(r.Name, "异常", err.Error())
		}
		r.Error = true
		r.Reason = err.Error()
		return
	}
	if r.Error {
		m.addLog(r.Name, "管理", "检测恢复正常")
	}
	r.Error = false
	r.Reason = ""
	old := r.Since
	if old > 0 && info.Since == 0 {
		r.Misses++
		if r.Misses < 2 {
			return
		}
		m.event(*r, "offline", "已下播")
		m.stop(r)
		r.Stopped = false
	} else if old > 0 && info.Since > 0 {
		if (r.Platform == dy && (r.Session == "" || info.Session == "" || info.Session == r.Session)) || info.Since == old {
			info.Since = old
		} else {
			m.stop(r)
			r.Stopped = false
		}
	}
	r.Misses = 0
	r.roomInfo = info
	if info.Since > 0 && old != info.Since {
		r.Stopped = false
	}
	if r.Auto && r.Since > 0 && !r.Stopped && time.Now().After(m.retry[r.ID]) {
		m.start(r, false)
	}
	if info.Since > 0 && old != info.Since {
		m.event(*r, "live", "开始直播")
	}
}
func (m *monitor) poll(target *streamer, old roomInfo) {
	ctx, cancel := context.WithTimeout(context.Background(), 22*time.Second)
	defer cancel()
	info, err := m.svc.resolve(ctx, old.Link, old)
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.checking, old.ID)
	if m.find(old.ID) != target || !target.Monitor {
		return
	}
	m.update(target, info, err)
	m.save()
}
func (m *monitor) loop() {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for now := range tick.C {
		m.mu.Lock()
		for _, r := range m.data.Rooms {
			if len(m.checking) >= 3 {
				break
			}
			if !r.Monitor || m.checking[r.ID] || now.UnixMilli()-r.Checked < int64(m.data.Interval)*1000 {
				continue
			}
			m.checking[r.ID] = true
			go m.poll(r, r.roomInfo)
		}
		m.mu.Unlock()
	}
}

type op struct {
	Path, Mount string
	Video       *VideoPrefs
	Preferred   string
	Rec         int64  `json:"rec"`
	Since       int64  `json:"since"`
	Op          string `json:"op"`
	ID          string `json:"id"`
	Link        string `json:"link"`
	Note        string `json:"note"`
	Monitor     bool   `json:"monitor"`
	Notify      bool   `json:"notify"`
	Auto        bool   `json:"auto"`
	Danmu       *bool  `json:"danmu"`
	Interval    int    `json:"interval"`
	Reserve     int    `json:"reserve"`
}

func (m *monitor) action(ctx context.Context, q op) error {
	if q.Op == "storage" {
		m.mu.Lock()
		reserve := m.data.Reserve
		m.mu.Unlock()
		loc, e := prepareLocation(q.Path, q.Mount, reserve)
		if e != nil {
			return e
		}
		m.mu.Lock()
		defer m.mu.Unlock()
		old := m.data.Storage
		m.data.Storage = loc
		if m.save() != nil {
			m.data.Storage = old
			return errors.New("目录保存失败")
		}
		return nil
	}
	var info roomInfo
	if q.Op == "add" {
		var err error
		info, err = m.svc.resolve(ctx, q.Link, roomInfo{})
		if err != nil {
			return err
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if (q.Preferred != "" && !validQuality(q.Preferred)) || len(q.Note) > 512 {
		return invalid
	}
	switch q.Op {
	case "read":
		return nil
	case "video":
		if q.Video == nil || !validQuality(q.Video.Quality) || (q.Video.Codec != "H.264" && q.Video.Codec != "H.265") {
			return invalid
		}
		m.data.VideoPrefs = *q.Video
	case "options":
		if q.Interval < 5 || q.Interval > 86400 || q.Reserve < 1 || q.Reserve > 100000 {
			return invalid
		}
		m.data.Interval = q.Interval
		m.data.Reserve = q.Reserve
	case "add":
		if m.find(info.ID) != nil {
			return errors.New("该直播间已在列表中")
		}
		r := &streamer{roomInfo: info, Preferred: q.Preferred, Note: strings.TrimSpace(q.Note), Monitor: q.Monitor, Notify: q.Notify, Auto: q.Auto, Checked: time.Now().UnixMilli()}
		r.Danmu = q.Danmu
		if r.Danmu == nil {
			enabled := true
			r.Danmu = &enabled
		}
		m.data.Rooms = append([]*streamer{r}, m.data.Rooms...)
		m.addLog(r.Name, "管理", "已添加主播")
		if r.Auto && r.Monitor && r.Since > 0 {
			m.start(r, false)
		}
	case "delete":
		found := false
		for i, c := range m.data.Clips {
			if c.ID == q.ID {
				loc := m.target(c.Storage)
				if !loc.online() {
					return errors.New("录像所在存储盘离线")
				}
				if err := os.Remove(filepath.Join(loc.Path, c.ID+".mp4")); err != nil && !os.IsNotExist(err) {
					return errors.New("文件删除失败")
				}
				if c.Danmu {
					if err := os.Remove(filepath.Join(loc.Path, c.ID+".xml")); err != nil && !os.IsNotExist(err) {
						return errors.New("弹幕文件删除失败")
					}
				}
				m.data.Clips = append(m.data.Clips[:i], m.data.Clips[i+1:]...)
				found = true
				break
			}
		}
		if !found {
			return invalid
		}
	default:
		r := m.find(q.ID)
		if r == nil {
			return errors.New("该主播已移除，请刷新页面")
		}
		switch q.Op {
		case "remove":
			m.stop(r)
			m.addLog(r.Name, "管理", "已移除主播")
			for i, x := range m.data.Rooms {
				if x == r {
					m.data.Rooms = append(m.data.Rooms[:i], m.data.Rooms[i+1:]...)
					break
				}
			}
		case "edit":
			r.Preferred = q.Preferred
			r.Note = strings.TrimSpace(q.Note)
		case "retry":
			r.Checked = 0
		case "danmu":
			if r.Rec != 0 {
				return errors.New("录制结束后可修改弹幕设置")
			}
			enabled := r.Danmu != nil && !*r.Danmu
			r.Danmu = &enabled
		case "monitor":
			if r.Platform != bili {
				return errors.New("当前仅支持哔哩哔哩")
			}
			r.Monitor = !r.Monitor
			if r.Monitor {
				r.Checked = 0
				m.addLog(r.Name, "管理", "恢复监控")
			} else {
				m.stop(r)
				m.addLog(r.Name, "管理", "暂停监控")
			}
		case "notify":
			r.Notify = !r.Notify
		case "auto":
			r.Auto = !r.Auto
			if r.Auto {
				r.Stopped = false
				r.Checked = 0
			}
		case "stop":
			if q.Rec <= 0 || q.Since <= 0 {
				return invalid
			}
			// Stale requests cannot cancel a new job, even in the same live session.
			if r.Since != q.Since || (r.Rec != 0 && r.Rec != q.Rec) {
				return nil
			}
			r.Stopped = true
			m.stop(r)
		case "record":
			// Legacy clients may stop an active job but must not toggle it back on.
			if r.Rec == 0 {
				return errors.New("请刷新页面后使用新版录制按钮")
			}
			r.Stopped = true
			m.stop(r)
		case "start":
			if q.Since != r.Since || !r.Monitor || r.Since == 0 {
				return errors.New("直播状态已变化，请刷新")
			}
			if r.Stopping {
				return errors.New("上一段录像正在保存")
			}
			if r.Rec > 0 || m.jobs[r.ID] != nil {
				return nil
			}
			r.Stopped = false
			m.start(r, true)
		default:
			return invalid
		}
	}
	if err := m.save(); err != nil {
		return errors.New("无法保存设置，请检查磁盘")
	}
	return nil
}
func (m *monitor) api(w http.ResponseWriter, r *http.Request) {
	var q op
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	d.DisallowUnknownFields()
	if d.Decode(&q) != nil {
		http.Error(w, "请求无效", 400)
		return
	}
	if err := m.action(r.Context(), q); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	vs := volumes()
	m.mu.Lock()
	loc := m.data.Storage
	m.mu.Unlock()
	if loc.Path == "" {
		loc.Path = m.dir
		loc.Mount = volumeFor(m.dir, vs)
	}
	online := loc.online()
	var free, total float64
	if online {
		free, total = disk(loc.Path)
	}
	m.mu.Lock()
	snapshot := m.data
	snapshot.Storage = loc
	snapshot.Free = free
	snapshot.Total = total
	b, _ := json.Marshal(struct {
		catalog
		Volumes     []volume `json:"volumes"`
		DefaultPath string   `json:"defaultPath"`
		Online      bool     `json:"online"`
	}{snapshot, vs, m.dir, online})
	m.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	w.Write(b)
}
func (m *monitor) media(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/media/")
	xml := strings.HasSuffix(id, ".xml")
	if xml {
		id = strings.TrimSuffix(id, ".xml")
	}
	m.mu.Lock()
	var source location
	found := false
	for _, c := range m.data.Clips {
		if id == c.ID && (!xml || c.Danmu) {
			source = c.Storage
			found = true
			break
		}
	}
	m.mu.Unlock()
	loc := m.target(source)
	if !found || !loc.online() {
		http.NotFound(w, r)
		return
	}
	if xml {
		w.Header().Set("Content-Type", "application/xml; charset=utf-8")
		w.Header().Set("Content-Disposition", "attachment")
		http.ServeFile(w, r, filepath.Join(loc.Path, id+".xml"))
		return
	}
	w.Header().Set("Content-Type", "video/mp4")
	http.ServeFile(w, r, filepath.Join(loc.Path, id+".mp4"))
}
