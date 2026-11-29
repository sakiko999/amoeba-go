// douyu search op:仅 entity=搜主播(searchAnchors,结果自带 LiveStatus)。
// 与渠道形态(live:douyu:anchor)并存;不提供独立「搜房间」。

package douyu

import (
	"context"

	"mygo-host/platform"
)

func searchOps(sc *platform.ServiceContext) platform.Ops {
	return platform.SearchOps(platform.SearchSpec{
		Scopes: []platform.SearchScope{platform.SearchEntity},
		Search: func(ctx context.Context, p platform.SearchParams) (platform.FetchPage, error) {
			items, err := searchAnchors(ctx, sc, p.Keyword, p.Page, p.PageSize)
			return platform.FetchPage{Items: items}, err
		},
	})
}
