package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type VideoPrefs struct {
	Quality  string `json:"quality"`
	Codec    string `json:"codec"`
	Login    bool   `json:"login"`
	Fallback bool   `json:"fallback"`
}

var levels = map[int]string{30000: "杜比", 20000: "4K", 15000: "2K", 10000: "原画", 400: "蓝光", 250: "超清", 150: "高清", 80: "流畅"}

func validQuality(q string) bool {
	for _, v := range levels {
		if v == q {
			return true
		}
	}
	return q == "最高可用"
}

type playCodec struct {
	Name   string                         `json:"codec_name"`
	Q      int                            `json:"current_qn"`
	Accept []int                          `json:"accept_qn"`
	Base   string                         `json:"base_url"`
	URLs   []struct{ Host, Extra string } `json:"url_info"`
}

func (s *service) selectStream(ctx context.Context, room string, p VideoPrefs) (string, []string, error) {
	cookie := ""
	if p.Login {
		if cfg, e := s.db.read(); e == nil {
			a := cfg.Accounts["bili"]
			if !a.Expired {
				cookie = a.Cookie
			}
		}
	}
	target := 10000
	for n, v := range levels {
		if v == p.Quality {
			target = n
		}
	}
	auto := p.Quality == "最高可用"
	want := "avc"
	if p.Codec == "H.265" {
		want = "hevc"
	}
	var best playCodec
	var urls []string
	for i := 0; i < 3; i++ {
		var d struct {
			Code int
			Data struct {
				Info struct {
					Playurl struct {
						Stream []struct {
							Format []struct {
								Name  string `json:"format_name"`
								Codec []playCodec
							}
						}
					}
				} `json:"playurl_info"`
			}
		}
		endpoint := fmt.Sprintf(biliBase+"xlive/web-room/v2/index/getRoomPlayInfo?room_id=%s&protocol=0,1&format=0,1,2&codec=0,1&qn=%d&platform=web&ptype=8&dolby=5&panorama=1", room, target)
		e := s.chatJSON(ctx, endpoint, cookie, room, &d)
		if e != nil || d.Code != 0 {
			if cookie != "" {
				if d.Code == -101 {
					s.expire("bili", cookie)
				}
				cookie = ""
				continue
			}
			break
		}
		next := target
		for _, st := range d.Data.Info.Playurl.Stream {
			for _, f := range st.Format {
				if f.Name != "flv" {
					continue
				}
				for _, c := range f.Codec {
					if c.Name != "avc" && c.Name != "hevc" {
						continue
					}
					if auto {
						for _, n := range c.Accept {
							if levels[n] != "" && n != 30000 && n > next {
								next = n
							}
						}
					}
					if c.Q <= 0 || (!auto && c.Q != target && (!p.Fallback || c.Q > target)) || c.Q < best.Q || (c.Q == best.Q && best.Name == want) {
						continue
					}
					var paths []string
					for _, u := range c.URLs {
						if path := mediaURL(u.Host + c.Base + u.Extra); path != "" {
							paths = append(paths, path)
						}
					}
					if len(paths) > 0 {
						best = c
						urls = paths
					}
				}
			}
		}
		if next > target {
			target = next
			continue
		}
		if len(urls) == 0 && cookie != "" {
			cookie = ""
			continue
		}
		break
	}
	if len(urls) == 0 {
		return "", nil, errors.New("未取得可用直播流，请检查画质设置和平台登录状态")
	}
	label := levels[best.Q]
	if label == "" {
		label = fmt.Sprintf("QN %d", best.Q)
	}
	return label, urls, nil
}

var videoLine = regexp.MustCompile("Video: (h264|hevc)[^\n]*?([0-9]{2,5}x[0-9]{2,5})[^\n]*? ([0-9.]+) (fps|tbr)")

func probeVideo(parent context.Context, path string) string {
	ctx, cancel := context.WithTimeout(parent, 4*time.Second)
	defer cancel()
	exe, _ := os.Executable()
	bin := filepath.Join(filepath.Dir(exe), "ffmpeg")
	if _, err := os.Stat(bin); err != nil {
		bin = "ffmpeg"
	}
	out, _ := exec.CommandContext(ctx, bin, "-nostdin", "-hide_banner", "-protocol_whitelist", "file", "-i", path).CombinedOutput()
	m := videoLine.FindStringSubmatch(string(out))
	if m == nil {
		return ""
	}
	codec := "H.264"
	if m[1] == "hevc" {
		codec = "H.265"
	}
	return strings.Replace(m[2], "x", "×", 1) + " · " + m[3] + " fps · " + codec
}
func (m *monitor) fillClip(id string, source location) {
	loc := m.target(source)
	if !loc.online() {
		return
	}
	info := probeVideo(context.Background(), filepath.Join(loc.Path, id+".mp4"))
	if info == "" {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, c := range m.data.Clips {
		if c.ID == id {
			m.data.Clips[i].Media = info
			m.save()
			return
		}
	}
}
func (m *monitor) backfill() {
	m.mu.Lock()
	var ids []clip
	for _, c := range m.data.Clips {
		if c.Media == "" {
			ids = append(ids, c)
		}
	}
	m.mu.Unlock()
	for _, id := range ids {
		m.fillClip(id.ID, id.Storage)
	}
}
