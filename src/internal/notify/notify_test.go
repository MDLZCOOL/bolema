package notify

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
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
	p := Policy{Template: "{主播} 在{平台}开播 {标题}"}
	e := Event{Kind: "live", Streamer: "主播", Platform: "B站", Title: "{主播}"}
	if len(s.Deliver(context.Background(), p, channels, e)) != 0 || len(seen) > 0 {
		t.Fatal("ignored toggle")
	}
	e.NotifyLive = true
	if m, _ := p.Render(e); m.Body != "主播 在B站开播 {主播}" {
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
