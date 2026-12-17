package main

import (
	"bytes"
	"compress/zlib"
	"context"
	"crypto/md5"
	"encoding/binary"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/andybalholm/brotli"
	"github.com/gorilla/websocket"
)

const liveOrigin = "https://live.bilibili.com"
const danmuUA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
const packetLimit = 4 << 20

var errChat = errors.New("弹幕服务暂不可用")

func (s *service) chatJSON(ctx context.Context, endpoint, cookie, room string, out any) error {
	req, err := http.NewRequestWithContext(ctx, "GET", endpoint, nil)
	if err != nil {
		return errChat
	}
	req.Header.Set("User-Agent", danmuUA)
	req.Header.Set("Origin", liveOrigin)
	req.Header.Set("Referer", liveOrigin+"/"+room)
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
	res, err := s.sender.Client.Do(req)
	if err != nil {
		return errChat
	}
	defer res.Body.Close()
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(out) != nil {
		return errChat
	}
	return nil
}

// WBI query signing uses the two public image names from Bilibili's nav endpoint.
func chatQuery(room, img, sub string, now int64) string {
	var raw string
	for _, v := range []string{img, sub} {
		u, err := url.Parse(v)
		if err != nil {
			return ""
		}
		raw += strings.TrimSuffix(path.Base(u.Path), path.Ext(u.Path))
	}
	if len(raw) != 64 {
		return ""
	}
	var key []byte
	for _, i := range []int{46, 47, 18, 2, 53, 8, 23, 32, 15, 50, 10, 31, 58, 3, 45, 35, 27, 43, 5, 49, 33, 9, 42, 19, 29, 28, 14, 39, 12, 38, 41, 13} {
		key = append(key, raw[i])
	}
	q := fmt.Sprintf("id=%s&type=0&wts=%d", room, now)
	return fmt.Sprintf("%s&w_rid=%x", q, md5.Sum([]byte(q+string(key))))
}
func packet(op uint32, data []byte) []byte {
	b := make([]byte, 16+len(data))
	binary.BigEndian.PutUint32(b, uint32(len(b)))
	binary.BigEndian.PutUint16(b[4:], 16)
	binary.BigEndian.PutUint16(b[6:], 1)
	binary.BigEndian.PutUint32(b[8:], op)
	binary.BigEndian.PutUint32(b[12:], 1)
	copy(b[16:], data)
	return b
}
func unpackChat(b []byte, depth int, receive func(uint32, []byte) error) error {
	for len(b) > 0 {
		if len(b) < 16 {
			return errChat
		}
		n, h := int(binary.BigEndian.Uint32(b)), int(binary.BigEndian.Uint16(b[4:]))
		if h < 16 || n < h || n > len(b) {
			return errChat
		}
		ver, op := binary.BigEndian.Uint16(b[6:]), binary.BigEndian.Uint32(b[8:])
		body := b[h:n]
		b = b[n:]
		if ver == 2 || ver == 3 {
			if depth > 0 {
				return errChat
			}
			var rd io.Reader
			if ver == 2 {
				z, err := zlib.NewReader(bytes.NewReader(body))
				if err != nil {
					return errChat
				}
				rd = z
			} else {
				rd = brotli.NewReader(bytes.NewReader(body))
			}
			plain, err := io.ReadAll(io.LimitReader(rd, packetLimit+1))
			if z, ok := rd.(io.Closer); ok {
				z.Close()
			}
			if err != nil || len(plain) > packetLimit {
				return errChat
			}
			if err = unpackChat(plain, depth+1, receive); err != nil {
				return err
			}
		} else if err := receive(op, body); err != nil {
			return err
		}
	}
	return nil
}

type comment struct {
	Text        string
	Color, Mode int
}

func parseComment(b []byte) (comment, bool) {
	var event struct {
		Cmd  string
		Info []json.RawMessage
	}
	var msg comment
	if json.Unmarshal(b, &event) != nil || strings.SplitN(event.Cmd, ":", 2)[0] != "DANMU_MSG" || len(event.Info) < 2 || json.Unmarshal(event.Info[1], &msg.Text) != nil || msg.Text == "" || len(msg.Text) > 4096 {
		return msg, false
	}
	var fields []json.RawMessage
	if json.Unmarshal(event.Info[0], &fields) == nil && len(fields) >= 4 {
		json.Unmarshal(fields[1], &msg.Mode)
		if json.Unmarshal(fields[3], &msg.Color) != nil {
			msg.Color = 16777215
		}
	} else {
		msg.Color = 16777215
	}
	if msg.Color < 0 || msg.Color > 16777215 {
		msg.Color = 16777215
	}
	if msg.Mode != 4 && msg.Mode != 5 {
		msg.Mode = 1
	}
	return msg, true
}
func (s *service) listenChat(ctx context.Context, room, cookie string, ready func(), emit func(comment) error) error {
	rid, err := strconv.ParseInt(room, 10, 64)
	if err != nil || rid <= 0 {
		return errChat
	}
	var nav struct {
		Data struct {
			WBI struct {
				Img string `json:"img_url"`
				Sub string `json:"sub_url"`
			} `json:"wbi_img"`
		}
	}
	if s.chatJSON(ctx, "https://api.bilibili.com/x/web-interface/nav", cookie, room, &nav) != nil {
		return errors.New("弹幕初始化失败")
	}
	q := chatQuery(room, nav.Data.WBI.Img, nav.Data.WBI.Sub, time.Now().Unix())
	if q == "" {
		return errChat
	}
	var info struct {
		Code int
		Data struct{ Token string }
	}
	if s.chatJSON(ctx, biliBase+"xlive/web-room/v1/index/getDanmuInfo?"+q, cookie, room, &info) != nil || info.Code != 0 || info.Data.Token == "" {
		return fmt.Errorf("获取弹幕连接信息失败（%d）", info.Code)
	}
	var uid int64
	var buvid string
	cookies, _ := http.ParseCookie(cookie)
	for _, c := range cookies {
		if c.Name == "DedeUserID" {
			uid, _ = strconv.ParseInt(c.Value, 10, 64)
		}
		if c.Name == "buvid3" {
			buvid = c.Value
		}
	}
	payload, _ := json.Marshal(map[string]any{"uid": uid, "roomid": rid, "protover": 3, "buvid": buvid, "platform": "web", "type": 2, "key": info.Data.Token})
	d := websocket.Dialer{HandshakeTimeout: 8 * time.Second, NetDialContext: s.sender.Client.Transport.(*http.Transport).DialContext}
	ws, res, err := d.DialContext(ctx, "wss://broadcastlv.chat.bilibili.com/sub", http.Header{"Origin": {liveOrigin}, "User-Agent": {danmuUA}})
	if err != nil {
		if res != nil {
			res.Body.Close()
		}
		return errors.New("弹幕连接失败")
	}
	defer ws.Close()
	stop := context.AfterFunc(ctx, func() { ws.Close() })
	defer stop()
	write := func(op uint32, data []byte) error {
		ws.SetWriteDeadline(time.Now().Add(5 * time.Second))
		return ws.WriteMessage(websocket.BinaryMessage, packet(op, data))
	}
	if write(7, payload) != nil {
		return errChat
	}
	ws.SetReadLimit(packetLimit)
	ws.SetReadDeadline(time.Now().Add(10 * time.Second))
	halt := make(chan struct{})
	defer close(halt)
	go func() {
		tick := time.NewTicker(25 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-halt:
				return
			case <-tick.C:
				if write(2, []byte("[object Object]")) != nil {
					ws.Close()
					return
				}
			}
		}
	}()
	authed := false
	for {
		_, data, err := ws.ReadMessage()
		if err != nil {
			return errors.New("弹幕连接已断开")
		}
		err = unpackChat(data, 0, func(op uint32, body []byte) error {
			switch op {
			case 8:
				var ack struct{ Code *int }
				if json.Unmarshal(body, &ack) != nil || ack.Code == nil || *ack.Code != 0 {
					return errors.New("弹幕认证失败")
				}
				authed = true
				ready()
			case 5:
				if msg, ok := parseComment(body); ok && authed {
					return emit(msg)
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
		if authed {
			ws.SetReadDeadline(time.Now().Add(65 * time.Second))
		}
	}
}
func writeComment(w io.Writer, msg comment, offset time.Duration, now time.Time) error {
	var line bytes.Buffer
	fmt.Fprintf(&line, "<d p=\"%.3f,%d,25,%d,%d,0,0,0\">", offset.Seconds(), msg.Mode, msg.Color, now.Unix())
	if err := xml.EscapeText(&line, []byte(msg.Text)); err != nil {
		return err
	}
	line.WriteString("</d>\n")
	_, err := w.Write(line.Bytes())
	return err
}
