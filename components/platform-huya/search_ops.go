// huya search op:仅 entity=搜主播(searchAnchors,rows 服务端封顶 50、start
// 语义怪异故不接翻页;结果自带 liveStatus 直播补充信息)。不提供独立「搜房间」。

package huya

import (
	"context"

	"mygo-host/platform"
)

func searchOps(sc *platform.ServiceContext) platform.Ops {
	return platform.SearchOps(platform.SearchSpec{
		Scopes: []platform.SearchScope{platform.SearchEntity},
		Search: func(ctx context.Context, p platform.SearchParams) (platform.FetchPage, error) {
			items, err := searchAnchors(ctx, sc, p.Keyword, p.PageSize)
			return platform.FetchPage{Items: items}, err
		},
	})
}
