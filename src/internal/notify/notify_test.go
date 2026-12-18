package notify

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestBotTalk(t *testing.T) {
	reply := `{"code":0}`
	status := 200
	s := Sender{&http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		if r.Method != "POST" || r.URL.String() != "https://bot-talk.com/ExampleKey.send" || r.PostFormValue("channel") != "default" || r.PostFormValue("title") == "" || r.PostFormValue("desp") == "" {
			t.Error("unexpected BotTalk request")
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(reply))}, nil
	})}}
	c := Channel{Enabled: true, Secret: "ExampleKey"}
	send := func() Result { return s.Test(context.Background(), "bottalk", c) }
	if !send().OK {
		t.Fatal("success rejected")
	}
	reply = `{"code":50001}`
	if v := send(); v.OK || !strings.Contains(v.Text, "回复机器人") {
		t.Fatal(v)
	}
	status = 429
	reply = `{"code":42901}`
	if v := send(); v.OK || !strings.Contains(v.Text, "42901") {
		t.Fatal(v)
	}
}
func TestDispatch(t *testing.T) {
	var mu sync.Mutex
	seen := map[string]bool{}
	s := Sender{&http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		mu.Lock()
		defer mu.Unlock()
		if r.Method != "POST" || r.URL.Scheme != "https" || seen[r.URL.Host] {
			t.Error("unexpected request")
		}
		seen[r.URL.Host] = true
		body, err := io.ReadAll(r.Body)
		if err != nil || len(body) == 0 {
			t.Error("missing payload")
		}
		reply, exists := map[string]string{"sctapi.ftqq.com": `{"code":0}`, "www.pushplus.plus": `{"code":401}`, "api.day.app": `{"code":200}`, "api.telegram.org": `{"ok":true}`, "example.org": ""}[r.URL.Host]
		if !exists {
			t.Error("bad endpoint")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(reply))}, nil
	})}}
	channels := map[string]Channel{
		"serverchan": {true, "SCTsecret", ""}, "telegram": {true, "123:abcdefghijkl", "-445566"},
		"bark": {true, "tester", ""}, "pushplus": {true, "pushSecret", ""}, "webhook": {true, "https://example.org/hook", ""},
	}
	p := Policy{Live: true, Template: "{主播} 在{平台}开播 {标题}"}
	e := Event{Kind: "live", Streamer: "主播", Platform: "B站", Title: "{主播}"}
	if len(s.Deliver(context.Background(), p, channels, e)) != 0 || len(seen) > 0 {
		t.Fatal("ignored toggle")
	}
	e.NotifyLive = true
	if m, _ := p.Render(e); m.Body != "===开播提醒===\n主播 在B站开播 {主播}" {
		t.Fatal("recursive expansion")
	}
	res := s.Deliver(context.Background(), p, channels, e)
	if len(res) != 5 || len(seen) != 5 {
		t.Fatal(res)
	}
	for _, r := range res {
		if r.OK == (r.ID == "pushplus") {
			t.Fatal(r)
		}
	}
	for _, kind := range []string{"offline", "start", "end", "expired", "disk", "recordError", "unknown"} {
		if _, ok := p.Render(Event{Kind: kind}); ok {
			t.Error(kind)
		}
	}
	if Valid("webhook", Channel{Secret: "http://example.org"}) || Valid("serverchan", Channel{Secret: "SCTwrong/key"}) {
		t.Fatal("accepted invalid configuration")
	}
}

func TestEventTemplates(t *testing.T) {
	p := DefaultPolicy()
	start := time.Date(2026, 12, 18, 9, 2, 3, 0, time.FixedZone("CST", 8*3600))
	e := Event{Kind: "live", NotifyLive: true, Streamer: "小明", Platform: "哔哩哔哩", Title: "早餐", Link: "https://example.org", At: start, Started: start, Recording: true, Space: "10.5GB/32.0GB"}
	msg, ok := p.Render(e)
	if !ok || msg.Title != "「播了吗」" || msg.Body != "===开播提醒===\n主播：小明\n平台：哔哩哔哩\n开播时间：2026年12月18日09时02分03秒\n标题：早餐\n链接：https://example.org" {
		t.Fatal(msg)
	}
	p.Offline = false
	p.Live = false
	if p.Enabled(e) {
		t.Fatal("live disabled")
	}
	e.Kind = "offline"
	e.Recording = false
	e.At = start.Add(time.Hour)
	if p.Enabled(e) {
		t.Fatal("offline disabled")
	}
	p.Offline = true
	e.NotifyLive = false
	if p.Enabled(e) {
		t.Fatal("offline should respect streamer switch")
	}
	e.NotifyLive = true
	msg, ok = p.Render(e)
	if !ok || !strings.Contains(msg.Body, "下播时间：2026年12月18日10时02分03秒") || strings.Contains(msg.Body, "录制状态") || strings.Contains(msg.Body, "剩余内存") {
		t.Fatal(msg)
	}
	p.OfflineTemplate += "\n录制状态：{录制状态}"
	e.Recording = true
	e.At = start.Add(26*time.Hour + 3*time.Minute)
	msg, _ = p.Render(e)
	if !strings.Contains(msg.Body, "共播了：26小时03分钟") || !strings.Contains(msg.Body, "录制状态：已录制结束") {
		t.Fatal(msg)
	}
	p.OfflineTemplate = "自定义 {主播} {标题}"
	if msg, _ := p.Render(e); msg.Body != "===下播提醒===\n自定义 小明 早餐" {
		t.Fatal(msg)
	}
}

func TestRecordingPolicyMigration(t *testing.T) {
	p := DefaultPolicy()
	if err := json.Unmarshal([]byte("{\"recordNotice\":true,\"recordTemplate\":\"自定义 {事件}\"}"), &p); err != nil || !p.End || p.EndTemplate != p.RecordTemplate {
		t.Fatal(p, err)
	}
	p = DefaultPolicy()
	p.Record = true
	p.End = false
	data, _ := json.Marshal(p)
	if err := json.Unmarshal(data, &p); err != nil || p.End {
		t.Fatal(p, err)
	}
	e := Event{Kind: "start", Quality: "高清", Detail: "开始手动录制"}
	m, ok := p.Render(e)
	if !ok || !strings.Contains(m.Body, "===录制开始===") || !strings.Contains(m.Body, "画质：高清\n详情：开始手动录制") {
		t.Fatal(m)
	}
	e.Kind = "end"
	if p.Enabled(e) {
		t.Fatal("end enabled")
	}
	p.End = true
	if m, _ := p.Render(e); !strings.Contains(m.Body, "===录制结束===") {
		t.Fatal(m)
	}
}

func TestDefaultEvents(t *testing.T) {
	p := DefaultPolicy()
	if !p.Live || !p.Offline || !p.Record || !p.End || !p.Warning {
		t.Fatal(p)
	}
	msg, ok := p.Render(Event{Kind: "end", Quality: "原画 · 高清", Detail: "已保存录像", Space: "96GB/128GB"})
	if !ok || !strings.Contains(msg.Body, "原画，高清\n详情：已保存录像\n剩余内存：96GB/128GB") {
		t.Fatal(msg)
	}
}

func TestUpgradeSavedTemplates(t *testing.T) {
	p := Policy{Template: "{主播} 在 {平台} 开播了\n开播时间：{开播时间}\n标题：{标题}\n链接：{链接}", EndTemplate: "自定义 {详情}"}
	p.UpgradeSavedTemplates()
	if p.Template != DefaultPolicy().Template || p.EndTemplate != "自定义 {详情}" || p.End {
		t.Fatal(p)
	}
}
