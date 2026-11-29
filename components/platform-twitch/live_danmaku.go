// twitch 直播弹幕:匿名 IRC over WebSocket(justinfan + JOIN),无需登录。
// 只收 PRIVMSG;PING 必须原样回 PONG,否则 5 分钟内被服务端断开。
// 解析为纯函数,便于用线上协议样本做离线回归。

package twitch

import (
	"context"
	"math/rand/v2"
	"strconv"
	"strings"

	"mygo-host/platform"
)

var liveIRCURL = "wss://irc-ws.chat.twitch.tv:443"

// ircMessage 一条已解析的 IRC 行(tags 仅保留使用到的键)。
type ircMessage struct {
	command string
	login   string
	text    string
	display string
	color   string
}

// parseIRCLine 解析 IRCv3 行:`@tags :prefix COMMAND params :trailing`。
// 无法识别或非 PRIVMSG 返回 nil。
func parseIRCLine(line string) *ircMessage {
	line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
	if line == "" {
		return nil
	}
	msg := &ircMessage{}
	if strings.HasPrefix(line, "@") {
		end := strings.IndexByte(line, ' ')
		if end < 0 {
			return nil
		}
		for _, tag := range strings.Split(line[1:end], ";") {
			key, value, found := strings.Cut(tag, "=")
			if !found {
				continue
			}
			switch key {
			case "display-name":
				msg.display = unescapeIRCTag(value)
			case "color":
				msg.color = value
			}
		}
		line = strings.TrimSpace(line[end+1:])
	}
	if strings.HasPrefix(line, ":") {
		end := strings.IndexByte(line, ' ')
		if end < 0 {
			return nil
		}
		prefix := line[1:end]
		if at := strings.IndexByte(prefix, '!'); at >= 0 {
			msg.login = prefix[:at]
		}
		line = strings.TrimSpace(line[end+1:])
	}
	command, rest, _ := strings.Cut(line, " ")
	msg.command = command
	if command != "PRIVMSG" {
		return nil
	}
	_, text, found := strings.Cut(rest, " :")
	if !found {
		return nil
	}
	msg.text = text
	return msg
}

// unescapeIRCTag IRCv3 tag 值反转义(\\s 空格, \\: 冒号, \\\\ 反斜杠等)。
func unescapeIRCTag(value string) string {
	var b strings.Builder
	for i := 0; i < len(value); i++ {
		if value[i] != '\\' || i+1 >= len(value) {
			b.WriteByte(value[i])
			continue
		}
		i++
		switch value[i] {
		case 's':
			b.WriteByte(' ')
		case ':':
			b.WriteByte(':')
		case '\\':
			b.WriteByte('\\')
		case 'r':
			b.WriteByte('\r')
		case 'n':
			b.WriteByte('\n')
		default:
			b.WriteByte(value[i])
		}
	}
	return b.String()
}

// parseIRCFrame 一帧可能含多行;返回弹幕与需要回写的 PONG 行。
func parseIRCFrame(data []byte) (items []platform.DanmakuItem, pongs []string) {
	for _, line := range strings.Split(string(data), "\n") {
		msg := parseIRCLine(line)
		if msg == nil {
			if strings.HasPrefix(strings.TrimSpace(line), "PING ") {
				pongs = append(pongs, "PONG :"+strings.TrimPrefix(strings.TrimSpace(line), "PING :"))
			}
			continue
		}
		if strings.TrimSpace(msg.text) == "" {
			continue
		}
		user := msg.display
		if user == "" {
			user = msg.login
		}
		item := platform.DanmakuItem{Text: msg.text}
		if user != "" {
			item.User = platform.Str(user)
		}
		if colorHexRe.MatchString(msg.color) {
			item.Color = platform.Str(strings.ToUpper(msg.color))
		}
		items = append(items, item)
	}
	return items, pongs
}

// liveDanmakuStream 匿名连接公共 IRC 频道;重连/心跳由 CreateWSStream 负责。
// Twitch 服务端会主动发 PING,这里在 OnMessage 内同步回 PONG。
func liveDanmakuStream(sc *platform.ServiceContext, login string) platform.DanmakuStream {
	nick := "justinfan" + strconv.Itoa(10000+rand.IntN(80000))
	return platform.CreateWSStream(context.Background(), platform.WSStreamOptions{
		URL: func() string { return liveIRCURL },
		OnOpen: func(conn *platform.WSConn) {
			_ = conn.WriteText("NICK " + nick + "\r\n")
			_ = conn.WriteText("JOIN #" + login + "\r\n")
		},
		OnMessage: func(data []byte, conn *platform.WSConn) ([]platform.DanmakuItem, error) {
			items, pongs := parseIRCFrame(data)
			for _, pong := range pongs {
				_ = conn.WriteText(pong + "\r\n")
			}
			return items, nil
		},
	}, func(format string, args ...any) { sc.Log("twitch danmaku "+format, args...) })
}
