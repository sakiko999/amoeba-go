// douyin 弹幕 protobuf —— PushFrame/Response/Message/ChatMessage 手写 wire 解码。
//
// 字段号来自 dart douyin.pb.dart(与 tauri-rss danmaku-proto.ts 逐类核对):
//   PushFrame:logId=2 payloadType=7 payload=8(bytes)
//   Response:messagesList=1(repeated Message) internalExt=5 needAck=9
//   Message:method=1(string) payload=2(bytes)
//   ChatMessage:user=2(User) content=3;User:nickName=3
//
// 帧链路:PushFrame{logId, payload} → payload 是 gzip → Response{needAck,
// internalExt, messagesList};needAck=true 时回 ack(payloadType="ack" +
// payload=internalExt,dart sendAck 的 payloadType 被 internalExt 覆盖是 bug)。

package douyin

import (
	"bytes"
	"compress/gzip"
	"io"
	"unicode/utf8"

	"mygo-host/platform"
)

// pbField 一个 protobuf 字段(wire 0 varint / 2 length-delimited)。
type pbField struct {
	field   int
	wire    int
	varint  uint64
	bytes   []byte
}

// pbFields 遍历消息全部字段;wire 1/5(64bit/32bit)跳过,group 类型遇错即止。
func pbFields(buf []byte) []pbField {
	var out []pbField
	p := 0
	varint := func() uint64 {
		var v uint64
		var s uint
		for p < len(buf) {
			b := buf[p]
			p++
			v |= uint64(b&0x7f) << s
			if b&0x80 == 0 {
				break
			}
			s += 7
		}
		return v
	}
	for p < len(buf) {
		tag := varint()
		f := pbField{field: int(tag >> 3), wire: int(tag & 7)}
		switch f.wire {
		case 0:
			f.varint = varint()
		case 1:
			p += 8
		case 2:
			n := int(varint())
			if n < 0 || p+n > len(buf) {
				return out
			}
			f.bytes = buf[p : p+n]
			p += n
		case 5:
			p += 4
		default:
			return out
		}
		out = append(out, f)
	}
	return out
}

func pbString(buf []byte, field int) string {
	for _, f := range pbFields(buf) {
		if f.field == field && f.wire == 2 && utf8.Valid(f.bytes) {
			return string(f.bytes)
		}
	}
	return ""
}

func pbBytes(buf []byte, field int) []byte {
	for _, f := range pbFields(buf) {
		if f.field == field && f.wire == 2 {
			return f.bytes
		}
	}
	return nil
}

func pbVarint(buf []byte, field int) uint64 {
	for _, f := range pbFields(buf) {
		if f.field == field && f.wire == 0 {
			return f.varint
		}
	}
	return 0
}

// ── 编码(发送 hb/ack) ───────────────────────────────────────────────────

func pbVarintEncode(n uint64) []byte {
	var out []byte
	for n >= 0x80 {
		out = append(out, byte(n&0x7f)|0x80)
		n >>= 7
	}
	return append(out, byte(n))
}

func pbFieldBytes(field int, data []byte) []byte {
	tag := pbVarintEncode(uint64(field<<3 | 2))
	out := make([]byte, 0, len(tag)+5+len(data))
	out = append(out, tag...)
	out = append(out, pbVarintEncode(uint64(len(data)))...)
	return append(out, data...)
}

// douyinHeartbeatFrame 进房/心跳:PushFrame{payloadType:"hb"}(10s)。
func douyinHeartbeatFrame() []byte {
	return pbFieldBytes(7, []byte("hb"))
}

// douyinAckFrame PushFrame{logId, payloadType:"ack", payload:internalExt}。
func douyinAckFrame(logID uint64, internalExt string) []byte {
	out := pbVarintEncode(uint64(2<<3 | 0))
	out = append(out, pbVarintEncode(logID)...)
	out = append(out, pbFieldBytes(7, []byte("ack"))...)
	return append(out, pbFieldBytes(8, []byte(internalExt))...)
}

// gunzip 失败原样返回(非 gzip 帧)。
func gunzip(data []byte) []byte {
	reader, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return data
	}
	defer reader.Close()
	plain, err := io.ReadAll(reader)
	if err != nil {
		return data
	}
	return plain
}

// decodeDouyinPushFrame 一帧 PushFrame → 弹幕;needAck 时回调发 ack。
func decodeDouyinPushFrame(buf []byte, onAck func([]byte)) ([]platform.DanmakuItem, error) {
	var logID uint64
	var payload []byte
	for _, f := range pbFields(buf) {
		switch {
		case f.field == 2 && f.wire == 0:
			logID = f.varint
		case f.field == 8 && f.wire == 2:
			payload = f.bytes
		}
	}
	if len(payload) == 0 {
		return nil, nil
	}
	resp := gunzip(payload)
	needAck := pbVarint(resp, 9) != 0
	internalExt := pbString(resp, 5)
	if needAck && logID != 0 && onAck != nil {
		onAck(douyinAckFrame(logID, internalExt))
	}
	items := []platform.DanmakuItem{}
	for _, f := range pbFields(resp) {
		if f.field != 1 || f.wire != 2 {
			continue
		}
		if pbString(f.bytes, 1) != "WebcastChatMessage" {
			continue
		}
		msg := pbBytes(f.bytes, 2)
		if len(msg) == 0 {
			continue
		}
		content := pbString(msg, 3)
		if content == "" {
			continue
		}
		nick := pbString(pbBytes(msg, 2), 3)
		items = append(items, platform.DanmakuItem{Text: content, User: platform.Str(nick)})
	}
	return items, nil
}
