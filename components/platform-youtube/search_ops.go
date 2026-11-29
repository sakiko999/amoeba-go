// youtube search op:仅 entity=搜频道(searchYouTubeChannels)。
// 直播信息作为 entity 的补充字段,不提供独立「搜直播间」。

package youtube

import (
	"context"

	"mygo-host/platform"
)

func searchOps(sc *platform.ServiceContext) platform.Ops {
	return platform.SearchOps(platform.SearchSpec{
		Scopes: []platform.SearchScope{platform.SearchEntity},
		Search: func(ctx context.Context, p platform.SearchParams) (platform.FetchPage, error) {
			hits, err := searchYouTubeChannels(ctx, sc, p.Keyword)
			if err != nil {
				return platform.FetchPage{}, err
			}
			return platform.FetchPage{Items: channelHitsToItems("youtube:user", hits, sc.NowMs())}, nil
		},
	})
}
