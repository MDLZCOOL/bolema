package app

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestReleaseStatus(t *testing.T) {
	for current, want := range map[string]string{"v1.9.0": "available", "v1.10.0": "current", "v1.10.0-rc.1": "available", "v1.10.0-1-g48c87f1": "ahead", "dev": "unknown"} {
		if got := releaseStatus(current, "v1.10.0"); got != want {
			t.Errorf("%s: %s", current, got)
		}
	}
}

func TestReleaseCheck(t *testing.T) {
	var target, auth string
	reply := `{"tag_name":"v1.4.0"}`
	svc := newService(nil, &http.Client{Transport: localTransport(func(req *http.Request) (*http.Response, error) {
		target = req.URL.String()
		auth = req.Header.Get("Authorization")
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(reply))}, nil
	})})
	check := func(mirror string) int {
		w := httptest.NewRecorder()
		svc.checkUpdate(w, httptest.NewRequest("POST", "/api/update", strings.NewReader(`{"mirror":"`+mirror+`"}`)))
		return w.Code
	}
	if check("") != 200 || target != latestRelease || auth != "" {
		t.Fatal("direct request failed")
	}
	if check("https://mirror.example/p/") != 200 || target != "https://mirror.example/p/"+latestRelease || auth != "" {
		t.Fatal("proxy request failed")
	}
	for _, mirror := range []string{"http://example.com", "https://name@example.com", "https://example.com?key=1"} {
		if check(mirror) != 400 {
			t.Fatal(mirror)
		}
	}
	reply = `{"tag_name":"v2.0.0","prerelease":true}`
	if check("") != 502 {
		t.Fatal("accepted prerelease")
	}
}
