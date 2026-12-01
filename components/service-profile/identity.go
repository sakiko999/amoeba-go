// 平台身份解析与数据源映射:搜索条目 → ProfileTarget(名字/头像/直播间/身份/支持板块),
// 以及主页视频/动态列表 → 各平台的 fetch 渠道。
// 板块能力:bili/douyin(live+video+social)、douyu/twitch/youtube(live+video)、
// huya(live)、weibo/xhs(social)。缺对应源时明确报错。

package profile

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"mygo-host/platform"
)

var (
	twitchPathRe     = regexp.MustCompile(`^(?:www\.)?twitch\.tv/([A-Za-z0-9_]+)/?$`)
	youtubeChannelRe = regexp.MustCompile(`youtube\.com/channel/([A-Za-z0-9_-]+)`)
	weiboUserRe      = regexp.MustCompile(`weibo\.com/u/(\d+)`)
	xhsUserRe        = regexp.MustCompile(`xiaohongshu\.com/user/profile/([0-9a-f]+)`)
	douyinUserRe     = regexp.MustCompile(`douyin\.com/user/([^/?#]+)`)
)

// sectionsOf 返回平台在个人主页支持的板块列表（按 live / video / social 排序）。
func sectionsOf(ns string) []string {
	switch ns {
	case "bili", "douyin":
		return []string{"live", "video", "social"}
	case "douyu", "twitch", "youtube":
		return []string{"live", "video"}
	case "huya":
		return []string{"live"}
	case "weibo", "xhs":
		return []string{"social"}
	default:
		return nil
	}
}

// targetOf 从搜索条目解析主页目标并按平台校验身份字段。
func targetOf(ns string, item platform.Item) (ProfileTarget, error) {
	t := ProfileTarget{
		Platform:   ns,
		Name:       item.Title,
		URL:        ptrString(item.URL),
		RoomID:     ptrString(item.RoomID),
		Sections:   sectionsOf(ns),
		LiveTitle:  item.Title,
		LiveStatus: stringOfStatus(item.LiveStatus),
		LiveOnline: ptrInt(item.Online),
		LiveCover:  ptrString(item.Thumbnail),
	}
	if item.Author != nil {
		if item.Author.Name != "" {
			t.Name = item.Author.Name
		}
		t.Avatar = ptrString(item.Author.Avatar)
		t.UID = ptrString(item.Author.Handle)
	}
	switch ns {
	case "bili", "douyu", "huya":
		// bili 视频列表要 uid、房间卡片要 roomId,任一存在即可打开(缺的部分页面显示空态)。
		if t.RoomID == "" && t.UID == "" {
			return t, fmt.Errorf("%s 条目缺少房间或用户标识", ns)
		}
	case "twitch":
		// 频道搜索命中没有 roomId,从 twitch.tv/<login> 链接取频道名。
		if t.RoomID == "" {
			t.RoomID = twitchLogin(t.URL)
		}
		if t.RoomID == "" {
			return t, errors.New("twitch 条目缺少频道名")
		}
	case "youtube":
		if t.UID == "" {
			t.UID = youtubeChannelID(t.URL)
		}
		if t.UID == "" {
			return t, errors.New("youtube 条目缺少频道 ID(当前条目不是频道搜索结果)")
		}
		// 实体搜索的 URL 是频道页;在播时 RoomID 是直播 videoId,直播间卡片要用它播。
		if t.RoomID != "" {
			t.URL = "https://www.youtube.com/watch?v=" + t.RoomID
		}
	case "weibo":
		if t.UID == "" {
			t.UID = firstGroup(weiboUserRe, t.URL)
		}
		if t.UID == "" {
			return t, errors.New("weibo 条目缺少用户 UID")
		}
		t.LiveTitle, t.LiveStatus, t.LiveOnline, t.LiveCover = "", "", 0, ""
	case "xhs":
		if t.UID == "" {
			t.UID = firstGroup(xhsUserRe, t.URL)
		}
		if t.UID == "" {
			return t, errors.New("xhs 条目缺少用户 ID")
		}
		t.LiveTitle, t.LiveStatus, t.LiveOnline, t.LiveCover = "", "", 0, ""
	case "douyin":
		if t.UID == "" {
			t.UID = firstGroup(douyinUserRe, t.URL)
		}
		if t.UID == "" && t.RoomID == "" {
			return t, errors.New("douyin 条目缺少用户 sec_uid 或房间号")
		}
		// 实体搜索的 URL 是用户主页;RoomID 是直播短号,直播间卡片要用它播。
		if t.RoomID != "" {
			t.URL = "https://live.douyin.com/" + t.RoomID
		}
	default:
		return t, fmt.Errorf("平台 %s 不支持个人主页", ns)
	}
	return t, nil
}

// videosSource 视频/回看列表的平台渠道路由(键与各平台渠道 InfoTpl 对齐)。
func videosSource(t ProfileTarget) (string, platform.SourceInfo, error) {
	switch t.Platform {
	case "bili":
		if t.UID == "" {
			return "", nil, errors.New("B站主页缺少 UP 主 uid,无法拉投稿列表")
		}
		return "bili:user_video", platform.SourceInfo{"uid": t.UID}, nil
	case "douyin":
		if t.UID == "" {
			return "", nil, errors.New("抖音主页缺少用户 sec_uid,无法拉投稿列表")
		}
		return "douyin:user_social", platform.SourceInfo{"secUid": t.UID}, nil
	case "douyu":
		if t.RoomID == "" {
			return "", nil, errors.New("斗鱼主页缺少房间号,无法拉回看列表")
		}
		return "douyu:replay", platform.SourceInfo{"roomId": t.RoomID}, nil
	case "twitch":
		if t.RoomID == "" {
			return "", nil, errors.New("twitch 主页缺少频道名,无法拉回放列表")
		}
		return "twitch:vod", platform.SourceInfo{"login": t.RoomID}, nil
	case "youtube":
		if t.UID == "" {
			return "", nil, errors.New("youtube 主页缺少频道 ID,无法拉视频列表")
		}
		return "youtube", platform.SourceInfo{"channelId": t.UID}, nil
	case "huya":
		return "", nil, errors.New("虎牙暂不支持视频/回看列表")
	case "weibo", "xhs":
		return "", nil, errors.New("该平台暂不支持主页视频/回看列表")
	default:
		return "", nil, fmt.Errorf("平台 %s 没有主页数据源", t.Platform)
	}
}

// socialSource Social 动态列表的平台渠道路由。
func socialSource(t ProfileTarget) (string, platform.SourceInfo, error) {
	switch t.Platform {
	case "bili":
		if t.UID == "" {
			return "", nil, errors.New("B站主页缺少 UP 主 uid,无法拉动态列表")
		}
		return "bili:dynamic", platform.SourceInfo{"uid": t.UID}, nil
	case "douyin":
		if t.UID == "" {
			return "", nil, errors.New("抖音主页缺少用户 sec_uid,无法拉作品动态列表")
		}
		return "douyin:user_social", platform.SourceInfo{"secUid": t.UID}, nil
	case "weibo":
		if t.UID == "" {
			return "", nil, errors.New("微博主页缺少用户 UID,无法拉动态列表")
		}
		return "weibo:user", platform.SourceInfo{"uid": t.UID}, nil
	case "xhs":
		if t.UID == "" {
			return "", nil, errors.New("小红书主页缺少用户 ID,无法拉笔记列表")
		}
		return "xhs:user_notes", platform.SourceInfo{"uid": t.UID}, nil
	default:
		return "", nil, fmt.Errorf("平台 %s 暂不支持主页动态/社交内容", t.Platform)
	}
}

// twitchLogin 从 https://www.twitch.tv/<login> 取频道名。
func twitchLogin(raw string) string {
	path := strings.TrimPrefix(strings.TrimPrefix(raw, "https://"), "http://")
	m := twitchPathRe.FindStringSubmatch(path)
	if len(m) < 2 {
		return ""
	}
	return m[1]
}

func youtubeChannelID(raw string) string {
	return firstGroup(youtubeChannelRe, raw)
}

func firstGroup(re *regexp.Regexp, raw string) string {
	m := re.FindStringSubmatch(raw)
	if len(m) < 2 {
		return ""
	}
	return m[1]
}

func stringOfStatus(s *platform.LiveStatus) string {
	if s == nil {
		return ""
	}
	return string(*s)
}

func ptrString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func ptrInt(v *int) int {
	if v == nil {
		return 0
	}
	return *v
}
