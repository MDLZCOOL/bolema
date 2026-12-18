package app

import (
	"bolema/src/internal/platform"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const bili = "哔哩哔哩"
const dy = "抖音"
const biliBase = "https://api.live.bilibili.com/"

var roomRE = regexp.MustCompile(`^https://(live\.bilibili\.com)/([0-9]{1,20})/?$`)
var number = regexp.MustCompile(`^[1-9][0-9]{0,19}$`)
var errRoom = errors.New("直播间暂不可用，请核对链接或稍后重试")

type roomInfo struct {
	Session  string `json:"session"`
	Observed bool   `json:"observed"`
	ID       string `json:"id"`
	Name     string `json:"name"`
	Platform string `json:"platform"`
	Link     string `json:"link"`
	Title    string `json:"title"`
	Avatar   string `json:"avatar"`
	Art      string `json:"art"`
	Since    int64  `json:"since"`
}

func checkAccess(r platform.Outcome) platform.Access {
	var d struct {
		Code int
		Msg  string `json:"status_msg"`
	}
	if r.Status != 200 || json.Unmarshal(r.Body, &d) != nil {
		return platform.Unknown
	}
	if d.Code == -101 || d.Msg == "登录已过期" || d.Msg == "请先登录" {
		return platform.InvalidLogin
	}
	return platform.Public
}
func (s *service) readJSON(ctx context.Context, p, path string, obj any) error {
	r, err := s.PlatformGet(ctx, p, path, checkAccess)
	if err != nil {
		return errors.New("平台连接异常，请稍后重试")
	}
	if r.Status != 200 {
		return fmt.Errorf("平台响应异常（HTTP %d），稍后重试", r.Status)
	}
	if r.LoginRequired {
		return errors.New("平台要求登录，请检查平台账号")
	}
	if json.Unmarshal(r.Body, obj) != nil {
		return errors.New("平台未返回有效的房间信息")
	}
	return nil
}
func picture(s string) string {
	if strings.HasPrefix(s, "//") {
		s = "https:" + s
	}
	s = strings.Replace(s, "http://", "https://", 1)
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || u.User != nil {
		return ""
	}
	for _, suffix := range []string{".hdslb.com", ".biliimg.com"} {
		if strings.HasSuffix(u.Hostname(), suffix) {
			return s
		}
	}
	return ""
}
func (s *service) resolve(ctx context.Context, link string, prev roomInfo) (roomInfo, error) {
	m := roomRE.FindStringSubmatch(link)
	if m == nil {
		return roomInfo{}, errRoom
	}
	code := m[2]
	if !number.MatchString(code) {
		return roomInfo{}, errRoom
	}
	return s.biliRoom(ctx, code, prev)
}
func (s *service) biliRoom(ctx context.Context, code string, prev roomInfo) (roomInfo, error) {
	var d struct {
		Code int
		Data struct {
			Room     int64  `json:"room_id"`
			Status   *int   `json:"live_status"`
			Start    string `json:"live_time"`
			Title    string
			Cover    string `json:"user_cover"`
			Keyframe string
		}
	}
	var r roomInfo
	if err := s.readJSON(ctx, "bili", biliBase+"room/v1/Room/get_info?room_id="+code, &d); err != nil {
		return r, err
	}
	a := d.Data
	if d.Code != 0 || a.Room <= 0 || a.Status == nil || *a.Status < 0 || *a.Status > 2 {
		return r, errRoom
	}
	rid := fmt.Sprint(a.Room)
	r = roomInfo{ID: "bili-" + rid, Name: prev.Name, Avatar: prev.Avatar, Platform: bili, Link: "https://live.bilibili.com/" + rid, Title: a.Title, Art: picture(a.Cover)}
	if *a.Status == 1 {
		when, err := time.ParseInLocation("2006-01-02 15:04:05", a.Start, time.FixedZone("CST", 8*3600))
		r.Since = time.Now().UnixMilli()
		if err == nil && when.Unix() > 0 {
			r.Since = when.UnixMilli()
		} else if prev.Since > 0 {
			r.Since = prev.Since
		}
		if cover := picture(a.Keyframe); cover != "" {
			r.Art = cover
		}
	}
	if r.Name == "" || prev.Since != r.Since {
		var user struct {
			Data struct{ Info struct{ Uname, Face string } }
		}
		err := s.readJSON(ctx, "bili", biliBase+"live_user/v1/UserInfo/get_anchor_in_room?roomid="+rid, &user)
		if err == nil && user.Data.Info.Uname != "" {
			r.Name = user.Data.Info.Uname
			r.Avatar = picture(user.Data.Info.Face)
		}
		if r.Name == "" {
			return r, errRoom
		}
	}
	return r, nil
}
