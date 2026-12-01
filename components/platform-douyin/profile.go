// douyin 用户资料:iesdouyin 匿名查号 + 进程内缓存(键=原始抖音号,无 TTL、
// 不缓存未命中);网页版 profile/other 补直播状态(live_status 只在该接口)。

package douyin

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"sync"

	"mygo-host/platform"
)

const userCacheCap = 512

type userCacheState struct {
	mu sync.Mutex
	m  map[string]userHit
}

var userCache = userCacheState{m: map[string]userHit{}}

func (c *userCacheState) get(key string) (userHit, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	hit, ok := c.m[key]
	return hit, ok
}

func (c *userCacheState) put(key string, hit userHit) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, exists := c.m[key]; !exists && len(c.m) >= userCacheCap {
		clear(c.m)
	}
	c.m[key] = hit
}

// fetchUserByUniqueID 按抖音号查资料;查无此人返回 errAccountNotFound 包装,
// JSON 解析失败等错误原样上抛。
func fetchUserByUniqueID(ctx context.Context, sc *platform.ServiceContext, uniqueID string) (*userHit, error) {
	if hit, ok := userCache.get(uniqueID); ok {
		return &hit, nil
	}
	url := userInfoAPI + "?unique_id=" + encodeURIComponent(uniqueID)
	raw, err := sc.HTTP.GetJSON(ctx, url, map[string]string{
		"user-agent": desktopChromeUA,
		"referer":    "https://www.douyin.com/",
	})
	if err != nil {
		return nil, err
	}
	var res userInfoResponse
	if err := platform.UnmarshalJSON(raw, &res); err != nil {
		return nil, err
	}
	hit, err := hitFromUserInfo(uniqueID, res)
	if err != nil {
		return nil, err
	}
	userCache.put(uniqueID, *hit)
	return hit, nil
}

// hitFromUserInfo status_code 必须 === 0 且 sec_uid/nickname 非空。
func hitFromUserInfo(uniqueID string, res userInfoResponse) (*userHit, error) {
	detail := platform.JSString(res.StatusMsg)
	if res.UserInfo == nil {
		return nil, notFoundError(uniqueID, detail)
	}
	secUID := strings.TrimSpace(platform.JSString(res.UserInfo.SecUID))
	nickname := strings.TrimSpace(platform.JSString(res.UserInfo.Nickname))
	if n, ok := platform.JSNumber(res.StatusCode); !ok || n != 0 || secUID == "" || nickname == "" {
		return nil, notFoundError(uniqueID, detail)
	}
	hit := &userHit{
		secUID:   secUID,
		nickname: nickname,
		uniqueID: strings.TrimSpace(platform.JSString(res.UserInfo.UniqueID)),
	}
	if thumb := res.UserInfo.AvatarThumb; thumb != nil && len(thumb.URLList) > 0 && platform.JSTruthy(thumb.URLList[0]) {
		hit.avatar = platform.JSString(thumb.URLList[0])
	}
	return hit, nil
}

func notFoundError(uniqueID, detail string) error {
	if detail == "" {
		detail = "资料接口无此用户"
	}
	return fmt.Errorf("%w「%s」：%s（请检查抖音号，或改用用户主页链接）", errAccountNotFound, uniqueID, detail)
}

// liveInfo 直播状态补充信息;webRID 是可订阅的短号(unique_id 优先,其次非 0 short_id)。
type liveInfo struct {
	status *platform.LiveStatus
	webRID string
}

// fetchLiveInfo 网页版资料接口查直播状态(匿名可用,需 ABogus 签名 + ttwid)。
// 字段语义见 TS profile.ts:live_status 1=直播中;room_id_str 是长号,不能当订阅参数。
func fetchLiveInfo(ctx context.Context, sc *platform.ServiceContext, secUID string) (liveInfo, error) {
	signed, err := signDouyinURL(ctx, sc, profileAPI+"?"+profileParams(secUID), uaEnter)
	if err != nil {
		return liveInfo{}, err
	}
	res, err := sc.HTTP.Do(ctx, platform.Request{
		URL: signed,
		Headers: map[string]string{
			"user-agent": uaEnter,
			"referer":    "https://www.douyin.com/user/" + secUID,
			"cookie":     douyinCookie(ctx, sc),
		},
	})
	if err != nil {
		return liveInfo{}, err
	}
	if res.Status < 200 || res.Status >= 300 {
		return liveInfo{}, fmt.Errorf("HTTP %d: %s", res.Status, profileAPI)
	}
	var data profileOtherResponse
	if err := platform.UnmarshalJSON(platform.RawJSON(res.Body), &data); err != nil {
		return liveInfo{}, err
	}
	if n, ok := platform.JSNumber(data.StatusCode); !ok || n != 0 {
		return liveInfo{}, fmt.Errorf("抖音用户资料不可用:%s", platform.JSString(data.StatusMsg))
	}
	if data.User == nil {
		return liveInfo{}, fmt.Errorf("抖音用户资料为空(可能被风控)")
	}
	return liveInfo{status: liveStatusOf(data.User.LiveStatus), webRID: webRIDOf(data.User)}, nil
}

// profileParams 网页版资料接口参数(对齐 TS profile.ts 的 URLSearchParams 顺序)。
func profileParams(secUID string) string {
	params := url.Values{}
	for _, kv := range [][2]string{
		{"device_platform", "webapp"}, {"aid", "6383"}, {"channel", "channel_pc_web"},
		{"publish_video_strategy_type", "2"}, {"source", "channel_pc_web"},
		{"sec_user_id", secUID}, {"personal_center_strategy", "1"},
		{"profile_other_record_enable", "1"}, {"land_to", "1"}, {"cookie_enabled", "true"},
		{"screen_width", "1980"}, {"screen_height", "1080"}, {"browser_language", "zh-CN"},
		{"browser_platform", "Win32"}, {"browser_name", "Edge"},
		{"browser_version", "125.0.0.0"}, {"browser_online", "true"},
	} {
		params.Set(kv[0], kv[1])
	}
	return params.Encode()
}

// liveStatusOf 只认明确返回 0/1 的 live_status;缺失或异常留空,不臆造状态。
func liveStatusOf(raw any) *platform.LiveStatus {
	n, ok := platform.JSNumber(raw)
	if !ok {
		return nil
	}
	status := platform.LiveStatusOffline
	if n == 1 {
		status = platform.LiveStatusLive
	}
	return &status
}

// webRIDOf 可订阅短号:unique_id 优先,short_id 为 "0"/空时视为没有。
func webRIDOf(user *profileOtherUser) string {
	for _, raw := range []any{user.UniqueID, user.ShortID} {
		if value := strings.TrimSpace(platform.JSString(raw)); value != "" && value != "0" {
			return value
		}
	}
	return ""
}
