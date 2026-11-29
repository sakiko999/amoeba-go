// twitch search op:仅 entity=搜频道;命中结果自带 stream 状态与观看数,
// 直播信息作为 entity 的补充字段,不提供独立「搜直播间」。

package twitch

import (
	"context"

	"mygo-host/platform"
)

func searchOps(sc *platform.ServiceContext) platform.Ops {
	return platform.SearchOps(platform.SearchSpec{
		Scopes: []platform.SearchScope{platform.SearchEntity},
		Search: func(ctx context.Context, p platform.SearchParams) (platform.FetchPage, error) {
			hits, err := searchTwitchChannels(ctx, sc, p.Keyword)
			if err != nil {
				return platform.FetchPage{}, err
			}
			now := sc.NowMs()
			items := make([]platform.Item, 0, len(hits))
			for _, hit := range hits {
				items = append(items, searchItem(hit, now))
			}
			return platform.FetchPage{Items: items}, nil
		},
	})
}
