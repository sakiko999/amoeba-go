// douyin 直播发现渠道:热门、分区房间与分区目录。

package douyin

import (
	"context"
	"fmt"
	"strings"

	"mygo-host/platform"
)

func channels(sc *platform.ServiceContext) []platform.DataChannel {
	return []platform.DataChannel{
		hotChannel(sc),
		categoryChannel(sc),
		categoriesChannel(sc),
		liveChannel(sc),
		userVideoChannel(sc),
		userSocialChannel(sc),
	}
}

func hotChannel(sc *platform.ServiceContext) platform.DataChannel {
	return platform.MakeChannel(platform.ChannelSpec{
		Key:         "live:douyin:hot",
		Name:        "抖音直播热门",
		Kind:        platform.KindLive,
		DefaultInfo: platform.SourceInfo{},
		Pageable:    &platform.PageableSpec{First: 2, Step: 1},
		FetchPage: func(ctx context.Context, _ platform.SourceInfo, page int) (platform.PageItems, error) {
			items, err := fetchLiveRooms(ctx, sc, "live:douyin:hot", "720", "1", page)
			return platform.PageItems{Items: items, HasMore: platform.Bool(len(items) > 0)}, err
		},
	})
}

func categoryChannel(sc *platform.ServiceContext) platform.DataChannel {
	return platform.MakeChannel(platform.ChannelSpec{
		Key:  "live:douyin:category",
		Name: "抖音分区直播",
		Kind: platform.KindLive,
		InfoTpl: []platform.SourceInfoField{
			{Key: "partition", Label: "分区 ID(从分区列表进入)", Required: platform.Bool(true)},
			{Key: "partitionType", Label: "分区类型(顶层 4 / 子分区 1)", Required: platform.Bool(true)},
		},
		Pageable: &platform.PageableSpec{First: 2, Step: 1},
		FetchPage: func(ctx context.Context, info platform.SourceInfo, page int) (platform.PageItems, error) {
			partition := strings.TrimSpace(info["partition"])
			partitionType := strings.TrimSpace(info["partitionType"])
			items, err := fetchLiveRooms(ctx, sc, "live:douyin:category", partition, partitionType, page)
			return platform.PageItems{Items: items, HasMore: platform.Bool(len(items) > 0)}, err
		},
	})
}

func categoriesChannel(sc *platform.ServiceContext) platform.DataChannel {
	return platform.MakeChannel(platform.ChannelSpec{
		Key:         "live:douyin:categories",
		Name:        "抖音分区列表",
		Kind:        platform.KindCategory,
		DefaultInfo: platform.SourceInfo{},
		FetchPage: func(ctx context.Context, _ platform.SourceInfo, _ int) (platform.PageItems, error) {
			fetchedAt := sc.NowMs()
			tree, err := fetchDouyinCategories(ctx, sc)
			if err != nil {
				return platform.PageItems{}, fmt.Errorf("获取抖音分区失败: %w", err)
			}
			return platform.PageItems{Items: douyinCategoryItems("live:douyin:categories", fetchedAt, tree)}, nil
		},
	})
}
