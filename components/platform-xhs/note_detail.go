// xhs:note_detail —— 小红书笔记详情渠道（social）。
// 浏览器打开 /explore/<noteId> 捕获 /api/sns/web/v1/feed（空捕获时回落
// __INITIAL_STATE__.note.noteDetailMap），提取完整正文 desc、全量 image_list、
// 实况图/视频直链与点赞评论收藏统计。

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

const xhsNoteDetailKey = "xhs:note_detail"

type xhsDetailImage struct {
	URL       string `json:"url"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	LiveVideo string `json:"liveVideo"`
}

type xhsNoteDetail struct {
	NoteID       string           `json:"noteId"`
	Title        string           `json:"title"`
	Desc         string           `json:"desc"`
	Type         string           `json:"type"`
	Time         int64            `json:"time"`
	Images       []xhsDetailImage `json:"images"`
	VideoURL     string           `json:"videoUrl"`
	LikedCount   any              `json:"likedCount"`
	CommentCount any              `json:"commentCount"`
	ShareCount   any              `json:"shareCount"`
	UserID       string           `json:"userId"`
	Nickname     string           `json:"nickname"`
	Avatar       string           `json:"avatar"`
}

type noteDetailChannelDef struct{ sc *platform.ServiceContext }

func (c *noteDetailChannelDef) Key() string         { return xhsNoteDetailKey }
func (c *noteDetailChannelDef) Name() string        { return "小红书笔记详情" }
func (c *noteDetailChannelDef) Kind() platform.Kind { return platform.KindSocial }
func (c *noteDetailChannelDef) SourceInfoTpl() []platform.SourceInfoField {
	return []platform.SourceInfoField{
		{Key: "noteId", Label: "笔记 ID", Required: platform.Bool(true)},
		{Key: "url", Label: "笔记链接"},
		{Key: "xsecToken", Label: "xsec_token"},
	}
}
func (c *noteDetailChannelDef) DefaultInfo() platform.SourceInfo { return nil }
func (c *noteDetailChannelDef) GetSource(info platform.SourceInfo) platform.DataSource {
	return &noteDetailSource{
		sc:        c.sc,
		noteID:    strings.TrimSpace(info["noteId"]),
		rawURL:    strings.TrimSpace(info["url"]),
		xsecToken: strings.TrimSpace(info["xsecToken"]),
	}
}

type noteDetailSource struct {
	sc        *platform.ServiceContext
	noteID    string
	rawURL    string
	xsecToken string
}

func (s *noteDetailSource) Fetch(ctx context.Context) (platform.FetchResult, error) {
	if s.noteID == "" {
		return platform.FetchResult{}, errors.New("xhs:note_detail 需要 noteId")
	}
	if s.sc.Browser == nil {
		return platform.FetchResult{}, fmt.Errorf("%w: 小红书笔记详情需要桌面抓取浏览器", platform.ErrBrowserUnavailable)
	}
	targetURL := buildNoteURL(s.noteID, s.rawURL, s.xsecToken)
	var detail *xhsNoteDetail
	err := s.sc.Browser.Do(ctx, xhsBase, func(page platform.BrowserPage) error {
		var collectErr error
		detail, collectErr = collectNoteDetail(ctx, page, s.sc, targetURL)
		return collectErr
	})
	closeSearchTab(ctx, s.sc)
	if err != nil {
		return platform.FetchResult{}, err
	}
	if detail == nil {
		return platform.FetchResult{}, errors.New("未能读取该小红书笔记详情（可能已删除或触发风控）")
	}
	return platform.FetchResult{Items: []platform.Item{detailToItem(*detail, targetURL, s.xsecToken, s.sc.NowMs())}}, nil
}

func buildNoteURL(noteID, rawURL, xsecToken string) string {
	if strings.HasPrefix(rawURL, "http://") || strings.HasPrefix(rawURL, "https://") {
		return rawURL
	}
	link := xhsBase + "/explore/" + noteID
	if xsecToken != "" {
		link += "?xsec_token=" + encodeURIComponent(xsecToken) + "&xsec_source=pc_user"
	}
	return link
}

func collectNoteDetail(ctx context.Context, page platform.BrowserPage, sc *platform.ServiceContext, noteURL string) (*xhsNoteDetail, error) {
	responses, err := page.CaptureNavigate(ctx, noteURL, isXhsNoteDetailAPI,
		captureNavIdle, captureNavTimeout)
	if err != nil {
		sc.Log("xhs: 笔记详情捕获失败: %v", err)
	}
	if err := assertNotBlocked(ctx, page); err != nil {
		return nil, err
	}
	if err := assertLoggedIn(ctx, page); err != nil {
		return nil, err
	}
	if detail := parseCapturedDetail(responses); detail != nil {
		return detail, nil
	}
	return readStateNoteDetail(ctx, page)
}

func isXhsNoteDetailAPI(u *url.URL) bool {
	if u == nil || !xhsSearchHostRe.MatchString(strings.ToLower(u.Hostname())) {
		return false
	}
	return strings.HasPrefix(u.Path, "/api/sns/web/v1/feed")
}

func parseCapturedDetail(responses []platform.CapturedResponse) *xhsNoteDetail {
	for i := len(responses) - 1; i >= 0; i-- {
		root, ok := parseJSONBody(responses[i].Body).(map[string]any)
		if !ok {
			continue
		}
		data, _ := root["data"].(map[string]any)
		items, _ := data["items"].([]any)
		if len(items) == 0 {
			continue
		}
		first, _ := items[0].(map[string]any)
		card, _ := first["note_card"].(map[string]any)
		if card == nil {
			card = first
		}
		noteID := strings.TrimSpace(jsText(coalesce(card, "note_id", "noteId", "id")))
		if noteID == "" {
			noteID = strings.TrimSpace(jsText(first["id"]))
		}
		if noteID == "" {
			continue
		}
		return extractDetailCard(noteID, card)
	}
	return nil
}

func extractDetailCard(noteID string, card map[string]any) *xhsNoteDetail {
	rawImgs, _ := coalesce(card, "image_list", "imageList").([]any)
	imgs := make([]xhsDetailImage, 0, len(rawImgs))
	for _, entry := range rawImgs {
		m, _ := entry.(map[string]any)
		if m == nil {
			continue
		}
		u := toHTTPS(jsText(coalesce(m, "url_default", "urlDefault", "url_pre", "urlPre", "url")))
		if u == "" {
			continue
		}
		w, _ := platform.JSNumber(m["width"])
		h, _ := platform.JSNumber(m["height"])
		imgs = append(imgs, xhsDetailImage{
			URL:       u,
			Width:     int(w),
			Height:    int(h),
			LiveVideo: extractStreamMasterURL(m["stream"]),
		})
	}
	var videoURL string
	if v, _ := card["video"].(map[string]any); v != nil {
		if media, _ := v["media"].(map[string]any); media != nil {
			videoURL = extractStreamMasterURL(media["stream"])
		}
	}
	user, _ := card["user"].(map[string]any)
	interact, _ := coalesce(card, "interact_info", "interactInfo").(map[string]any)
	timeMs, _ := platform.JSNumber(card["time"])
	return &xhsNoteDetail{
		NoteID:       noteID,
		Title:        strings.TrimSpace(jsText(coalesce(card, "title", "display_title", "displayTitle"))),
		Desc:         strings.TrimSpace(jsText(card["desc"])),
		Type:         strings.TrimSpace(jsText(card["type"])),
		Time:         int64(timeMs),
		Images:       imgs,
		VideoURL:     toHTTPS(videoURL),
		LikedCount:   coalesce(interact, "liked_count", "likedCount"),
		CommentCount: coalesce(interact, "comment_count", "commentCount"),
		ShareCount:   coalesce(interact, "share_count", "shareCount"),
		UserID:       strings.TrimSpace(jsText(coalesce(user, "user_id", "userId"))),
		Nickname:     strings.TrimSpace(jsText(coalesce(user, "nickname", "name"))),
		Avatar:       strings.TrimSpace(jsText(coalesce(user, "avatar", "image"))),
	}
}

func extractStreamMasterURL(streamRaw any) string {
	stream, _ := streamRaw.(map[string]any)
	for _, codec := range []string{"h264", "h265"} {
		list, _ := stream[codec].([]any)
		for _, item := range list {
			entry, _ := item.(map[string]any)
			if entry == nil {
				continue
			}
			if u := toHTTPS(strings.TrimSpace(jsText(coalesce(entry, "master_url", "masterUrl")))); u != "" {
				return u
			}
			backups, _ := coalesce(entry, "backup_urls", "backupUrls").([]any)
			for _, b := range backups {
				if bu := toHTTPS(strings.TrimSpace(jsText(b))); bu != "" {
					return bu
				}
			}
		}
	}
	return ""
}

func readStateNoteDetail(ctx context.Context, page platform.BrowserPage) (*xhsNoteDetail, error) {
	raw, err := page.Evaluate(ctx, ssrNoteDetailExpr)
	if err != nil || raw == nil {
		return nil, err
	}
	text, ok := raw.(string)
	if !ok || text == "" || text == "null" {
		return nil, nil
	}
	var detail xhsNoteDetail
	if err := json.Unmarshal([]byte(text), &detail); err != nil {
		return nil, fmt.Errorf("xhs 笔记详情 SSR 解析失败: %w", err)
	}
	if detail.NoteID == "" {
		return nil, nil
	}
	return &detail, nil
}

func detailToItem(d xhsNoteDetail, noteURL, xsecToken string, fetchedAt int64) platform.Item {
	title := strings.TrimSpace(d.Title)
	if title == "" {
		title = "小红书笔记"
	}
	content := strings.TrimSpace(d.Desc)
	if content == "" {
		content = title
	}
	item := platform.Item{
		ID:        "xhs-note-" + d.NoteID,
		SourceID:  xhsNoteDetailKey,
		Kind:      platform.KindSocial,
		Title:     title,
		URL:       platform.Str(noteURL),
		Content:   platform.StrOmit(content),
		XsecToken: platform.StrOmit(xsecToken),
		FetchedAt: fetchedAt,
	}
	if d.Time > 0 {
		ms := d.Time
		if ms < 1e12 {
			ms *= 1000
		}
		item.PublishedAt = platform.Int64(ms)
	}
	if len(d.Images) > 0 {
		imgs := make([]platform.SocialImage, 0, len(d.Images))
		for _, img := range d.Images {
			u := toHTTPS(img.URL)
			if u == "" {
				continue
			}
			si := platform.SocialImage{URL: u, LiveVideo: platform.StrOmit(toHTTPS(img.LiveVideo))}
			if img.Width > 0 {
				si.Width = platform.Int(img.Width)
			}
			if img.Height > 0 {
				si.Height = platform.Int(img.Height)
			}
			imgs = append(imgs, si)
		}
		if len(imgs) > 0 {
			item.Images = imgs
			item.Thumbnail = platform.Str(imgs[0].URL)
		}
	}
	if d.Type == "video" || d.VideoURL != "" {
		item.HasVideo = platform.Bool(true)
		item.Video = platform.StrOmit(toHTTPS(d.VideoURL))
	}
	if likes := int(parseFans(d.LikedCount)); likes > 0 {
		item.Likes = platform.Int(likes)
	}
	if replies := int(parseFans(d.CommentCount)); replies > 0 {
		item.Replies = platform.Int(replies)
	}
	if reposts := int(parseFans(d.ShareCount)); reposts > 0 {
		item.Reposts = platform.Int(reposts)
	}
	if d.Nickname != "" {
		item.Author = &platform.Author{
			Name:   d.Nickname,
			Avatar: platform.StrOmit(toHTTPS(d.Avatar)),
			Handle: platform.StrOmit(d.UserID),
		}
	}
	return item
}
