// weibo 数据平台:聚合搜索 scope=entity(搜用户,浏览器被动采集)+ 用户动态渠道
// weibo:user(优先登录态 HTTP GET ajax/statuses/mymblog,首页可回退浏览器捕获)。

package weibo

import "mygo-host/platform"

const label = "微博"

// New 建 weibo 平台扩展。
func New(sc *platform.ServiceContext) platform.Spec {
	return platform.Spec{
		Namespace: "weibo",
		Label:     label,
		Tags:      append([]string{"platform.data"}, platform.SearchTags(platform.SearchEntity)...),
		Ops: platform.MergeOps(
			platform.FeedOps(platform.FeedSpec{Channels: channels(sc)}),
			searchOps(sc),
		),
	}
}
