package app

import (
	"bolema/src/web"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"golang.org/x/mod/semver"
)

const latestRelease = "https://api.github.com/repos/MDLZCOOL/bolema/releases/latest"

var describedVersion = regexp.MustCompile("-[0-9]+-g[0-9a-f]+$")

func releaseStatus(current, latest string) string {
	base := describedVersion.ReplaceAllString(current, "")
	if !semver.IsValid(base) {
		return "unknown"
	}
	if semver.Compare(base, latest) < 0 {
		return "available"
	}
	if current != base || semver.Compare(base, latest) > 0 {
		return "ahead"
	}
	return "current"
}

func (s *service) checkUpdate(w http.ResponseWriter, r *http.Request) {
	var q struct{ Mirror string }
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&q) != nil {
		http.Error(w, "请求格式无效", 400)
		return
	}
	mirror := strings.TrimSpace(q.Mirror)
	endpoint := latestRelease
	if mirror != "" {
		u, err := url.Parse(mirror)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || (u.Port() != "" && u.Port() != "443") {
			http.Error(w, "请填写 HTTPS 镜像前缀，不含账号、参数或片段。", 400)
			return
		}
		endpoint = strings.TrimRight(mirror, "/") + "/" + latestRelease
	}
	req, err := http.NewRequestWithContext(r.Context(), "GET", endpoint, nil)
	if err != nil {
		http.Error(w, "镜像地址无效", 400)
		return
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "bolema-update-check")
	resp, err := s.sender.Client.Do(req)
	if err != nil {
		http.Error(w, "连接失败，请检查服务端网络或镜像地址。", 502)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		msg := "无法获取版本，请稍后重试。"
		switch resp.StatusCode {
		case 404:
			msg = "未找到正式版。"
		case 403, 429:
			msg = "请求受限，请检查访问权限或稍后重试。"
		}
		if mirror != "" {
			msg = "镜像未能获取版本，请确认支持 GitHub API 或改用直连。"
		}
		http.Error(w, msg, 502)
		return
	}
	var release struct {
		Tag               string `json:"tag_name"`
		Draft, Prerelease bool
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&release) != nil || release.Draft || release.Prerelease || !semver.IsValid(release.Tag) || semver.Prerelease(release.Tag) != "" || semver.Canonical(release.Tag) != release.Tag {
		http.Error(w, "未返回有效的正式版本，请检查发布源或镜像。", 502)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"latest": release.Tag, "status": releaseStatus(web.Version, release.Tag)})
}
