// 订阅实体的平台身份解析、规范 Key 生成、手动输入解析与跨入口去重合并。

package subscriptions

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"mygo-host/platform"
)

var (
	biliLiveURLRe    = regexp.MustCompile(`live\.bilibili\.com/(\d+)`)
	biliSpaceURLRe   = regexp.MustCompile(`space\.bilibili\.com/(\d+)`)
	douyuURLRe       = regexp.MustCompile(`douyu\.com/(?:topic/[^?]+\?rid=)?(\d+)`)
	huyaURLRe        = regexp.MustCompile(`huya\.com/([A-Za-z0-9_-]+)`)
	twitchURLRe      = regexp.MustCompile(`twitch\.tv/([A-Za-z0-9_]+)`)
	youtubeChannelRe = regexp.MustCompile(`youtube\.com/channel/(UC[A-Za-z0-9_-]{20,})`)
	youtubeBareChRe  = regexp.MustCompile(`^UC[A-Za-z0-9_-]{20,}$`)
	youtubeWatchRe   = regexp.MustCompile(`(?:youtube\.com/watch\?[^#]*v=|youtu\.be/)([A-Za-z0-9_-]+)`)
	douyinLiveURLRe  = regexp.MustCompile(`live\.douyin\.com/([^/?#]+)`)
	douyinUserURLRe  = regexp.MustCompile(`douyin\.com/user/(MS4wLjAB[\w-]+)`)
	douyinBareSecRe  = regexp.MustCompile(`^MS4wLjAB[\w-]+$`)
	weiboUserRe      = regexp.MustCompile(`weibo\.com/u/(\d+)`)
	xhsUserRe        = regexp.MustCompile(`xiaohongshu\.com/user/profile/([0-9a-f]+)`)
	digitsOnlyRe     = regexp.MustCompile(`^\d+$`)
)

func entityFromItem(ns string, item platform.Item) (Entity, error) {
	ns = strings.ToLower(strings.TrimSpace(ns))
	if ns == "" {
		return Entity{}, errors.New("订阅需要 platform/namespace 参数")
	}
	in := EntityInput{
		Platform:   ns,
		Name:       strings.TrimSpace(item.Title),
		RoomID:     ptrString(item.RoomID),
		URL:        ptrString(item.URL),
		Summary:    ptrString(item.Summary),
		LiveTitle:  strings.TrimSpace(item.Title),
		LiveStatus: statusString(item.LiveStatus),
		LiveOnline: ptrInt(item.Online),
		LiveCover:  ptrString(item.Thumbnail),
	}
	if item.Author != nil {
		if strings.TrimSpace(item.Author.Name) != "" {
			in.Name = strings.TrimSpace(item.Author.Name)
		}
		in.Avatar = ptrString(item.Author.Avatar)
		in.UID = ptrString(item.Author.Handle)
	}
	if in.Key == "" && in.RoomID == "" && in.UID == "" && in.URL == "" && item.ID != "" {
		in.UID = item.ID
	}
	return normalizeEntity(in)
}

func entityFromInput(in EntityInput) (Entity, error) {
	return normalizeEntity(in)
}

func normalizeEntity(in EntityInput) (Entity, error) {
	ns := strings.ToLower(strings.TrimSpace(in.Platform))
	if ns == "" {
		return Entity{}, errors.New("订阅缺少平台标识")
	}
	e := Entity{
		Platform:   ns,
		Name:       strings.TrimSpace(in.Name),
		Avatar:     strings.TrimSpace(in.Avatar),
		RoomID:     strings.TrimSpace(in.RoomID),
		UID:        strings.TrimSpace(in.UID),
		URL:        strings.TrimSpace(in.URL),
		Summary:    strings.TrimSpace(in.Summary),
		LiveTitle:  strings.TrimSpace(in.LiveTitle),
		LiveStatus: strings.TrimSpace(in.LiveStatus),
		LiveOnline: in.LiveOnline,
		LiveCover:  strings.TrimSpace(in.LiveCover),
	}
	if err := fillPlatformIdentity(&e); err != nil {
		return Entity{}, err
	}
	e.Key = canonicalKey(e)
	if e.Name == "" {
		e.Name = firstNonEmpty(e.LiveTitle, e.RoomID, e.UID, ns)
	}
	return e, nil
}

func fillPlatformIdentity(e *Entity) error {
	switch e.Platform {
	case "bili":
		if e.RoomID == "" {
			e.RoomID = firstMatch(biliLiveURLRe, e.URL)
		}
		if e.UID == "" {
			e.UID = firstMatch(biliSpaceURLRe, e.URL)
		}
		if e.RoomID == "" && e.UID == "" {
			return errors.New("B 站实体缺少房间号或 UID")
		}
		if e.URL == "" && e.RoomID != "" {
			e.URL = "https://live.bilibili.com/" + e.RoomID
		}
	case "douyu":
		if e.RoomID == "" {
			e.RoomID = firstMatch(douyuURLRe, e.URL)
		}
		if e.RoomID == "" {
			return errors.New("斗鱼实体缺少房间号")
		}
		if e.URL == "" {
			e.URL = "https://www.douyu.com/" + e.RoomID
		}
	case "huya":
		if e.RoomID == "" {
			e.RoomID = firstMatch(huyaURLRe, e.URL)
		}
		if e.RoomID == "" {
			return errors.New("虎牙实体缺少房间号")
		}
		if e.URL == "" {
			e.URL = "https://www.huya.com/" + e.RoomID
		}
	case "twitch":
		if e.RoomID == "" {
			e.RoomID = firstMatch(twitchURLRe, e.URL)
		}
		e.RoomID = strings.ToLower(e.RoomID)
		if e.RoomID == "" {
			return errors.New("Twitch 实体缺少频道名")
		}
		if e.URL == "" {
			e.URL = "https://www.twitch.tv/" + e.RoomID
		}
	case "youtube":
		if e.UID == "" {
			e.UID = firstMatch(youtubeChannelRe, e.URL)
		}
		if e.RoomID == "" {
			e.RoomID = firstMatch(youtubeWatchRe, e.URL)
		}
		if e.UID == "" && e.RoomID == "" {
			return errors.New("YouTube 实体缺少频道 ID 或直播 ID")
		}
		if e.RoomID != "" && (e.LiveStatus == "live" || e.UID == "") {
			e.URL = "https://www.youtube.com/watch?v=" + e.RoomID
		} else if e.UID != "" {
			e.URL = "https://www.youtube.com/channel/" + e.UID
		}
	case "douyin":
		if e.UID == "" {
			e.UID = firstMatch(douyinUserURLRe, e.URL)
		}
		if e.RoomID == "" {
			e.RoomID = firstMatch(douyinLiveURLRe, e.URL)
		}
		if e.UID == "" && e.RoomID == "" {
			return errors.New("抖音实体缺少直播短号或 sec_uid")
		}
		if e.RoomID != "" {
			e.URL = "https://live.douyin.com/" + e.RoomID
		} else if e.URL == "" {
			e.URL = "https://www.douyin.com/user/" + e.UID
		}
	case "weibo":
		if e.UID == "" {
			e.UID = firstMatch(weiboUserRe, e.URL)
		}
		if e.UID == "" {
			return errors.New("微博实体缺少用户 UID")
		}
		if e.URL == "" {
			e.URL = "https://weibo.com/u/" + e.UID
		}
	case "xhs":
		if e.UID == "" {
			e.UID = firstMatch(xhsUserRe, e.URL)
		}
		if e.UID == "" {
			return errors.New("小红书实体缺少用户 ID")
		}
		if e.URL == "" {
			e.URL = "https://www.xiaohongshu.com/user/profile/" + e.UID
		}
	default:
		if e.UID == "" && e.RoomID == "" && e.URL == "" {
			return fmt.Errorf("平台 %s 实体缺少可用标识", e.Platform)
		}
	}
	return nil
}

func canonicalKey(e Entity) string {
	switch e.Platform {
	case "bili":
		if e.RoomID != "" {
			return "bili:room:" + e.RoomID
		}
		return "bili:uid:" + e.UID
	case "douyu":
		return "douyu:" + e.RoomID
	case "huya":
		return "huya:" + e.RoomID
	case "twitch":
		return "twitch:" + strings.ToLower(e.RoomID)
	case "youtube":
		if e.UID != "" {
			return "youtube:" + e.UID
		}
		return "youtube:" + e.RoomID
	case "douyin":
		if e.UID != "" {
			return "douyin:" + e.UID
		}
		return "douyin:room:" + e.RoomID
	case "weibo", "xhs":
		return e.Platform + ":" + e.UID
	default:
		id := firstNonEmpty(e.UID, e.RoomID, e.URL)
		return e.Platform + ":" + id
	}
}

func parseManual(ns, rawInput, name string) (Entity, error) {
	ns = strings.ToLower(strings.TrimSpace(ns))
	raw := strings.TrimSpace(rawInput)
	if ns == "" {
		return Entity{}, errors.New("请选择平台")
	}
	if raw == "" {
		return Entity{}, errors.New("请输入房间号、ID 或页面链接")
	}
	in := EntityInput{Platform: ns, Name: strings.TrimSpace(name)}
	switch ns {
	case "bili":
		if id := firstMatch(biliLiveURLRe, raw); id != "" {
			in.RoomID = id
		} else if uid := firstMatch(biliSpaceURLRe, raw); uid != "" {
			in.UID = uid
			in.URL = raw
		} else if digitsOnlyRe.MatchString(raw) {
			in.RoomID = raw
		} else {
			return Entity{}, errors.New("请输入 B 站直播间号、live.bilibili.com 链接或 space.bilibili.com 链接")
		}
	case "douyu":
		if id := firstMatch(douyuURLRe, raw); id != "" {
			in.RoomID = id
		} else if digitsOnlyRe.MatchString(raw) {
			in.RoomID = raw
		} else {
			return Entity{}, errors.New("请输入斗鱼房间号或 douyu.com 链接")
		}
	case "huya":
		if id := firstMatch(huyaURLRe, raw); id != "" {
			in.RoomID = id
		} else if !strings.Contains(raw, "/") {
			in.RoomID = raw
		} else {
			return Entity{}, errors.New("请输入虎牙房间号或 huya.com 链接")
		}
	case "twitch":
		if id := firstMatch(twitchURLRe, raw); id != "" {
			in.RoomID = id
		} else if !strings.Contains(raw, "/") && !strings.Contains(raw, " ") {
			in.RoomID = raw
		} else {
			return Entity{}, errors.New("请输入 Twitch 频道名或 twitch.tv/xxx 链接")
		}
	case "youtube":
		if uid := firstMatch(youtubeChannelRe, raw); uid != "" {
			in.UID = uid
		} else if youtubeBareChRe.MatchString(raw) {
			in.UID = raw
		} else if vid := firstMatch(youtubeWatchRe, raw); vid != "" {
			in.RoomID = vid
		} else if !strings.Contains(raw, "/") && !strings.Contains(raw, " ") {
			in.RoomID = raw
		} else {
			return Entity{}, errors.New("请输入 YouTube 频道 ID（UC...）、直播链接或 videoId")
		}
	case "douyin":
		if rid := firstMatch(douyinLiveURLRe, raw); rid != "" {
			in.RoomID = rid
		} else if uid := firstMatch(douyinUserURLRe, raw); uid != "" {
			in.UID = uid
		} else if douyinBareSecRe.MatchString(raw) {
			in.UID = raw
		} else if !strings.Contains(raw, "/") {
			in.RoomID = raw
		} else {
			return Entity{}, errors.New("请输入抖音直播间号、live.douyin.com 链接或用户 sec_uid")
		}
	case "weibo":
		if uid := firstMatch(weiboUserRe, raw); uid != "" {
			in.UID = uid
		} else if digitsOnlyRe.MatchString(raw) {
			in.UID = raw
		} else {
			return Entity{}, errors.New("请输入微博用户 UID 或 weibo.com/u/xxx 链接")
		}
	case "xhs":
		if uid := firstMatch(xhsUserRe, raw); uid != "" {
			in.UID = uid
		} else if !strings.Contains(raw, "/") {
			in.UID = raw
		} else {
			return Entity{}, errors.New("请输入小红书用户 ID 或主页链接")
		}
	default:
		if parsed, err := url.Parse(raw); err == nil && parsed.Scheme != "" && parsed.Host != "" {
			in.URL = raw
		} else {
			in.UID = raw
		}
	}
	return normalizeEntity(in)
}

func sameEntity(a, b Entity) bool {
	if a.Key != "" && a.Key == b.Key {
		return true
	}
	if a.Platform != b.Platform {
		return false
	}
	if a.RoomID != "" && b.RoomID != "" {
		if a.Platform == "twitch" {
			return strings.EqualFold(a.RoomID, b.RoomID)
		}
		return a.RoomID == b.RoomID
	}
	if a.UID != "" && b.UID != "" {
		return a.UID == b.UID
	}
	return false
}

func mergeSubscribed(existing, incoming Entity) Entity {
	out := existing
	if incoming.Key != "" {
		// 保持已有 Key 的稳定性，避免前端按 key 移除/定位时突变
		if out.Key == "" {
			out.Key = incoming.Key
		}
	}
	if incoming.Name != "" && !isPlaceholderName(incoming.Name, incoming) && (out.Name == "" || isPlaceholderName(out.Name, out)) {
		out.Name = incoming.Name
	} else if out.Name == "" {
		out.Name = incoming.Name
	}
	if incoming.Avatar != "" {
		out.Avatar = incoming.Avatar
	}
	if incoming.RoomID != "" {
		out.RoomID = incoming.RoomID
	}
	if incoming.UID != "" {
		out.UID = incoming.UID
	}
	if incoming.URL != "" {
		out.URL = incoming.URL
	}
	if incoming.Summary != "" {
		out.Summary = incoming.Summary
	}
	if incoming.LiveTitle != "" {
		out.LiveTitle = incoming.LiveTitle
	}
	if incoming.LiveStatus != "" {
		out.LiveStatus = incoming.LiveStatus
	}
	if incoming.LiveOnline > 0 {
		out.LiveOnline = incoming.LiveOnline
	}
	if incoming.LiveCover != "" {
		out.LiveCover = incoming.LiveCover
	}
	return out
}

func isPlaceholderName(name string, e Entity) bool {
	n := strings.TrimSpace(name)
	return n == "" || n == e.RoomID || n == e.UID || n == e.Platform
}

func firstMatch(re *regexp.Regexp, raw string) string {
	m := re.FindStringSubmatch(raw)
	if len(m) < 2 {
		return ""
	}
	return strings.TrimSpace(m[1])
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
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

func statusString(s *platform.LiveStatus) string {
	if s == nil {
		return ""
	}
	return string(*s)
}
