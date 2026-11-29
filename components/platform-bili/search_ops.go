// bili search op:仅 entity=搜主播(searchBiliAnchors,结果自带 liveStatus/
// online 等直播补充信息)。与渠道形态(bili:anchor / bili:user)并存:搜索不进
// 订阅语义。不提供独立「搜直播间」——直播间只作为 entity 的补充字段。

package bili

import (
	"context"

	"mygo-host/platform"
)

func searchOps(c *client) platform.Ops {
	return platform.SearchOps(platform.SearchSpec{
		Scopes: []platform.SearchScope{platform.SearchEntity},
		Search: func(ctx context.Context, p platform.SearchParams) (platform.FetchPage, error) {
			items, err := c.searchBiliAnchors(ctx, p.Keyword, p.Page)
			return platform.FetchPage{Items: items}, err
		},
	})
}
