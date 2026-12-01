// weibo:user —— 微博用户动态渠道（social，页码 + since_id 组合游标翻页）。
// 优先带登录态 cookie 请求 weibo.com/ajax/statuses/mymblog；未登录或 HTTP 受限且
// 有载具时，首页回退浏览器打开用户主页并被动捕获接口响应。

package weibo

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"mygo-host/platform"
)

const weiboUserChannelKey = "weibo:user"

var (
	weiboUserFeedAPI = "https://weibo.com/ajax/statuses/mymblog"
	weiboWebOrigin   = "https://weibo.com"
	weiboWebHostRe   = regexp.MustCompile(`(^|\.)weibo\.com$`)
	htmlTagRe        = regexp.MustCompile(`<[^>]+>`)
)

type weiboFeedResp struct {
	OK   any            `json:"ok"`
	Msg  string         `json:"msg"`
	Data *weiboFeedData `json:"data"`
}

type weiboFeedData struct {
	SinceID any         `json:"since_id"`
	List    []weiboPost `json:"list"`
}

type weiboPost struct {
	IDStr           string          `json:"idstr"`
	ID              any             `json:"id"`
	MblogID         string          `json:"mblogid"`
	CreatedAt       string          `json:"created_at"`
	TextRaw         string          `json:"text_raw"`
	Text            string          `json:"text"`
	IsLongText      bool            `json:"isLongText"`
	AttitudesCount  any             `json:"attitudes_count"`
	RepostsCount    any             `json:"reposts_count"`
	CommentsCount   any             `json:"comments_count"`
	PicIDs          []string        `json:"pic_ids"`
	PicInfos        json.RawMessage `json:"pic_infos"`
	User            *weiboPostUser  `json:"user"`
	PageInfo        json.RawMessage `json:"page_info"`
	RetweetedStatus *weiboPost      `json:"retweeted_status"`
}

type weiboPostUser struct {
	ID            any    `json:"id"`
	ScreenName    string `json:"screen_name"`
	AvatarHD      string `json:"avatar_hd"`
	AvatarLarge   string `json:"avatar_large"`
	ProfileImage  string `json:"profile_image_url"`
}

type weiboPicInfo struct {
	Large    *weiboPicVariant `json:"large"`
	Original *weiboPicVariant `json:"original"`
	Bmiddle  *weiboPicVariant `json:"bmiddle"`
	Video    any              `json:"video"`
}

type weiboPicVariant struct {
	URL    string `json:"url"`
	Width  any    `json:"width"`
	Height any    `json:"height"`
}

// page_info / page_pic / media_info 在转发或外链卡片中可能返回数字或空数组 []，按动态类型容错解析。
type weiboPageInfo struct {
	ObjectType any             `json:"object_type"`
	Type       any             `json:"type"`
	PagePic    any             `json:"page_pic"`
	MediaInfo  json.RawMessage `json:"media_info"`
}

type userFeedChannelDef struct{ sc *platform.ServiceContext }

func channels(sc *platform.ServiceContext) []platform.DataChannel {
	return []platform.DataChannel{&userFeedChannelDef{sc: sc}, &detailChannelDef{sc: sc}}
}

func (c *userFeedChannelDef) Key() string         { return weiboUserChannelKey }
func (c *userFeedChannelDef) Name() string        { return "微博用户动态" }
func (c *userFeedChannelDef) Kind() platform.Kind { return platform.KindSocial }
func (c *userFeedChannelDef) SourceInfoTpl() []platform.SourceInfoField {
	return []platform.SourceInfoField{
		{Key: "uid", Label: "微博用户 UID", Required: platform.Bool(true)},
	}
}
func (c *userFeedChannelDef) DefaultInfo() platform.SourceInfo { return nil }
func (c *userFeedChannelDef) GetSource(info platform.SourceInfo) platform.DataSource {
	return &userFeedSource{
		sc:         c.sc,
		uid:        strings.TrimSpace(info["uid"]),
		sessionKey: strings.TrimSpace(info["sessionKey"]),
	}
}

type userFeedSource struct {
	sc         *platform.ServiceContext
	uid        string
	sessionKey string
}

func weiboFetchMode(sc *platform.ServiceContext) platform.FetchMode {
	if sc == nil {
		return platform.FetchModeHTTP
	}
	return sc.Settings.PlatformFetchMode("weibo", platform.FetchModeHTTP)
}

func (s *userFeedSource) Fetch(ctx context.Context) (platform.FetchResult, error) {
	page, err := s.FetchMore(ctx, "", 0)
	if err != nil {
		return platform.FetchResult{}, err
	}
	return platform.FetchResult{
		Items:   page.Items,
		Cursor:  page.Cursor,
		HasMore: page.HasMore,
	}, nil
}

func (s *userFeedSource) FetchMore(ctx context.Context, cursor string, _ int) (platform.FetchPage, error) {
	if s.uid == "" {
		return platform.FetchPage{}, errors.New("weibo:user 需要 uid")
	}
	cursor = strings.TrimSpace(cursor)
	if weiboFetchMode(s.sc) == platform.FetchModeBrowser {
		return s.fetchMoreBrowser(ctx, cursor)
	}
	if strings.HasPrefix(cursor, weiboBrowserCursorPrefix) {
		return platform.FetchPage{}, errors.New("微博当前已设为 HTTP 方案，请刷新主页重新加载")
	}
	pageNum, sinceID := parseWeiboCursor(cursor)
	data, err := fetchWeiboUserFeedHTTP(ctx, s.sc, s.uid, pageNum, sinceID)
	if err != nil {
		return platform.FetchPage{}, err
	}
	return mapWeiboFeedPage(s.sc, s.uid, pageNum, data), nil
}

func (s *userFeedSource) fetchMoreBrowser(ctx context.Context, cursor string) (platform.FetchPage, error) {
	if s.sc.Browser == nil {
		return platform.FetchPage{}, fmt.Errorf("%w: 微博当前已设为浏览器载具方案", platform.ErrBrowserUnavailable)
	}
	if strings.HasPrefix(cursor, weiboBrowserCursorPrefix) {
		bs, ok := s.sc.Browser.(platform.BrowserSession)
		if !ok {
			return platform.FetchPage{}, fmt.Errorf("%w: 当前浏览器载具不支持会话滚动翻页", platform.ErrBrowserUnavailable)
		}
		startIdx, err := strconv.Atoi(strings.TrimPrefix(cursor, weiboBrowserCursorPrefix))
		if err != nil || startIdx < 0 {
			startIdx = 0
		}
		key := s.sessionKey
		if key == "" {
			key = "weibo:user:" + s.uid
		}
		return fetchMoreWeiboPostsSession(ctx, s.sc, bs, key, s.uid, startIdx)
	}
	if s.sessionKey != "" {
		if bs, ok := s.sc.Browser.(platform.BrowserSession); ok {
			return captureWeiboPostsSession(ctx, s.sc, bs, s.sessionKey, s.uid)
		}
	}
	data, err := captureWeiboPostsInBrowser(ctx, s.sc, s.uid)
	if err != nil {
		return platform.FetchPage{}, err
	}
	return mapWeiboFeedPage(s.sc, s.uid, 1, data), nil
}

func mapWeiboFeedPage(sc *platform.ServiceContext, uid string, pageNum int, data *weiboFeedData) platform.FetchPage {
	fetchedAt := sc.NowMs()
	items := make([]platform.Item, 0, len(data.List))
	for _, post := range data.List {
		items = append(items, mapWeiboPost(uid, post, fetchedAt))
	}
	nextSince := strings.TrimSpace(platform.JSString(data.SinceID))
	if nextSince == "0" {
		nextSince = ""
	}
	hasMore := nextSince != "" && len(data.List) > 0
	res := platform.FetchPage{Items: items, HasMore: platform.Bool(hasMore)}
	if hasMore {
		res.Cursor = platform.Str(fmt.Sprintf("%d:%s", pageNum+1, nextSince))
	}
	return res
}

func parseWeiboCursor(cursor string) (int, string) {
	if cursor == "" {
		return 1, ""
	}
	pageStr, sinceID, _ := strings.Cut(cursor, ":")
	n, err := strconv.Atoi(pageStr)
	if err != nil || n < 1 {
		return 1, strings.TrimSpace(cursor)
	}
	return n, strings.TrimSpace(sinceID)
}

func fetchWeiboUserFeedHTTP(ctx context.Context, sc *platform.ServiceContext, uid string, pageNum int, sinceID string) (*weiboFeedData, error) {
	var baseCookie string
	if sc.Creds != nil {
		baseCookie, _ = sc.Creds.ResolveCookie(nil, "weibo")
	}
	if baseCookie == "" || sc.HTTP == nil {
		return nil, errors.New("微博动态需要登录态：请到「登录态与密钥」页扫码登录微博（dev 模式需加 -anon=false）")
	}
	data, riskRetry, err := fetchWeiboPostsHTTP(ctx, sc, uid, pageNum, sinceID, baseCookie)
	if err != nil && riskRetry {
		invalidateWebSession(baseCookie)
		data, _, err = fetchWeiboPostsHTTP(ctx, sc, uid, pageNum, sinceID, baseCookie)
	}
	if err != nil {
		return nil, fmt.Errorf("微博动态加载失败（%w）：如凭证过期请到「登录态与密钥」重新扫码登录", err)
	}
	return data, nil
}

func fetchWeiboPostsHTTP(ctx context.Context, sc *platform.ServiceContext, uid string, pageNum int, sinceID, baseCookie string) (*weiboFeedData, bool, error) {
	cookie, xsrf, err := warmWeiboWebSession(ctx, sc, uid, baseCookie)
	if err != nil && cookie == "" {
		return nil, false, err
	}
	q := url.Values{
		"uid":     {uid},
		"page":    {strconv.Itoa(pageNum)},
		"feature": {"0"},
	}
	if sinceID != "" {
		q.Set("since_id", sinceID)
	}
	res, err := sc.HTTP.Do(ctx, platform.Request{
		URL:     weiboUserFeedAPI + "?" + q.Encode(),
		Headers: weiboAjaxHeaders(uid, cookie, xsrf),
	})
	if err != nil {
		return nil, false, err
	}
	if res.Status < 200 || res.Status >= 300 {
		return nil, false, fmt.Errorf("HTTP %d", res.Status)
	}
	var body weiboFeedResp
	if err := json.Unmarshal([]byte(res.Body), &body); err != nil {
		return nil, false, err
	}
	if okVal, hasOK := platform.JSNumber(body.OK); !hasOK || okVal != 1 || body.Data == nil {
		msg := body.Msg
		if msg == "" {
			msg = "ok=" + platform.JSString(body.OK)
		}
		return nil, okVal == -100, errors.New(msg)
	}
	return body.Data, false, nil
}

func captureWeiboPostsInBrowser(ctx context.Context, sc *platform.ServiceContext, uid string) (*weiboFeedData, error) {
	var captured []platform.CapturedResponse
	err := sc.Browser.Do(ctx, weiboWebOrigin, func(page platform.BrowserPage) error {
		var capErr error
		captured, capErr = page.CaptureNavigate(ctx, weiboWebOrigin+"/u/"+uid, isWeiboUserFeedAPI, captureIdle, captureTimeout)
		return capErr
	})
	closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), closeTimeout)
	defer cancel()
	if closeErr := sc.Browser.CloseTab(closeCtx, weiboWebOrigin); closeErr != nil {
		sc.Log("weibo: 关闭动态页失败: %v", closeErr)
	}
	if err != nil {
		return nil, err
	}
	for i := len(captured) - 1; i >= 0; i-- {
		var body weiboFeedResp
		if json.Unmarshal([]byte(captured[i].Body), &body) != nil {
			continue
		}
		if okVal, hasOK := platform.JSNumber(body.OK); hasOK && okVal == 1 && body.Data != nil {
			return body.Data, nil
		}
	}
	return nil, errors.New("未捕获到微博用户动态响应")
}

func isWeiboUserFeedAPI(u *url.URL) bool {
	return u != nil && weiboWebHostRe.MatchString(strings.ToLower(u.Hostname())) &&
		strings.Contains(u.Path, "/ajax/statuses/mymblog")
}

func mapWeiboPost(profileUID string, p weiboPost, fetchedAt int64) platform.Item {
	idStr := strings.TrimSpace(p.IDStr)
	if idStr == "" {
		idStr = strings.TrimSpace(platform.JSString(p.ID))
	}
	content := postTextOf(p)
	if p.RetweetedStatus != nil {
		rtName := "原博"
		if p.RetweetedStatus.User != nil && p.RetweetedStatus.User.ScreenName != "" {
			rtName = p.RetweetedStatus.User.ScreenName
		}
		if rtText := postTextOf(*p.RetweetedStatus); rtText != "" {
			content += "\n\n转发 @" + rtName + ": " + rtText
		}
	}
	title := runePrefix(strings.Join(strings.Fields(content), " "), 36)
	if title == "" {
		title = "微博动态"
	}
	uid := profileUID
	if p.User != nil {
		if u := strings.TrimSpace(platform.JSString(p.User.ID)); u != "" {
			uid = u
		}
	}
	link := "https://m.weibo.cn/detail/" + idStr
	if p.MblogID != "" && uid != "" {
		link = weiboWebOrigin + "/" + uid + "/" + p.MblogID
	}
	item := platform.Item{
		ID:         "weibo-" + idStr,
		SourceID:   weiboUserChannelKey,
		Kind:       platform.KindSocial,
		Title:      title,
		URL:        platform.Str(link),
		Content:    platform.StrOmit(strings.TrimSpace(content)),
		FetchedAt:  fetchedAt,
	}
	if p.IsLongText || (p.RetweetedStatus != nil && p.RetweetedStatus.IsLongText) {
		item.IsLongText = platform.Bool(true)
	}
	if t, err := time.Parse(time.RubyDate, p.CreatedAt); err == nil {
		item.PublishedAt = platform.Int64(t.UnixMilli())
	}
	if imgs := extractWeiboImages(p); len(imgs) > 0 {
		item.Images = imgs
		item.Thumbnail = platform.Str(imgs[0].URL)
	}
	if pi := videoPageInfoOf(p); pi != nil {
		item.HasVideo = platform.Bool(true)
		item.Video = platform.StrOmit(mediaStreamURL(pi.MediaInfo))
		if item.Thumbnail == nil {
			item.Thumbnail = platform.StrOmit(pagePicURL(pi.PagePic))
		}
	}
	if n, ok := positiveInt(p.AttitudesCount); ok {
		item.Likes = platform.Int(n)
	}
	if n, ok := positiveInt(p.RepostsCount); ok {
		item.Reposts = platform.Int(n)
	}
	if n, ok := positiveInt(p.CommentsCount); ok {
		item.Replies = platform.Int(n)
	}
	if p.User != nil && p.User.ScreenName != "" {
		item.Author = &platform.Author{
			Name:   p.User.ScreenName,
			Avatar: platform.StrOmit(toHTTPS(firstNonEmpty(p.User.AvatarHD, p.User.AvatarLarge, p.User.ProfileImage))),
			Handle: platform.StrOmit(uid),
		}
	}
	return item
}

func extractWeiboImages(p weiboPost) []platform.SocialImage {
	target := &p
	if len(target.PicIDs) == 0 && p.RetweetedStatus != nil {
		target = p.RetweetedStatus
	}
	picInfos := parsePicInfos(target.PicInfos)
	if len(target.PicIDs) == 0 || len(picInfos) == 0 {
		return nil
	}
	imgs := make([]platform.SocialImage, 0, len(target.PicIDs))
	for _, pid := range target.PicIDs {
		info, ok := picInfos[pid]
		if !ok {
			continue
		}
		variant := firstVariant(info.Large, info.Original, info.Bmiddle)
		if variant == nil {
			continue
		}
		u := toHTTPS(variant.URL)
		if u == "" {
			continue
		}
		liveVideo, _ := info.Video.(string)
		img := platform.SocialImage{URL: u, LiveVideo: platform.StrOmit(toHTTPS(liveVideo))}
		if w, ok := positiveInt(variant.Width); ok {
			img.Width = platform.Int(w)
		}
		if h, ok := positiveInt(variant.Height); ok {
			img.Height = platform.Int(h)
		}
		imgs = append(imgs, img)
	}
	return imgs
}

func firstVariant(list ...*weiboPicVariant) *weiboPicVariant {
	for _, v := range list {
		if v != nil && strings.TrimSpace(v.URL) != "" {
			return v
		}
	}
	return nil
}

func postTextOf(p weiboPost) string {
	if s := strings.TrimSpace(p.TextRaw); s != "" {
		return s
	}
	plain := htmlTagRe.ReplaceAllString(p.Text, "")
	return strings.TrimSpace(html.UnescapeString(plain))
}

func runePrefix(s string, maxRunes int) string {
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	return string(runes[:maxRunes]) + "…"
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

func toHTTPS(u string) string {
	u = strings.TrimSpace(u)
	switch {
	case strings.HasPrefix(u, "//"):
		return "https:" + u
	case strings.HasPrefix(u, "http://"):
		return "https://" + u[7:]
	default:
		return u
	}
}

func pagePicURL(v any) string {
	switch pic := v.(type) {
	case string:
		return toHTTPS(pic)
	case map[string]any:
		return toHTTPS(platform.JSString(pic["url"]))
	default:
		return ""
	}
}

func videoPageInfoOf(p weiboPost) *weiboPageInfo {
	for _, candidate := range []json.RawMessage{p.PageInfo} {
		if pi := parseVideoPageInfo(candidate); pi != nil {
			return pi
		}
	}
	if p.RetweetedStatus != nil {
		if pi := parseVideoPageInfo(p.RetweetedStatus.PageInfo); pi != nil {
			return pi
		}
	}
	return nil
}

func parseVideoPageInfo(raw json.RawMessage) *weiboPageInfo {
	pi := parsePageInfo(raw)
	if pi == nil {
		return nil
	}
	if platform.JSString(pi.Type) == "video" || platform.JSString(pi.ObjectType) == "video" {
		return pi
	}
	return nil
}

func mediaStreamURL(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var m struct {
		MP4720p      string `json:"mp4_720p_mp4"`
		MP4HD        string `json:"mp4_hd_url"`
		StreamURL    string `json:"stream_url"`
		StreamURLHD  string `json:"stream_url_hd"`
		MP4SD        string `json:"mp4_sd_url"`
		PlaybackList []struct {
			PlayInfo struct {
				URL       string `json:"url"`
				Mime      string `json:"mime"`
				VideoCodec string `json:"video_decoder"`
			} `json:"play_info"`
		} `json:"playback_list"`
	}
	if json.Unmarshal(raw, &m) != nil {
		return ""
	}
	if u := firstNonEmpty(m.MP4720p, m.MP4HD, m.StreamURLHD, m.StreamURL, m.MP4SD); u != "" {
		return toHTTPS(u)
	}
	for _, entry := range m.PlaybackList {
		u := strings.TrimSpace(entry.PlayInfo.URL)
		codec := strings.ToLower(entry.PlayInfo.VideoCodec)
		if u != "" && !strings.Contains(codec, "hevc") && !strings.Contains(codec, "265") {
			return toHTTPS(u)
		}
	}
	for _, entry := range m.PlaybackList {
		if u := strings.TrimSpace(entry.PlayInfo.URL); u != "" {
			return toHTTPS(u)
		}
	}
	return ""
}

func parsePageInfo(raw json.RawMessage) *weiboPageInfo {
	if len(raw) == 0 {
		return nil
	}
	var pi weiboPageInfo
	if json.Unmarshal(raw, &pi) != nil {
		return nil
	}
	return &pi
}

func parsePicInfos(raw json.RawMessage) map[string]weiboPicInfo {
	if len(raw) == 0 {
		return nil
	}
	var m map[string]weiboPicInfo
	if json.Unmarshal(raw, &m) != nil {
		return nil
	}
	return m
}

func positiveInt(v any) (int, bool) {
	n, ok := platform.JSNumber(v)
	if !ok || n <= 0 {
		return 0, false
	}
	return int(n), true
}
