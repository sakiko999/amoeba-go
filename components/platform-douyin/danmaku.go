// douyin 直播弹幕:enter 拿房间长号 + 主播 id → WebMSSDK get_sign 签名 →
// wss(带 UA/Cookie/Origin 握手头)→ PushFrame{hb} 心跳 → gzip → protobuf。
//
// 签名脚本用 2024-06 修改版 webmssdk.js(dart 2023 版已被 415 DEVICE_BLOCKED;
// 移植自 tauri-rss 的 msdk-sign.ts)。它裸引用 window/navigator 等全局:
// jsrunner 在隐藏 WebView 的 about:blank 里执行,浏览器环境天然完整,只需
// 遮蔽 node 全局与补 require shim(脚本内 buffer 转换依赖)。
// userId 必须是主播真实 id_str(随机值已失效),roomId 取长号。

package douyin

import (
	"context"
	"crypto/md5"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"mygo-host/platform"
)

const (
	danmakuWSBase   = "wss://webcast100-ws-web-lf.douyin.com/webcast/im/push/v2/"
	danmakuSDKVer   = "1.0.15"
	danmakuVersion  = "180800"
	danmakuHBMs     = 10000
	uaDanmakuHandsh = "Mozilla/5.0 (Windows NT 10.0; WOW64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/150.0.0.0 Safari/537.36"
)

//go:embed webmssdk.js
var webmssdkJS string

// danmakuEnv 脚本前置环境。jsrunner 在隐藏 WebView 的 about:blank 里执行:
// window/document/navigator 是真实浏览器环境,无需伪造也**不应**声明 node 全局
// (tauri-rss 在 Node 里跑才要 `var process = undefined` 遮蔽;WebView 本就没有,
// 主动声明反而让 webmssdk 的 `typeof process !== 'undefined'` 误判走 node 分支)。
// 只需:每次执行前清 window.byted_acrawler(首次污染全局,二次被短路)+ buffer
// 转换用的 require shim(脚本内 _0x4d7e2d 依赖 require('buffer'))。about:blank
// 的 document.cookie 在 WebView2 会抛 SecurityError,签名脚本会读取它,故遮蔽为
// 空值;签名只依赖时间戳/随机数,不依赖真实 cookie。
const danmakuEnv = `
window.byted_acrawler = undefined;
window.crawler = undefined;
Object.defineProperty(document, "cookie", {
	configurable: true,
	get: function () { return "" },
	set: function () {},
});
var require = (function () {
	var mod = { Buffer: Uint8Array, isBuffer: function (b) { return b instanceof Uint8Array || b instanceof ArrayBuffer },
		from: function (x) { return typeof x === "string" ? new TextEncoder().encode(x) : new Uint8Array(x) } };
	return function () { return mod };
})();
`

// msStubParams XMSStub 的参数串(k=v 逗号连接;douyinLive 原序)。
func msStubParams(roomID, userID string) string {
	params := [][2]string{
		{"live_id", "1"}, {"aid", "6383"}, {"version_code", danmakuVersion},
		{"webcast_sdk_version", danmakuSDKVer}, {"room_id", roomID},
		{"sub_room_id", ""}, {"sub_channel_id", ""}, {"did_rule", "3"},
		{"user_unique_id", userID}, {"device_platform", "web"}, {"device_type", ""},
		{"ac", ""}, {"identity", "audience"},
	}
	parts := make([]string, 0, len(params))
	for _, p := range params {
		parts = append(parts, p[0]+"="+p[1])
	}
	return strings.Join(parts, ",")
}

// msStub = md5(XMSStub 参数串)。
func msStub(roomID, userID string) string {
	sum := md5.Sum([]byte(msStubParams(roomID, userID)))
	return hex.EncodeToString(sum[:])
}

// danmakuSignature get_sign(msStub);含 - 或 = 的签名重试(服务端不认)。
func danmakuSignature(ctx context.Context, sc *platform.ServiceContext, roomID, userID string) (string, error) {
	if sc.JS == nil {
		return "", platform.ErrJSRunnerUnavailable
	}
	stub := msStub(roomID, userID)
	for range 8 {
		result, err := sc.JS.Call(ctx, danmakuEnv+"\n"+webmssdkJS, "get_sign", []any{stub})
		if err != nil {
			return "", err
		}
		sign := platform.JSString(result)
		if sign == "" {
			return "", errors.New("douyin danmaku: get_sign 返回空")
		}
		if !strings.ContainsAny(sign, "-=") {
			return sign, nil
		}
	}
	return "", errors.New("douyin danmaku: 签名多次含 -/=(webmssdk 输出异常)")
}

// danmakuRoom enter API 的房间长号 + 主播 id_str。
type danmakuRoom struct {
	roomID string
	userID string
}

// fetchDanmakuRoom 复用 fetchRoom;房间长号与主播 id_str 缺一不可,不能拿 web_rid 顶替。
func fetchDanmakuRoom(ctx context.Context, sc *platform.ServiceContext, webRID string) (danmakuRoom, error) {
	res, err := fetchRoom(ctx, sc, webRID)
	if err != nil {
		return danmakuRoom{}, fmt.Errorf("douyin danmaku: enter 失败: %w", err)
	}
	room := danmakuRoom{roomID: roomLongID(res.room())}
	if res.Data.User != nil {
		room.userID = strings.TrimSpace(platform.JSString(res.Data.User.IDStr))
	}
	if room.userID == "" {
		room.userID = strings.TrimSpace(platform.JSString(res.room().OwnerUserIDStr))
	}
	if room.userID == "" && res.room().Owner != nil {
		room.userID = strings.TrimSpace(platform.JSString(res.room().Owner.IDStr))
	}
	if room.roomID == "" || room.userID == "" {
		return danmakuRoom{}, fmt.Errorf("douyin danmaku: enter 未返回房间长号或主播 id_str")
	}
	return room, nil
}

// danmakuWSURL 拼 WS URL(参数复刻 douyinLive websocket_params.go)。
func danmakuWSURL(room danmakuRoom, sign string) string {
	now := time.Now().UnixMilli()
	internalExt := fmt.Sprintf("internal_src:dim|wss_push_room_id:%s|wss_push_did:%s|first_req_ms:%d|fetch_time:%d|seq:1|wss_info:0-%d-0-0|wrds_v:7382620942951772256",
		room.roomID, room.userID, now, now, now)
	cursor := fmt.Sprintf("d-1_u-1_fh-7383731312643626035_t-%d_r-1", now)
	params := [][2]string{
		{"app_name", "douyin_web"}, {"version_code", danmakuVersion},
		{"webcast_sdk_version", danmakuSDKVer}, {"update_version_code", danmakuSDKVer},
		{"compress", "gzip"}, {"device_platform", "web"}, {"cookie_enabled", "true"},
		{"screen_width", "1920"}, {"screen_height", "1080"},
		{"browser_language", "zh-CN"}, {"browser_platform", "Win32"},
		{"browser_name", "Mozilla"}, {"browser_version", strings.TrimPrefix(uaDanmakuHandsh, "Mozilla/")},
		{"browser_online", "true"}, {"tz_name", "Asia/Shanghai"},
		{"cursor", cursor}, {"internal_ext", internalExt},
		{"host", liveOrigin}, {"aid", "6383"}, {"live_id", "1"}, {"did_rule", "3"},
		{"endpoint", "live_pc"}, {"support_wrds", "1"},
		{"user_unique_id", room.userID}, {"im_path", "/webcast/im/fetch/"},
		{"identity", "audience"}, {"need_persist_msg_count", "15"},
		{"insert_task_id", ""}, {"live_reason", ""}, {"room_id", room.roomID},
		{"heartbeatDuration", "0"},
	}
	query := url.Values{}
	for _, p := range params {
		query.Set(p[0], p[1])
	}
	return danmakuWSBase + "?" + query.Encode() + "&signature=" + url.QueryEscape(sign)
}

// danmakuStream 订阅即异步 setup(enter → 签名)→ 建 WS;生命周期走共享
// platform.DeferredStream + CreateWSStream(退订零泄漏/重连/心跳/熔断)。
// cookie 走 douyinCookie(登录态优先;sc.Creds 匿名模式时只带 ttwid)。
func danmakuStream(sc *platform.ServiceContext, webRID string) platform.DanmakuStream {
	logf := func(format string, args ...any) { sc.Log("douyin danmaku "+format, args...) }
	type ready struct {
		wsURL  string
		cookie string
	}
	return platform.DeferredStream(
		func() (ready, error) {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			room, err := fetchDanmakuRoom(ctx, sc, webRID)
			if err != nil {
				return ready{}, err
			}
			sign, err := danmakuSignature(ctx, sc, room.roomID, room.userID)
			if err != nil {
				return ready{}, err
			}
			return ready{wsURL: danmakuWSURL(room, sign), cookie: douyinCookie(ctx, sc)}, nil
		},
		func(r ready, onItems func([]platform.DanmakuItem)) func() {
			return platform.CreateWSStream(context.Background(), platform.WSStreamOptions{
				URL: func() string { return r.wsURL },
				Headers: map[string]string{
					"user-agent": uaDanmakuHandsh,
					"cookie":     r.cookie,
					"origin":     liveOrigin,
					"referer":    liveOrigin + "/" + webRID,
				},
				OnOpen: func(conn *platform.WSConn) { _ = conn.Write(douyinHeartbeatFrame()) },
				OnMessage: func(data []byte, conn *platform.WSConn) ([]platform.DanmakuItem, error) {
					return decodeDouyinPushFrame(data, func(ack []byte) { _ = conn.Write(ack) })
				},
				Heartbeat:   func() []byte { return douyinHeartbeatFrame() },
				HeartbeatMs: danmakuHBMs,
			}, logf)(onItems)
		},
		func(err error) { logf("初始化失败: %v", err) },
	)
}
