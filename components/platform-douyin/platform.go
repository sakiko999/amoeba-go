// douyin 数据平台:搜索(entity:抖音号/主页链接查号 + 关键词捕获;live:热门/分区)、
// 直播间取流(enter API + ABOGUS JS 签名)与直播弹幕(WebMSSDK 签名 + wss)。
// 登录态由「登录态与密钥」页扫码写入载具 profile;关键词搜索仍以 sessionid
// 门禁判断是否已登录。直播取流/弹幕默认带登录 cookie(sc.Creds 匿名模式时不带)。

package douyin

import "mygo-host/platform"

const (
	label = "抖音"
	tag   = "platform.data"
)

// New 建 douyin 平台扩展。
func New(sc *platform.ServiceContext) platform.Spec {
	return platform.Spec{
		Namespace: "douyin",
		Label:     label,
		Tags:      append([]string{tag}, platform.SearchTags(platform.SearchEntity)...),
		Ops: platform.MergeOps(
			platform.FeedOps(platform.FeedSpec{Channels: channels(sc), Playback: newPlayback(sc)}),
			searchOps(sc),
		),
	}
}
