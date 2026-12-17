package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/xml"
	"github.com/andybalholm/brotli"
	"os"
	"testing"
	"time"
)

func TestChatLive(t *testing.T) {
	room := os.Getenv("BOLEMA_TEST_ROOM")
	if room == "" {
		t.Skip()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 55*time.Second)
	defer cancel()
	ready := false
	count := 0
	err := newService(nil, network()).listenChat(ctx, room, "", func() { ready = true; t.Log("connected") }, func(msg comment) error {
		count++
		if count == 3 {
			cancel()
		}
		return nil
	})
	t.Log("count", count, "status", err)
	if !ready {
		t.Fatal("no connection")
	}
}
func TestChatXML(t *testing.T) {
	var buf, lines bytes.Buffer
	z := brotli.NewWriter(&buf)
	for range 2 {
		z.Write(packet(5, []byte(`{"cmd":"DANMU_MSG:1","info":[[0,1,25,123],"<test>&你好"]}`)))
	}
	z.Close()
	b := packet(5, buf.Bytes())
	binary.BigEndian.PutUint16(b[6:], 3)
	if err := unpackChat(b, 0, func(op uint32, data []byte) error {
		msg, ok := parseComment(data)
		if !ok {
			t.Fatal("missing message")
		}
		return writeComment(&lines, msg, 1200*time.Millisecond, time.Unix(123, 0))
	}); err != nil {
		t.Fatal(err)
	}
	var x struct {
		D []string `xml:"d"`
	}
	if xml.Unmarshal([]byte("<i>"+lines.String()+"</i>"), &x) != nil || len(x.D) != 2 || x.D[0] != "<test>&你好" {
		t.Fatal(lines.String())
	}
	if unpackChat(b[:14], 0, nil) == nil {
		t.Fatal("invalid packet accepted")
	}
}
