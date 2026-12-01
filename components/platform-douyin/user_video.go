// douyin:user_video —— 抖音个人投稿渠道(video,max_cursor 游标翻页)。
// 主路径走签名 HTTP GET /aweme/v1/web/aweme/post/;首页遇风控/空包且有载具时
// 回退到浏览器打开用户主页被动捕获接口响应;跳过无可用视频流的纯图文作品。

package douyin

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"mygo-host/platform"
)

const (
	userVideoChannelKey  = "douyin:user_video"
	userSocialChannelKey = "douyin:user_social"
	userVideoPageSize    = "18"
)

var (
	userPostAPI    = "https://www.douyin.com/aweme/v1/web/aweme/post/"
	videoDetailAPI = "https://www.douyin.com/aweme/v1/web/aweme/detail/"
)

type userVideoChannelDef struct {
	sc         *platform.ServiceContext
	socialMode bool
}

func userVideoChannel(sc *platform.ServiceContext) platform.DataChannel {
	return &userVideoChannelDef{sc: sc}
}

func userSocialChannel(sc *platform.ServiceContext) platform.DataChannel {
	return &userVideoChannelDef{sc: sc, socialMode: true}
}

func (c *userVideoChannelDef) Key() string {
	if c.socialMode {
		return userSocialChannelKey
	}
	return userVideoChannelKey
}
func (c *userVideoChannelDef) Name() string {
	if c.socialMode {
		return "抖音用户作品（视频与图文）"
	}
	return "抖音个人投稿"
}
func (c *userVideoChannelDef) Kind() platform.Kind {
	if c.socialMode {
		return platform.KindSocial
	}
	return platform.KindVideo
}
func (c *userVideoChannelDef) SourceInfoTpl() []platform.SourceInfoField {
	return []platform.SourceInfoField{
		{Key: "secUid", Label: "用户 sec_uid", Required: platform.Bool(true)},
	}
}
func (c *userVideoChannelDef) DefaultInfo() platform.SourceInfo { return nil }
func (c *userVideoChannelDef) GetSource(info platform.SourceInfo) platform.DataSource {
	return &userVideoSource{
		sc:         c.sc,
		secUID:     strings.TrimSpace(info["secUid"]),
		sessionKey: strings.TrimSpace(info["sessionKey"]),
		socialMode: c.socialMode,
	}
}

type userVideoSource struct {
	sc         *platform.ServiceContext
	secUID     string
	sessionKey string
	socialMode bool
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

func douyinFetchMode(sc *platform.ServiceContext) platform.FetchMode {
	if sc == nil {
		return platform.FetchModeHTTP
	}
	return sc.Settings.PlatformFetchMode("douyin", platform.FetchModeHTTP)
}

func (s *userVideoSource) FetchMore(ctx context.Context, cursor string, _ int) (platform.FetchPage, error) {
	if s.secUID == "" {
		return platform.FetchPage{}, errors.New("douyin 需要 secUid")
	}
	cursor = strings.TrimSpace(cursor)
	if douyinFetchMode(s.sc) == platform.FetchModeBrowser {
		return s.fetchMoreBrowser(ctx, cursor)
	}
	if strings.HasPrefix(cursor, douyinBrowserCursorPrefix) {
		return platform.FetchPage{}, errors.New("抖音当前已设为 HTTP 方案，请刷新主页重新加载")
	}
	resp, err := fetchUserPostsHTTP(ctx, s.sc, s.secUID, cursor)
	if err != nil {
		return platform.FetchPage{}, err
	}
	return mapAwemePostPage(s.sc, resp, cursor, s.socialMode), nil
}

func (s *userVideoSource) fetchMoreBrowser(ctx context.Context, cursor string) (platform.FetchPage, error) {
	if s.sc.Browser == nil {
		return platform.FetchPage{}, fmt.Errorf("%w: 抖音当前已设为浏览器载具方案", platform.ErrBrowserUnavailable)
	}
	if strings.HasPrefix(cursor, douyinBrowserCursorPrefix) {
		bs, ok := s.sc.Browser.(platform.BrowserSession)
		if !ok {
			return platform.FetchPage{}, fmt.Errorf("%w: 当前浏览器载具不支持会话滚动翻页", platform.ErrBrowserUnavailable)
		}
		startIdx, err := strconv.Atoi(strings.TrimPrefix(cursor, douyinBrowserCursorPrefix))
		if err != nil || startIdx < 0 {
			startIdx = 0
		}
		key := s.sessionKey
		if key == "" {
			key = "douyin:user_video:" + s.secUID
		}
		return fetchMoreUserPostsSession(ctx, s.sc, bs, key, s.secUID, startIdx, s.socialMode)
	}
	if s.sessionKey != "" {
		if bs, ok := s.sc.Browser.(platform.BrowserSession); ok {
			return captureUserPostsSession(ctx, s.sc, bs, s.sessionKey, s.secUID, s.socialMode)
		}
	}
	resp, err := captureUserPostsInBrowser(ctx, s.sc, s.secUID)
	if err != nil {
		return platform.FetchPage{}, err
	}
	return mapAwemePostPage(s.sc, resp, cursor, s.socialMode), nil
}

func mapAwemePostPage(sc *platform.ServiceContext, resp awemePostResp, cursor string, socialMode bool) platform.FetchPage {
	items := make([]platform.Item, 0, len(resp.AwemeList))
	fetchedAt := sc.NowMs()
	for _, aweme := range resp.AwemeList {
		if aweme.AwemeID == "" {
			continue
		}
		if socialMode {
			if item, ok := mapAwemeSocialItem(aweme, fetchedAt); ok {
				items = append(items, item)
			}
			continue
		}
		streams := extractAwemeStreams(aweme)
		if len(streams) == 0 {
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
	return page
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
	return firstHTTPSURL(u.URLList)
}

func firstHTTPSURL(urls []string) string {
	fallback := ""
	for _, raw := range urls {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		if strings.HasPrefix(raw, "https://") {
			return raw
		}
		if strings.HasPrefix(raw, "http://") {
			return "https://" + raw[7:]
		}
		if fallback == "" {
			fallback = raw
		}
	}
	return fallback
}

func mapAwemeSocialItem(a awemeRaw, fetchedAt int64) (platform.Item, bool) {
	if len(a.Images) > 0 || a.AwemeType == 68 {
		return mapAwemeNoteItem(a, fetchedAt)
	}
	streams := extractAwemeStreams(a)
	if len(streams) == 0 {
		return platform.Item{}, false
	}
	videoStreamCache.put(a.AwemeID, streams, fetchedAt)
	item := mapAwemeItem(a, fetchedAt)
	item.SourceID = userSocialChannelKey
	item.Kind = platform.KindSocial
	item.HasVideo = platform.Bool(true)
	item.Video = platform.Str(streams[0].URL)
	if desc := strings.TrimSpace(a.Desc); desc != "" {
		item.Content = platform.Str(desc)
	}
	applyAwemeSocialStats(&item, a.Statistics)
	if thumb := pickAwemeCover(a.Video); thumb != "" {
		cover := platform.SocialImage{URL: thumb}
		w, h := videoDimensions(a.Video)
		if w > 0 && h > 0 {
			cover.Width = platform.Int(w)
			cover.Height = platform.Int(h)
		}
		item.Images = []platform.SocialImage{cover}
	}
	return item, true
}

func mapAwemeNoteItem(a awemeRaw, fetchedAt int64) (platform.Item, bool) {
	imgs := make([]platform.SocialImage, 0, len(a.Images))
	for _, rawImg := range a.Images {
		u := firstHTTPSURL(rawImg.URLList)
		if u == "" {
			continue
		}
		si := platform.SocialImage{URL: u}
		if rawImg.Width > 0 {
			si.Width = platform.Int(rawImg.Width)
		}
		if rawImg.Height > 0 {
			si.Height = platform.Int(rawImg.Height)
		}
		if rawImg.Video != nil {
			if liveStreams := extractAwemeStreams(awemeRaw{Video: rawImg.Video}); len(liveStreams) > 0 {
				si.LiveVideo = platform.Str(liveStreams[0].URL)
			}
		}
		imgs = append(imgs, si)
	}
	if len(imgs) == 0 {
		return platform.Item{}, false
	}
	desc := strings.TrimSpace(a.Desc)
	title := cleanAwemeTitle(desc, a.AwemeID)
	if desc == "" {
		title = "抖音图文 " + a.AwemeID
	}
	item := platform.Item{
		ID:        "douyin:note:" + a.AwemeID,
		SourceID:  userSocialChannelKey,
		Kind:      platform.KindSocial,
		Title:     title,
		URL:       platform.Str("https://www.douyin.com/note/" + a.AwemeID),
		Content:   platform.StrOmit(desc),
		Thumbnail: platform.Str(imgs[0].URL),
		Images:    imgs,
		FetchedAt: fetchedAt,
	}
	if a.CreateTime > 0 {
		item.PublishedAt = platform.Int64(a.CreateTime * 1000)
	}
	if a.Author != nil {
		item.Author = &platform.Author{
			Name:   strings.TrimSpace(a.Author.Nickname),
			Handle: platform.StrOmit(strings.TrimSpace(a.Author.SecUID)),
			Avatar: platform.StrOmit(firstURLStruct(a.Author.AvatarThumb)),
		}
	}
	applyAwemeSocialStats(&item, a.Statistics)
	if a.Music != nil {
		if audioURL := firstURLStruct(a.Music.PlayURL); audioURL != "" {
			item.Audio = platform.Str(audioURL)
			item.AudioTitle = platform.StrOmit(formatMusicTitle(a.Music))
		}
	}
	return item, true
}

func applyAwemeSocialStats(item *platform.Item, st *awemeStats) {
	if st == nil {
		return
	}
	if st.DiggCount > 0 {
		item.Likes = platform.Int(int(st.DiggCount))
	}
	if st.CommentCount > 0 {
		item.Replies = platform.Int(int(st.CommentCount))
	}
	if st.ShareCount > 0 {
		item.Reposts = platform.Int(int(st.ShareCount))
	}
}

func videoDimensions(v *awemeVideo) (int, int) {
	if v == nil {
		return 0, 0
	}
	if v.Width > 0 && v.Height > 0 {
		return v.Width, v.Height
	}
	if v.PlayAddr != nil && v.PlayAddr.Width > 0 && v.PlayAddr.Height > 0 {
		return v.PlayAddr.Width, v.PlayAddr.Height
	}
	for _, b := range v.BitRate {
		if b.PlayAddr != nil && b.PlayAddr.Width > 0 && b.PlayAddr.Height > 0 {
			return b.PlayAddr.Width, b.PlayAddr.Height
		}
	}
	return 0, 0
}

func formatMusicTitle(m *awemeMusicRaw) string {
	title := strings.TrimSpace(m.Title)
	author := strings.TrimSpace(m.Author)
	switch {
	case title != "" && author != "":
		return title + " - " + author
	case title != "":
		return title
	default:
		return author
	}
}
