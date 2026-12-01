// xhs:user_notes —— 小红书用户笔记渠道（social）。
// 浏览器导航个人主页被动捕获 /api/sns/web/*：若捕获到空 cursor 的 user_posted
// 首屏则直接采用；若仅捕获到非空 cursor（页面预加载第二页+）或零捕获，则读取
// __INITIAL_STATE__.user.notes 首屏并与非空 cursor 增量按 NoteID 去重拼接。

package xhs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"mygo-host/platform"
)

const xhsUserNotesKey = "xhs:user_notes"

type xhsNoteRaw struct {
	NoteID       string
	DisplayTitle string
	Type         string
	XsecToken    string
	CoverURL     string
	CoverWidth   int
	CoverHeight  int
	LikedCount   any
	UserID       string
	Nickname     string
	Avatar       string
}

type userNotesChannelDef struct{ sc *platform.ServiceContext }

func channels(sc *platform.ServiceContext) []platform.DataChannel {
	return []platform.DataChannel{&userNotesChannelDef{sc: sc}, &noteDetailChannelDef{sc: sc}}
}

func (c *userNotesChannelDef) Key() string         { return xhsUserNotesKey }
func (c *userNotesChannelDef) Name() string        { return "小红书用户笔记" }
func (c *userNotesChannelDef) Kind() platform.Kind { return platform.KindSocial }
func (c *userNotesChannelDef) SourceInfoTpl() []platform.SourceInfoField {
	return []platform.SourceInfoField{
		{Key: "uid", Label: "小红书用户 ID", Required: platform.Bool(true)},
	}
}
func (c *userNotesChannelDef) DefaultInfo() platform.SourceInfo { return nil }
func (c *userNotesChannelDef) GetSource(info platform.SourceInfo) platform.DataSource {
	return &userNotesSource{
		sc:         c.sc,
		uid:        strings.TrimSpace(info["uid"]),
		sessionKey: strings.TrimSpace(info["sessionKey"]),
	}
}

type userNotesSource struct {
	sc         *platform.ServiceContext
	uid        string
	sessionKey string
}

func (s *userNotesSource) Fetch(ctx context.Context) (platform.FetchResult, error) {
	if s.uid == "" {
		return platform.FetchResult{}, errors.New("xhs:user_notes 需要 uid")
	}
	if s.sc.Browser == nil {
		return platform.FetchResult{}, fmt.Errorf("%w: 小红书用户笔记需要桌面抓取浏览器(接口需要页面签名)", platform.ErrBrowserUnavailable)
	}
	if s.sessionKey != "" {
		if bs, ok := s.sc.Browser.(platform.BrowserSession); ok {
			return fetchUserNotesSession(ctx, s.sc, bs, s.sessionKey, s.uid)
		}
	}
	var notes []xhsNoteRaw
	err := s.sc.Browser.Do(ctx, xhsBase, func(page platform.BrowserPage) error {
		var collectErr error
		notes, collectErr = collectUserNotes(ctx, page, s.sc, s.uid)
		return collectErr
	})
	closeSearchTab(ctx, s.sc)
	if err != nil {
		return platform.FetchResult{}, err
	}
	return platform.FetchResult{Items: notesToItems(s.uid, notes, s.sc.NowMs())}, nil
}

func (s *userNotesSource) FetchMore(ctx context.Context, cursor string, _ int) (platform.FetchPage, error) {
	if s.uid == "" {
		return platform.FetchPage{}, errors.New("xhs:user_notes 需要 uid")
	}
	if s.sc.Browser == nil {
		return platform.FetchPage{}, fmt.Errorf("%w: 小红书用户笔记需要桌面抓取浏览器(接口需要页面签名)", platform.ErrBrowserUnavailable)
	}
	bs, ok := s.sc.Browser.(platform.BrowserSession)
	if !ok {
		return platform.FetchPage{}, fmt.Errorf("%w: 当前浏览器载具不支持会话滚动翻页", platform.ErrBrowserUnavailable)
	}
	key := s.sessionKey
	if key == "" {
		key = "xhs:user_notes:" + s.uid
	}
	return fetchMoreUserNotesSession(ctx, s.sc, bs, key, s.uid, cursor)
}

func collectUserNotes(ctx context.Context, page platform.BrowserPage, sc *platform.ServiceContext, uid string) ([]xhsNoteRaw, error) {
	notes, _, err := collectUserNotesWithMeta(ctx, page, sc, uid)
	return notes, err
}

func collectUserNotesWithMeta(ctx context.Context, page platform.BrowserPage, sc *platform.ServiceContext, uid string) ([]xhsNoteRaw, *bool, error) {
	responses, err := page.CaptureNavigate(ctx, xhsBase+"/user/profile/"+uid, isXhsWebAPI,
		captureNavIdle, captureNavTimeout)
	if err != nil {
		sc.Log("xhs: 用户笔记捕获失败: %v", err)
	}
	if err := assertNotBlocked(ctx, page); err != nil {
		return nil, nil, err
	}
	if err := assertLoggedIn(ctx, page); err != nil {
		return nil, nil, err
	}
	apiSummary := summarizeXhsAPIs(responses)
	firstPage, paged, remoteHasMore := parseCapturedNotesWithMeta(responses)
	if len(firstPage) > 0 {
		notes := mergeUniqueNotes(firstPage, paged)
		sc.Log("xhs: user_notes uid=%s source=api parsed=%d apis=%s", uid, len(notes), apiSummary)
		return notes, remoteHasMore, nil
	}
	ssrNotes, ssrErr := readStateUserNotes(ctx, page)
	if ssrErr != nil {
		if len(paged) > 0 {
			sc.Log("xhs: user_notes uid=%s source=api-paged ssr=err api_paged=%d parsed=%d apis=%s err=%v",
				uid, len(paged), len(paged), apiSummary, ssrErr)
			return paged, remoteHasMore, nil
		}
		sc.Log("xhs: user_notes uid=%s source=ssr captured=%d apis=%s err=%v", uid, len(responses), apiSummary, ssrErr)
		return nil, nil, ssrErr
	}
	notes := mergeUniqueNotes(ssrNotes, paged)
	source := resolveSSRMergeSource(len(ssrNotes), len(paged))
	sc.Log("xhs: user_notes uid=%s source=%s ssr=%d api_paged=%d parsed=%d apis=%s",
		uid, source, len(ssrNotes), len(paged), len(notes), apiSummary)
	return notes, remoteHasMore, nil
}

func resolveSSRMergeSource(ssrCount, pagedCount int) string {
	switch {
	case ssrCount > 0 && pagedCount > 0:
		return "ssr+api"
	case pagedCount > 0:
		return "api-paged"
	default:
		return "ssr"
	}
}

func isXhsWebAPI(u *url.URL) bool {
	if u == nil || !xhsSearchHostRe.MatchString(strings.ToLower(u.Hostname())) {
		return false
	}
	return strings.HasPrefix(u.Path, "/api/sns/web/")
}

func isXhsUserPostedAPI(u *url.URL) bool {
	return isXhsWebAPI(u) && strings.HasPrefix(u.Path, "/api/sns/web/v1/user_posted")
}

// summarizeXhsAPIs 仅提取 path 与状态码/笔记数，绝不输出 query 参数以防泄漏 xsec_token。
func summarizeXhsAPIs(responses []platform.CapturedResponse) string {
	if len(responses) == 0 {
		return "none"
	}
	const maxItems = 12
	limit := len(responses)
	if limit > maxItems {
		limit = maxItems
	}
	parts := make([]string, 0, limit+1)
	for _, resp := range responses[:limit] {
		parts = append(parts, formatXhsAPIEntry(resp))
	}
	if len(responses) > maxItems {
		parts = append(parts, fmt.Sprintf("...(+%d)", len(responses)-maxItems))
	}
	return strings.Join(parts, ", ")
}

func formatXhsAPIEntry(resp platform.CapturedResponse) string {
	path := "<invalid-url>"
	var parsedURL *url.URL
	if u, err := url.Parse(resp.URL); err == nil && u.Path != "" {
		path = u.Path
		parsedURL = u
	}
	var meta []string
	if isXhsUserPostedAPI(parsedURL) {
		if strings.TrimSpace(parsedURL.Query().Get("cursor")) == "" {
			meta = append(meta, "cursor=empty")
		} else {
			meta = append(meta, "cursor=set")
		}
	}
	if root, ok := parseJSONBody(resp.Body).(map[string]any); ok {
		if code, exists := root["code"]; exists && code != nil {
			meta = append(meta, "code="+platform.JSString(code))
		}
		if data, _ := root["data"].(map[string]any); data != nil {
			if rawNotes, ok := data["notes"].([]any); ok {
				meta = append(meta, fmt.Sprintf("notes=%d", len(rawNotes)))
			}
		}
	}
	if len(meta) == 0 {
		return path
	}
	return path + "(" + strings.Join(meta, ",") + ")"
}

func appendResponseNotes(body string, dst *[]xhsNoteRaw, seen map[string]bool) (bool, bool) {
	root, ok := parseJSONBody(body).(map[string]any)
	if !ok {
		return false, false
	}
	data, _ := root["data"].(map[string]any)
	if data == nil {
		return false, false
	}
	rawNotes, _ := data["notes"].([]any)
	for _, entry := range rawNotes {
		n, ok := noteFromAny(entry)
		if !ok || seen[n.NoteID] {
			continue
		}
		seen[n.NoteID] = true
		*dst = append(*dst, n)
	}
	hm, hasFlag := data["has_more"].(bool)
	return hm, hasFlag
}

func mergeUniqueNotes(groups ...[]xhsNoteRaw) []xhsNoteRaw {
	var out []xhsNoteRaw
	seen := map[string]bool{}
	for _, group := range groups {
		for _, n := range group {
			if n.NoteID == "" || seen[n.NoteID] {
				continue
			}
			seen[n.NoteID] = true
			out = append(out, n)
		}
	}
	return out
}

type ssrNoteEntry struct {
	NoteID       string `json:"noteId"`
	DisplayTitle string `json:"displayTitle"`
	Type         string `json:"type"`
	XsecToken    string `json:"xsecToken"`
	CoverURL     string `json:"coverUrl"`
	Width        int    `json:"width"`
	Height       int    `json:"height"`
	LikedCount   any    `json:"likedCount"`
	UserID       string `json:"userId"`
	Nickname     string `json:"nickname"`
	Avatar       string `json:"avatar"`
}

func readStateUserNotes(ctx context.Context, page platform.BrowserPage) ([]xhsNoteRaw, error) {
	raw, err := page.Evaluate(ctx, ssrUserNotesExpr)
	if err != nil || raw == nil {
		return nil, err
	}
	text, ok := raw.(string)
	if !ok || text == "" {
		return nil, nil
	}
	var list []ssrNoteEntry
	if err := json.Unmarshal([]byte(text), &list); err != nil {
		return nil, fmt.Errorf("xhs 用户笔记 SSR 解析失败: %w", err)
	}
	out := make([]xhsNoteRaw, 0, len(list))
	seen := map[string]bool{}
	for _, item := range list {
		if item.NoteID == "" || seen[item.NoteID] {
			continue
		}
		seen[item.NoteID] = true
		out = append(out, xhsNoteRaw{
			NoteID:       item.NoteID,
			DisplayTitle: item.DisplayTitle,
			Type:         item.Type,
			XsecToken:    item.XsecToken,
			CoverURL:     item.CoverURL,
			CoverWidth:   item.Width,
			CoverHeight:  item.Height,
			LikedCount:   item.LikedCount,
			UserID:       item.UserID,
			Nickname:     item.Nickname,
			Avatar:       item.Avatar,
		})
	}
	return out, nil
}

func noteFromAny(raw any) (xhsNoteRaw, bool) {
	outer, ok := raw.(map[string]any)
	if !ok {
		return xhsNoteRaw{}, false
	}
	m := outer
	if card, ok := coalesce(outer, "note_card", "noteCard").(map[string]any); ok {
		m = card
	}
	noteID := strings.TrimSpace(jsText(coalesce(m, "note_id", "noteId", "id")))
	if noteID == "" {
		noteID = strings.TrimSpace(jsText(coalesce(outer, "note_id", "noteId", "id")))
	}
	if noteID == "" {
		return xhsNoteRaw{}, false
	}
	xsecToken := strings.TrimSpace(jsText(coalesce(m, "xsec_token", "xsecToken")))
	if xsecToken == "" {
		xsecToken = strings.TrimSpace(jsText(coalesce(outer, "xsec_token", "xsecToken")))
	}
	cover, _ := m["cover"].(map[string]any)
	user, _ := m["user"].(map[string]any)
	interact, _ := coalesce(m, "interact_info", "interactInfo").(map[string]any)
	w, _ := platform.JSNumber(cover["width"])
	h, _ := platform.JSNumber(cover["height"])
	return xhsNoteRaw{
		NoteID:       noteID,
		DisplayTitle: strings.TrimSpace(jsText(coalesce(m, "display_title", "displayTitle", "title"))),
		Type:         strings.TrimSpace(jsText(m["type"])),
		XsecToken:    xsecToken,
		CoverURL:     strings.TrimSpace(jsText(coalesce(cover, "url_default", "urlDefault", "url_pre", "urlPre", "url"))),
		CoverWidth:   int(w),
		CoverHeight:  int(h),
		LikedCount:   coalesce(interact, "liked_count", "likedCount"),
		UserID:       strings.TrimSpace(jsText(coalesce(user, "user_id", "userId"))),
		Nickname:     strings.TrimSpace(jsText(coalesce(user, "nickname", "name"))),
		Avatar:       strings.TrimSpace(jsText(coalesce(user, "avatar", "image"))),
	}, true
}

func noteToItem(profileUID string, n xhsNoteRaw, fetchedAt int64) platform.Item {
	title := n.DisplayTitle
	if title == "" {
		title = "小红书笔记"
	}
	link := xhsBase + "/explore/" + n.NoteID
	if n.XsecToken != "" {
		link += "?xsec_token=" + encodeURIComponent(n.XsecToken) + "&xsec_source=pc_user"
	}
	cover := toHTTPS(n.CoverURL)
	item := platform.Item{
		ID:        "xhs-note-" + n.NoteID,
		SourceID:  xhsUserNotesKey,
		Kind:      platform.KindSocial,
		Title:     title,
		URL:       platform.Str(link),
		Content:   platform.StrOmit(n.DisplayTitle),
		Thumbnail: platform.StrOmit(cover),
		XsecToken: platform.StrOmit(n.XsecToken),
		FetchedAt: fetchedAt,
	}
	if cover != "" {
		img := platform.SocialImage{URL: cover}
		if n.CoverWidth > 0 {
			img.Width = platform.Int(n.CoverWidth)
		}
		if n.CoverHeight > 0 {
			img.Height = platform.Int(n.CoverHeight)
		}
		item.Images = []platform.SocialImage{img}
	}
	if n.Type == "video" {
		item.HasVideo = platform.Bool(true)
	}
	if likes := int(parseFans(n.LikedCount)); likes > 0 {
		item.Likes = platform.Int(likes)
	}
	uid := profileUID
	if n.UserID != "" {
		uid = n.UserID
	}
	if n.Nickname != "" {
		item.Author = &platform.Author{
			Name:   n.Nickname,
			Avatar: platform.StrOmit(toHTTPS(n.Avatar)),
			Handle: platform.StrOmit(uid),
		}
	}
	return item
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
