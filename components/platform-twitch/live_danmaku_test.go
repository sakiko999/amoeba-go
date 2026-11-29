// Twitch 直播 IRC 弹幕:协议行解析与本地 WS 端到端(JOIN/PING-PONG/PRIVMSG)。

package twitch

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"mygo-host/platform"
)

func TestParseIRCFrame(t *testing.T) {
	frame := "@badges=;color=#1E90FF;display-name=Alice\\sA :alice!alice@alice.tmi.twitch.tv PRIVMSG #shroud :hello world\r\n" +
		"PING :tmi.twitch.tv\r\n" +
		":bob!bob@bob.tmi.twitch.tv PRIVMSG #shroud :gg\r\n"
	items, pongs := parseIRCFrame([]byte(frame))
	if len(items) != 2 || len(pongs) != 1 || pongs[0] != "PONG :tmi.twitch.tv" {
		t.Fatalf("items/pongs = %+v / %v", items, pongs)
	}
	if items[0].Text != "hello world" || items[0].User == nil || *items[0].User != "Alice A" {
		t.Errorf("item[0] = %+v", items[0])
	}
	if items[0].Color == nil || *items[0].Color != "#1E90FF" {
		t.Errorf("color = %v", items[0].Color)
	}
	if items[1].Text != "gg" || items[1].User == nil || *items[1].User != "bob" {
		t.Errorf("item[1] = %+v", items[1])
	}
}

func TestLiveDanmakuIRC(t *testing.T) {
	upgrader := websocket.Upgrader{}
	var (
		serverMu sync.Mutex
		lines    []string
		gotPong  = make(chan struct{})
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		for {
			_, data, err := conn.ReadMessage()
			if err != nil {
				return
			}
			line := strings.TrimSpace(string(data))
			serverMu.Lock()
			lines = append(lines, line)
			serverMu.Unlock()
			switch {
			case strings.HasPrefix(line, "JOIN #"):
				_ = conn.WriteMessage(websocket.TextMessage, []byte(
					":tmi.twitch.tv 001 justinfan :Welcome\r\n"))
				_ = conn.WriteMessage(websocket.TextMessage, []byte(
					"@color=#FF0000;display-name=Alice :alice!alice@alice.tmi.twitch.tv PRIVMSG #shroud :hello\r\n"+
						"PING :tmi.twitch.tv\r\n"))
			case line == "PONG :tmi.twitch.tv":
				select {
				case <-gotPong:
				default:
					close(gotPong)
				}
			}
		}
	}))
	defer server.Close()
	old := liveIRCURL
	liveIRCURL = "ws" + strings.TrimPrefix(server.URL, "http")
	defer func() { liveIRCURL = old }()

	sc := &platform.ServiceContext{Logf: func(string, ...any) {}}
	var (
		itemMu sync.Mutex
		items  []platform.DanmakuItem
	)
	done := make(chan struct{})
	cancel := liveDanmakuStream(sc, "shroud")(func(batch []platform.DanmakuItem) {
		itemMu.Lock()
		items = append(items, batch...)
		itemMu.Unlock()
		select {
		case <-done:
		default:
			close(done)
		}
	})
	defer cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("等待弹幕超时")
	}
	select {
	case <-gotPong:
	case <-time.After(time.Second):
		t.Fatal("服务端未收到 PONG")
	}
	itemMu.Lock()
	defer itemMu.Unlock()
	if len(items) != 1 || items[0].Text != "hello" || items[0].User == nil || *items[0].User != "Alice" {
		t.Fatalf("items = %+v", items)
	}
	joined := false
	serverMu.Lock()
	for _, line := range lines {
		if strings.HasPrefix(line, "NICK justinfan") || line == "JOIN #shroud" {
			joined = true
		}
	}
	serverMu.Unlock()
	if !joined {
		t.Errorf("未发送 NICK/JOIN: %v", lines)
	}
}
