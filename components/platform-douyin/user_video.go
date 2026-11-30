// douyin:user_video —— 抖音个人投稿渠道(video,max_cursor 游标翻页)。
// 主路径走签名 HTTP GET /aweme/v1/web/aweme/post/;首页遇风控/空包且有载具时
// 回退到浏览器打开用户主页被动捕获接口响应;跳过无可用视频流的纯图文作品。

package douyin

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"mygo-host/platform"
)

const (
	userVideoChannelKey = "douyin:user_video"
	userVideoPageSize   = "18"
)

var (
	userPostAPI    = "https://www.douyin.com/aweme/v1/web/aweme/post/"
	videoDetailAPI = "https://www.douyin.com/aweme/v1/web/aweme/detail/"
)

type userVideoChannelDef struct {
	sc *platform.ServiceContext
}

func userVideoChannel(sc *platform.ServiceContext) platform.DataChannel {
	return &userVideoChannelDef{sc: sc}
}

func (c *userVideoChannelDef) Key() string         { return userVideoChannelKey }
func (c *userVideoChannelDef) Name() string        { return "抖音个人投稿" }
func (c *userVideoChannelDef) Kind() platform.Kind { return platform.KindVideo }
func (c *userVideoChannelDef) SourceInfoTpl() []platform.SourceInfoField {
	return []platform.SourceInfoField{
		{Key: "secUid", Label: "用户 sec_uid", Required: platform.Bool(true)},
	}
}
func (c *userVideoChannelDef) DefaultInfo() platform.SourceInfo { return nil }
func (c *userVideoChannelDef) GetSource(info platform.SourceInfo) platform.DataSource {
	return &userVideoSource{sc: c.sc, secUID: strings.TrimSpace(info["secUid"])}
}

type userVideoSource struct {
	sc     *platform.ServiceContext
	secUID string
}

func (s *userVideoSource) Fetch(ctx context.Context) (platform.FetchResult, error) {
	page, err := s.FetchMore(ctx, "", 0)
	if err != nil {
		return platform.FetchResult{}, err
	}
	return platform.FetchResult{
		Items:   page.Items,
		Total:   page.Total,
		Cursor:  page.Cursor,
		HasMore: page.HasMore,
	}, nil
}

func (s *userVideoSource) FetchMore(ctx context.Context, cursor string, _ int) (platform.FetchPage, error) {
	if s.secUID == "" {
		return platform.FetchPage{}, errors.New("douyin:user_video 需要 secUid")
	}
	return fetchUserPosts(ctx, s.sc, s.secUID, strings.TrimSpace(cursor))
}

func fetchUserPosts(ctx context.Context, sc *platform.ServiceContext, secUID, cursor string) (platform.FetchPage, error) {
	resp, httpErr := fetchUserPostsHTTP(ctx, sc, secUID, cursor)
	if httpErr != nil && (cursor == "" || cursor == "0") && sc.Browser != nil {
		captured, capErr := captureUserPostsInBrowser(ctx, sc, secUID)
		if capErr == nil {
			resp = captured
			httpErr = nil
		} else {
			return platform.FetchPage{}, capErr
		}
	}
	if httpErr != nil {
		return platform.FetchPage{}, httpErr
	}
	items := make([]platform.Item, 0, len(resp.AwemeList))
	fetchedAt := sc.NowMs()
	for _, aweme := range resp.AwemeList {
		streams := extractAwemeStreams(aweme)
		if aweme.AwemeID == "" || len(streams) == 0 {
			continue
		}
		videoStreamCache.put(aweme.AwemeID, streams, fetchedAt)
		items = append(items, mapAwemeItem(aweme, fetchedAt))
	}
	nextCursor := strings.TrimSpace(platform.JSString(resp.MaxCursor))
	hasMore := resp.HasMore == 1 && nextCursor != "" && nextCursor != cursor
	page := platform.FetchPage{
		Items:   items,
		HasMore: platform.Bool(hasMore),
	}
	if hasMore {
		page.Cursor = platform.Str(nextCursor)
	}
	return page, nil
}

func fetchUserPostsHTTP(ctx context.Context, sc *platform.ServiceContext, secUID, cursor string) (awemePostResp, error) {
	rawURL := userPostAPI + "?" + userPostParams(secUID, cursor)
	referer := douyinOrigin + "/user/" + secUID
	var data awemePostResp
	if err := fetchDouyinSignedJSON(ctx, sc, rawURL, referer, "抖音投稿列表", &data); err != nil {
		return awemePostResp{}, err
	}
	if code, ok := platform.JSNumber(data.StatusCode); ok && code != 0 {
		return awemePostResp{}, fmt.Errorf("抖音投稿列表不可用: %s(code %s)", platform.JSString(data.StatusMsg), platform.JSString(data.StatusCode))
	}
	return data, nil
}

func captureUserPostsInBrowser(ctx context.Context, sc *platform.ServiceContext, secUID string) (awemePostResp, error) {
	var captured []platform.CapturedResponse
	var hasLogin bool
	err := sc.Browser.Do(ctx, douyinOrigin, func(page platform.BrowserPage) error {
		if cookies, cErr := page.Cookies(ctx, douyinOrigin); cErr == nil && cookies["sessionid"] != "" {
			hasLogin = true
		}
		var capErr error
		captured, capErr = page.CaptureNavigate(ctx, douyinOrigin+"/user/"+secUID, isUserPostAPI, captureIdle, captureTimeout)
		return capErr
	})
	closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), closeTimeout)
	defer cancel()
	if closeErr := sc.Browser.CloseTab(closeCtx, douyinOrigin); closeErr != nil {
		sc.Log("douyin: 关闭个人主页失败: %v", closeErr)
	}
	if err != nil {
		return awemePostResp{}, err
	}
	for i := len(captured) - 1; i >= 0; i-- {
		var data awemePostResp
		if platform.UnmarshalJSON(platform.RawJSON(captured[i].Body), &data) != nil {
			continue
		}
		if code, ok := platform.JSNumber(data.StatusCode); ok && code != 0 {
			continue
		}
		if len(data.AwemeList) > 0 || data.MaxCursor != nil {
			return data, nil
		}
	}
	if !hasLogin {
		return awemePostResp{}, errors.New("抖音个人投稿需要登录态或被风控拦截,请先在「登录态与密钥」页扫码登录抖音")
	}
	return awemePostResp{}, errors.New("抖音个人投稿未捕获到有效响应(可能被风控拦截或暂无投稿)")
}

func userPostParams(secUID, cursor string) string {
	if cursor == "" {
		cursor = "0"
	}
	params := url.Values{}
	for _, kv := range [][2]string{
		{"device_platform", "webapp"},
		{"aid", "6383"},
		{"channel", "channel_pc_web"},
		{"sec_user_id", secUID},
		{"max_cursor", cursor},
		{"count", userVideoPageSize},
		{"locate_query", "false"},
		{"show_live_replay_strategy", "1"},
		{"need_time_list", "1"},
		{"time_list_query", "0"},
		{"whale_cut_token", ""},
		{"cut_version", "1"},
		{"publish_video_strategy_type", "2"},
		{"pc_client_type", "1"},
		{"version_code", "170400"},
		{"version_name", "17.4.0"},
		{"cookie_enabled", "true"},
		{"platform", "PC"},
	} {
		params.Set(kv[0], kv[1])
	}
	return params.Encode()
}

func isUserPostAPI(u *url.URL) bool {
	return isDouyinHost(u) && strings.Contains(u.Path, "/aweme/v1/web/aweme/post")
}

func isDouyinHost(u *url.URL) bool {
	if u == nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "douyin.com" || strings.HasSuffix(host, ".douyin.com")
}

func mapAwemeItem(a awemeRaw, fetchedAt int64) platform.Item {
	title := cleanAwemeTitle(a.Desc, a.AwemeID)
	item := platform.Item{
		ID:        "douyin:video:" + a.AwemeID,
		SourceID:  userVideoChannelKey,
		Kind:      platform.KindVideo,
		Title:     title,
		URL:       platform.Str("https://www.douyin.com/video/" + a.AwemeID),
		FetchedAt: fetchedAt,
	}
	if thumb := pickAwemeCover(a.Video); thumb != "" {
		item.Thumbnail = platform.Str(thumb)
		item.Poster = platform.Str(thumb)
	}
	durationMs := a.Duration
	if durationMs <= 0 && a.Video != nil {
		durationMs = a.Video.Duration
	}
	if sec := durationMs / 1000; sec > 0 {
		item.Duration = platform.Float64(float64(sec))
		item.DurationSec = platform.Int(int(sec))
	}
	if a.CreateTime > 0 {
		item.PublishedAt = platform.Int64(a.CreateTime * 1000)
	}
	if summary := formatAwemeStats(a.Statistics); summary != "" {
		item.Summary = platform.Str(summary)
	}
	if a.Author != nil {
		item.Author = &platform.Author{
			Name:   strings.TrimSpace(a.Author.Nickname),
			Handle: platform.StrOmit(strings.TrimSpace(a.Author.SecUID)),
			Avatar: platform.StrOmit(firstURLStruct(a.Author.AvatarThumb)),
		}
	}
	return item
}

func cleanAwemeTitle(desc, awemeID string) string {
	fields := strings.Fields(desc)
	if len(fields) == 0 {
		return "抖音视频 " + awemeID
	}
	return strings.Join(fields, " ")
}

func formatAwemeStats(st *awemeStats) string {
	if st == nil {
		return ""
	}
	parts := make([]string, 0, 2)
	if st.DiggCount > 0 {
		parts = append(parts, formatCount(float64(st.DiggCount))+" 赞")
	}
	if st.CommentCount > 0 {
		parts = append(parts, formatCount(float64(st.CommentCount))+" 评论")
	}
	return strings.Join(parts, " · ")
}

func pickAwemeCover(v *awemeVideo) string {
	if v == nil {
		return ""
	}
	for _, img := range []*awemeURL{v.Cover, v.OriginCover, v.DynamicCover} {
		if u := firstURLStruct(img); u != "" {
			return u
		}
	}
	return ""
}

func firstURLStruct(u *awemeURL) string {
	if u == nil {
		return ""
	}
	for _, raw := range u.URLList {
		raw = strings.TrimSpace(raw)
		if raw != "" {
			return raw
		}
	}
	return ""
}
