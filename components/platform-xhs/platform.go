// xhs 数据平台:聚合搜索 scope=entity(搜用户)与用户笔记渠道 xhs:user_notes(Social),
// 两者均走桌面浏览器被动采集 / SSR,未登录报 ErrBrowserLoginRequired。

package xhs

import "mygo-host/platform"

const (
	label = "小红书"
	tag   = "platform.data"
)

// New 建 xhs 平台扩展。
func New(sc *platform.ServiceContext) platform.Spec {
	return platform.Spec{
		Namespace: "xhs",
		Label:     label,
		Tags:      append([]string{tag}, platform.SearchTags(platform.SearchEntity)...),
		Ops: platform.MergeOps(
			platform.FeedOps(platform.FeedSpec{Channels: channels(sc)}),
			searchOps(sc),
		),
	}
}
