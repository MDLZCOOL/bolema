package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"
)

type chatResult struct {
	saved bool
	count int
}

func (m *monitor) captureChat(ctx context.Context, r streamer, filename string, began time.Time) (result chatResult) {
	log := func(kind, text string) {
		m.mu.Lock()
		defer m.mu.Unlock()
		m.addLog(r.Name, kind, text)
	}
	file, err := os.OpenFile(filename, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		log("异常", "无法创建弹幕文件，视频继续录制")
		return
	}
	room := strings.TrimPrefix(r.ID, "bili-")
	connected, failed := false, false
	defer func() {
		_, endErr := file.WriteString("</i>\n")
		closeErr := file.Close()
		result.saved = connected && !failed && endErr == nil && closeErr == nil
		if !result.saved {
			os.Remove(filename)
			result.count = 0
		}
		if failed || endErr != nil || closeErr != nil {
			log("异常", "弹幕文件写入失败，请检查磁盘")
		}
	}()
	if _, err = fmt.Fprintf(file, "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<i><chatserver>chat.bilibili.com</chatserver><chatid>%s</chatid>\n", room); err != nil {
		failed = true
		return
	}
	delay := 2 * time.Second
	warned := false
	login := false
	for ctx.Err() == nil {
		cookie := ""
		if login {
			if cfg, e := m.svc.db.read(); e == nil && !cfg.Accounts["bili"].Expired {
				cookie = cfg.Accounts["bili"].Cookie
			}
		}
		err = m.svc.listenChat(ctx, room, cookie, func() {
			connected = true
			if warned {
				log("录制", "弹幕连接已恢复")
			}
			warned = false
			delay = 2 * time.Second
		}, func(msg comment) error {
			now := time.Now()
			if e := writeComment(file, msg, now.Sub(began), now); e != nil {
				failed = true
				return e
			}
			result.count++
			return nil
		})
		if failed || ctx.Err() != nil {
			return
		}
		if !warned {
			log("异常", err.Error()+"，将自动重连，视频继续录制")
			warned = true
		}
		login = !login
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
		delay = min(delay*2, 30*time.Second)
	}
	return
}
