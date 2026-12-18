// Package notify routes one event to independently configured delivery channels.
package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

type Channel struct {
	Enabled bool
	Secret  string
	Chat    string
}

func DefaultPolicy() Policy {
	const record = "主播：{主播}\n平台：{平台}\n画质：{画质信息}\n详情：{详情}\n标题：{标题}\n链接：{链接}"
	return Policy{Live: true, Offline: true, Record: true, End: true, Warning: true,
		Template:        "主播：{主播}\n平台：{平台}\n开播时间：{开播时间}\n标题：{标题}\n链接：{链接}",
		OfflineTemplate: "主播：{主播}\n平台：{平台}\n开播时间：{开播时间}\n下播时间：{下播时间}\n共播了：{直播时长}\n标题：{标题}\n链接：{链接}",
		RecordTemplate:  record, EndTemplate: record,
		WarningTemplate: "{事件}\n主播：{主播}\n平台：{平台}\n标题：{标题}\n链接：{链接}\n{详情}",
	}
}

// UpgradeSavedTemplates only replaces exact defaults shipped with v0.0.1.
func (p *Policy) UpgradeSavedTemplates() {
	d := DefaultPolicy()
	if p.Template == "{主播} 在 {平台} 开播了\n开播时间：{开播时间}\n标题：{标题}\n链接：{链接}" {
		p.Template = d.Template
	}
	if p.OfflineTemplate == "{主播} 在 {平台} 下播了\n开播时间：{开播时间}\n下播时间：{下播时间}\n共播了：{直播时长}\n标题：{标题}\n链接：{链接}\n录制状态：{录制状态}\n剩余内存：{剩余内存}" {
		p.OfflineTemplate = d.OfflineTemplate
	}
	if p.RecordTemplate == "{平台} {主播} {事件}\n画质：{画质信息}\n详情：{详情}\n标题：{标题}\n链接：{链接}" {
		p.RecordTemplate = d.RecordTemplate
	}
	if p.EndTemplate == "{平台} {主播} {事件}\n画质：{画质信息}\n详情：{详情}\n标题：{标题}\n链接：{链接}" {
		p.EndTemplate = d.EndTemplate
	}
	if p.WarningTemplate == "{事件}\n{平台} {主播}\n标题：{标题}\n链接：{链接}\n{详情}" {
		p.WarningTemplate = d.WarningTemplate
	}
}

type Policy struct {
	End         bool   `json:"endNotice"`
	EndTemplate string `json:"endTemplate"`

	Live            bool   `json:"live"`
	OfflineTemplate string `json:"offlineTemplate"`
	RecordTemplate  string `json:"recordTemplate"`
	WarningTemplate string `json:"warningTemplate"`
	Offline         bool   `json:"offline"`
	Record          bool   `json:"recordNotice"`
	Warning         bool   `json:"warning"`
	Template        string `json:"template"`
}

// Upgrade only the built-in templates from before the recording switches split.
func (p *Policy) UnmarshalJSON(data []byte) error {
	type plain Policy
	aux := struct {
		*plain
		End *bool `json:"endNotice"`
	}{plain: (*plain)(p)}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	if aux.End != nil {
		p.End = *aux.End
		return nil
	}
	d := DefaultPolicy()
	if p.Template == "{主播} 在 {平台} 开播了\n开播时间：{开播时间}\n标题：{标题}\n链接：{链接}\n录制状态：{录制状态}\n剩余内存：{剩余内存}" || p.Template == "{主播} 在{平台}开播了！\n{标题}\n{链接}" {
		p.Template = d.Template
	}
	if p.OfflineTemplate == "{主播} 在 {平台} 下播了\n开播时间：{开播时间}\n下播时间：{下播时间}\n标题：{标题}\n链接：{链接}\n录制状态：{录制状态}\n剩余内存：{剩余内存}" {
		p.OfflineTemplate = d.OfflineTemplate
	}
	if p.WarningTemplate == "{事件}\n{平台} {主播}\n{详情}" {
		p.WarningTemplate = d.WarningTemplate
	}
	if p.RecordTemplate == "{主播} · {事件}\n{详情}\n{链接}" {
		p.RecordTemplate = d.RecordTemplate
	}
	p.End = p.Record
	p.EndTemplate = p.RecordTemplate
	return nil
}

type Event struct {
	Quality string

	Started                                       time.Time
	Recording                                     bool
	Space                                         string
	Kind, Streamer, Platform, Title, Link, Detail string
	NotifyLive                                    bool
	At                                            time.Time
}
type Message struct{ Title, Body string }
type Result struct {
	ID   string `json:"id"`
	OK   bool   `json:"ok"`
	Text string `json:"text"`
}

var labels = map[string]string{
	"live": "开播提醒", "offline": "下播提醒", "start": "录制开始", "end": "录制结束",
	"recovered": "录制恢复", "recordError": "录制异常", "disk": "磁盘空间不足", "expired": "平台登录已失效",
}

func (p Policy) Enabled(e Event) bool {
	switch e.Kind {
	case "live":
		return p.Live && e.NotifyLive
	case "offline":
		return p.Offline && e.NotifyLive
	case "start":
		return p.Record
	case "end":
		return p.End
	case "disk", "recordError", "expired", "recovered":
		return p.Warning
	default:
		return false
	}
}

func (p Policy) Render(e Event) (Message, bool) {
	if !p.Enabled(e) {
		return Message{}, false
	}
	label := labels[e.Kind]
	body := strings.TrimSpace(strings.Join([]string{e.Platform, e.Streamer, e.Title, e.Detail, e.Link}, "\n"))
	tmpl := p.WarningTemplate
	switch e.Kind {
	case "live":
		tmpl = p.Template
	case "offline":
		tmpl = p.OfflineTemplate
	case "start":
		tmpl = p.RecordTemplate
	case "end":
		tmpl = p.EndTemplate
	}
	if tmpl != "" {
		if e.At.IsZero() {
			e.At = time.Now()
		}
		if e.Started.IsZero() {
			e.Started = e.At
		}
		const format = "2006年1月2日15时04分05秒"
		recording := "未录制"
		if e.Recording {
			recording = "录制中"
			if e.Kind == "offline" || e.Kind == "end" {
				recording = "已录制结束"
			}
		}
		if e.Space == "" {
			e.Space = "不可用"
		}
		mins := max(0, int(e.At.Sub(e.Started)/time.Minute))
		if e.Quality == "" {
			e.Quality = "未知"
		}
		if e.Kind == "end" && !strings.Contains(tmpl, "{剩余内存}") {
			e.Detail += "\n剩余内存：" + e.Space
		}
		body = strings.NewReplacer("{直播时长}", fmt.Sprintf("%d小时%02d分钟", mins/60, mins%60), "{画质信息}", e.Quality, "{主播}", e.Streamer, "{平台}", e.Platform, "{标题}", e.Title, "{链接}", e.Link, "{时间}", e.At.Format("2006-01-02 15:04:05"), "{开播时间}", e.Started.Format(format), "{下播时间}", e.At.Format(format), "{录制状态}", recording, "{剩余内存}", e.Space, "{事件}", label, "{详情}", e.Detail).Replace(tmpl)
	}
	body = strings.NewReplacer(" · ", "，", "·", "，").Replace(body)
	return Message{Title: "「播了吗」", Body: "===" + label + "===\n" + body}, true
}

type adapter struct {
	valid    func(Channel) bool
	request  func(Channel, Message) (string, any)
	accepted func(ack) bool
}
type ack struct {
	Code  *int `json:"code"`
	OK    bool `json:"ok"`
	Errno *int `json:"errno"`
}

func (a ack) is(n int) bool { return a.Code != nil && *a.Code == n }

var key = regexp.MustCompile(`^[A-Za-z0-9_-]{5,256}$`)
var tg = regexp.MustCompile(`^[0-9]+:[A-Za-z0-9_-]{10,180}$`)
var chat = regexp.MustCompile(`^(-?[0-9]{1,24}|@[A-Za-z0-9_]{4,64})$`)

func simple(c Channel) bool { return key.MatchString(c.Secret) }

var adapters = map[string]adapter{
	"serverchan": {
		func(c Channel) bool { return simple(c) && strings.HasPrefix(c.Secret, "SCT") },
		func(c Channel, m Message) (string, any) {
			return "https://sctapi.ftqq.com/" + c.Secret + ".send", url.Values{"title": {m.Title}, "desp": {m.Body}}
		},
		func(a ack) bool { return a.is(0) || a.Code == nil && a.Errno != nil && *a.Errno == 0 },
	},
	"bottalk": {
		simple,
		func(c Channel, m Message) (string, any) {
			return "https://bot-talk.com/" + c.Secret + ".send", url.Values{"title": {m.Title}, "desp": {m.Body}, "channel": {"default"}}
		},
		func(a ack) bool { return a.is(0) },
	},
	"pushplus": {
		simple,
		func(c Channel, m Message) (string, any) {
			return "https://www.pushplus.plus/send", map[string]string{"token": c.Secret, "title": m.Title, "content": m.Body, "template": "txt"}
		},
		func(a ack) bool { return a.is(200) },
	},
	"bark": {
		simple,
		func(c Channel, m Message) (string, any) {
			return "https://api.day.app/push", map[string]string{"device_key": c.Secret, "title": m.Title, "body": m.Body, "group": "播了吗"}
		},
		func(a ack) bool { return a.is(200) },
	},
	"telegram": {
		func(c Channel) bool { return tg.MatchString(c.Secret) && chat.MatchString(c.Chat) },
		func(c Channel, m Message) (string, any) {
			return "https://api.telegram.org/bot" + c.Secret + "/sendMessage", map[string]string{"chat_id": c.Chat, "text": m.Title + "\n" + m.Body}
		},
		func(a ack) bool { return a.OK },
	},
	"webhook": {
		func(c Channel) bool {
			u, err := url.Parse(c.Secret)
			return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && u.Fragment == "" && (u.Port() == "" || u.Port() == "443")
		},
		func(c Channel, m Message) (string, any) {
			return c.Secret, map[string]string{"title": m.Title, "content": m.Body}
		},
		nil,
	},
}

func Valid(id string, c Channel) bool {
	a, ok := adapters[id]
	return ok && len(c.Secret) <= 2048 && a.valid(c)
}
func IDs() []string {
	return []string{"serverchan", "bottalk", "pushplus", "bark", "telegram", "webhook"}
}

type Sender struct{ Client *http.Client }

func (s Sender) send(ctx context.Context, id string, c Channel, m Message) Result {
	r := Result{ID: id, Text: "请检查渠道配置"}
	if !Valid(id, c) {
		return r
	}
	a := adapters[id]
	endpoint, data := a.request(c, m)
	var body []byte
	contentType := "application/json"
	if v, ok := data.(url.Values); ok {
		contentType = "application/x-www-form-urlencoded"
		body = []byte(v.Encode())
	} else {
		body, _ = json.Marshal(data)
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "POST", endpoint, bytes.NewReader(body))
	if err != nil {
		return r
	}
	req.Header.Set("Content-Type", contentType)
	resp, err := s.Client.Do(req)
	if err != nil {
		r.Text = "连接失败，请检查网络和渠道地址"
		if errors.Is(err, context.DeadlineExceeded) {
			r.Text = "渠道响应超时"
		}
		return r
	}
	defer resp.Body.Close()
	r.Text = "渠道未确认接收，请检查密钥及接收账号"
	if a.accepted != nil {
		var out ack
		if json.NewDecoder(io.LimitReader(resp.Body, 65536)).Decode(&out) != nil || !a.accepted(out) {
			if id == "bottalk" && out.Code != nil {
				switch *out.Code {
				case 40001:
					r.Text = "40001 · SendKey 无效，请检查微信通道密钥"
				case 40002:
					r.Text = "40002 · 请在 BotTalk 绑定并激活微信通道"
				case 40003:
					r.Text = "40003 · 标题和消息内容不能同时为空"
				case 42901:
					r.Text = "42901 · 推送频率超限，请稍后重试"
				case 50001:
					r.Text = "50001 · 微信推送失败，请回复机器人一条消息，仍无效时在 BotTalk 重新扫码"
				}
			}
			return r
		}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return r
	}
	r.OK = true
	r.Text = "渠道已接受请求"
	return r
}

// Test is deliberately separate from the event path. It never accepts arbitrary message content.
func (s Sender) Test(ctx context.Context, id string, c Channel) Result {
	return s.send(ctx, id, c, Message{"「播了吗」", "===测试通知===\n你已完成推送渠道配置。此消息由手动测试触发。"})
}

// Deliver is called once per confirmed transition, never on polling or simulated events.
func (s Sender) Deliver(ctx context.Context, p Policy, channels map[string]Channel, event Event) []Result {
	msg, ok := p.Render(event)
	if !ok {
		return nil
	}
	var ids []string
	for _, id := range IDs() {
		if channels[id].Enabled {
			ids = append(ids, id)
		}
	}
	results := make([]Result, len(ids))
	var wg sync.WaitGroup
	for i, id := range ids {
		wg.Add(1)
		go func() { defer wg.Done(); results[i] = s.send(ctx, id, channels[id], msg) }()
	}
	wg.Wait()
	return results
}
