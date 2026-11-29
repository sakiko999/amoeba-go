// protobuf wire 编解码测试:PushFrame/Response/ChatMessage 往返、gzip 解压、
// ack 回调、截断/畸形帧不死循环(对齐 tauri-rss danmaku-proto.check.ts 守护的 bug)。

package douyin

import (
	"bytes"
	"compress/gzip"
	"crypto/md5"
	"encoding/hex"
	"strings"
	"testing"
)

func gzipBytes(t *testing.T, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := gzip.NewWriter(&buf)
	if _, err := w.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// chatResponse 构造 Response{messagesList=[Message{method=WebcastChatMessage,
// payload=ChatMessage{user.nickName, content}}], internalExt, needAck}。
func chatResponse(needAck bool) []byte {
	user := pbFieldBytes(3, []byte("小明"))
	chat := append(pbFieldBytes(2, user), pbFieldBytes(3, []byte("你好"))...)
	msg := append(pbFieldBytes(1, []byte("WebcastChatMessage")), pbFieldBytes(2, chat)...)
	resp := pbFieldBytes(1, msg)
	resp = append(resp, pbFieldBytes(5, []byte("ext-1"))...)
	if needAck {
		resp = append(resp, pbVarintEncode(uint64(9<<3|0))...)
		resp = append(resp, pbVarintEncode(1)...)
	}
	return resp
}

func TestDecodePushFrameChatAndAck(t *testing.T) {
	frame := pbVarintEncode(uint64(2<<3 | 0))
	frame = append(frame, pbVarintEncode(777)...)
	frame = append(frame, pbFieldBytes(8, gzipBytes(t, chatResponse(true)))...)

	var ack []byte
	items, err := decodeDouyinPushFrame(frame, func(b []byte) { ack = b })
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Text != "你好" || items[0].User == nil || *items[0].User != "小明" {
		t.Fatalf("items = %+v", items)
	}
	if ack == nil {
		t.Fatal("needAck=true 应回调 ack")
	}
	// ack = PushFrame{logId=777, payloadType="ack", payload="ext-1"}
	if pbVarint(ack, 2) != 777 || pbString(ack, 7) != "ack" || pbString(ack, 8) != "ext-1" {
		t.Errorf("ack frame = %x", ack)
	}
}

func TestDecodePushFrameNoAckNoPayload(t *testing.T) {
	called := false
	frame := pbFieldBytes(8, gzipBytes(t, chatResponse(false)))
	items, err := decodeDouyinPushFrame(frame, func([]byte) { called = true })
	if err != nil || len(items) != 1 || called {
		t.Fatalf("items=%+v err=%v ackCalled=%v", items, err, called)
	}
	// 非 gzip payload 原样当 protobuf 解(无 messagesList → 空)。
	if items, _ := decodeDouyinPushFrame(pbFieldBytes(8, []byte{0x08, 0x01}), nil); len(items) != 0 {
		t.Errorf("非 gzip payload = %+v", items)
	}
	// 空 frame / 无 payload。
	if items, _ := decodeDouyinPushFrame(nil, nil); len(items) != 0 {
		t.Errorf("nil frame = %+v", items)
	}
}

func TestDecodeIgnoresOtherMethodsAndEmptyContent(t *testing.T) {
	other := pbFieldBytes(2, append(pbFieldBytes(1, []byte("WebcastGiftMessage")), pbFieldBytes(2, pbFieldBytes(3, []byte("礼物")))...))
	empty := pbFieldBytes(2, append(pbFieldBytes(1, []byte("WebcastChatMessage")), pbFieldBytes(3, []byte(""))...))
	resp := append(pbFieldBytes(1, other), pbFieldBytes(1, empty)...)
	items, err := decodeDouyinPushFrame(pbFieldBytes(8, gzipBytes(t, resp)), nil)
	if err != nil || len(items) != 0 {
		t.Fatalf("items=%+v err=%v", items, err)
	}
}

func TestPBFieldsTruncatedNoHang(t *testing.T) {
	// 声明长度超出缓冲 / group wire / 空:都必须返回而非死循环。
	for _, buf := range [][]byte{{0x0a, 0x64, 0x10, 0x01, 0x18}, {0x0b, 0x0c}, {}, {0x08}} {
		_ = pbFields(buf) // 能返回即通过(死循环会挂住整个测试)
	}
	if got := pbString([]byte{0x0a, 0x64, 'a'}, 1); got != "" {
		t.Errorf("截断的 length-delimited 不应解出: %q", got)
	}
}

func TestHeartbeatFrame(t *testing.T) {
	if got := string(douyinHeartbeatFrame()); got != "\x3a\x02hb" {
		t.Errorf("heartbeat = %q", got)
	}
	if pbString(douyinHeartbeatFrame(), 7) != "hb" {
		t.Error("heartbeat payloadType 应为 hb")
	}
}

func TestMsStub(t *testing.T) {
	// 参数序对齐 tauri-rss getMsStub(逗号连接),md5 可复算。
	want := "live_id=1,aid=6383,version_code=180800,webcast_sdk_version=1.0.15,room_id=123,sub_room_id=,sub_channel_id=,did_rule=3,user_unique_id=456,device_platform=web,device_type=,ac=,identity=audience"
	if got := msStubParams("123", "456"); got != want {
		t.Errorf("msStubParams = %q", got)
	}
	sum := md5.Sum([]byte(want))
	if got := msStub("123", "456"); got != hex.EncodeToString(sum[:]) {
		t.Errorf("msStub = %q", got)
	}
}

func TestDanmakuEnvShieldsCookie(t *testing.T) {
	// about:blank 下 document.cookie 可能抛 SecurityError;环境前置必须覆盖为
	// 可读空值,否则 webmssdk 初始化直接失败。
	if !strings.Contains(danmakuEnv, `Object.defineProperty(document, "cookie"`) {
		t.Fatal("danmakuEnv 缺少 document.cookie 遮蔽")
	}
}
