// 微博 Web Session 预热（补齐 XSRF-TOKEN/WBPSESS）与单条详情渠道（weibo:detail，含长文展开）。

package weibo

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	"mygo-host/platform"
	"mygo-host/platform/login"
)

const (
	weiboDetailChannelKey = "weibo:detail"
	weiboSessionTTL       = 20 * time.Minute
)

var (
	weiboShowAPI     = "https://weibo.com/ajax/statuses/show"
	weiboLongTextAPI = "https://weibo.com/ajax/statuses/longtext"
)

type weiboWebSession struct {
	cookie    string
	xsrf      string
	expiresAt time.Time
}

var weiboSessionCache = struct {
	mu sync.Mutex
	m  map[string]weiboWebSession
}{m: map[string]weiboWebSession{}}

func resetWebSessionCache() {
	weiboSessionCache.mu.Lock()
	weiboSessionCache.m = map[string]weiboWebSession{}
	weiboSessionCache.mu.Unlock()
}

func invalidateWebSession(baseCookie string) {
	weiboSessionCache.mu.Lock()
	delete(weiboSessionCache.m, baseCookie)
	weiboSessionCache.mu.Unlock()
}

// warmWeiboWebSession 访问 weibo.com 页面交换 XSRF-TOKEN 与 WBPSESS（ajax 接口必带，否则 ok=-100）。
func warmWeiboWebSession(ctx context.Context, sc *platform.ServiceContext, uid, baseCookie string) (string, string, error) {
	weiboSessionCache.mu.Lock()
	if hit, ok := weiboSessionCache.m[baseCookie]; ok && time.Now().Before(hit.expiresAt) {
		weiboSessionCache.mu.Unlock()
		return hit.cookie, hit.xsrf, nil
	}
	weiboSessionCache.mu.Unlock()

	cookies := login.ParseCookiePairs(baseCookie)
	target := weiboWebOrigin + "/"
	if uid != "" {
		target = weiboWebOrigin + "/u/" + uid
	}
	for i := 0; i < 5; i++ {
		res, err := sc.HTTP.Do(ctx, platform.Request{
			URL:        target,
			NoRedirect: true,
			Headers: map[string]string{
				"cookie":     login.CookieHeader(cookies),
				"user-agent": platform.DefaultUA,
				"accept":     "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8",
			},
		})
		if err != nil {
			return baseCookie, cookies["XSRF-TOKEN"], err
		}
		login.MergeSetCookies(cookies, res.Headers["set-cookie"])
		if res.Status >= 300 && res.Status < 400 {
			next, rErr := login.ResolveRedirect(target, res.Headers["location"])
			if rErr != nil {
				break
			}
			target = next
			continue
		}
		break
	}
	merged := login.CookieHeader(cookies)
	if merged == "" {
		merged = baseCookie
	}
	xsrf := cookies["XSRF-TOKEN"]
	if xsrf != "" {
		weiboSessionCache.mu.Lock()
		weiboSessionCache.m[baseCookie] = weiboWebSession{
			cookie:    merged,
			xsrf:      xsrf,
			expiresAt: time.Now().Add(weiboSessionTTL),
		}
		weiboSessionCache.mu.Unlock()
	}
	return merged, xsrf, nil
}

func weiboAjaxHeaders(uid, cookie, xsrf string) map[string]string {
	referer := weiboWebOrigin + "/"
	if uid != "" {
		referer = weiboWebOrigin + "/u/" + uid
	}
	h := map[string]string{
		"cookie":           cookie,
		"referer":          referer,
		"accept":           "application/json, text/plain, */*",
		"x-requested-with": "XMLHttpRequest",
		"user-agent":       platform.DefaultUA,
	}
	if xsrf != "" {
		h["x-xsrf-token"] = xsrf
	}
	return h
}

type detailChannelDef struct{ sc *platform.ServiceContext }

func (c *detailChannelDef) Key() string         { return weiboDetailChannelKey }
func (c *detailChannelDef) Name() string        { return "微博动态详情" }
func (c *detailChannelDef) Kind() platform.Kind { return platform.KindSocial }
func (c *detailChannelDef) SourceInfoTpl() []platform.SourceInfoField {
	return []platform.SourceInfoField{
		{Key: "id", Label: "微博 ID 或 mblogid", Required: platform.Bool(true)},
	}
}
func (c *detailChannelDef) DefaultInfo() platform.SourceInfo { return nil }
func (c *detailChannelDef) GetSource(info platform.SourceInfo) platform.DataSource {
	return &detailSource{sc: c.sc, id: strings.TrimSpace(info["id"])}
}

type detailSource struct {
	sc *platform.ServiceContext
	id string
}

func (s *detailSource) Fetch(ctx context.Context) (platform.FetchResult, error) {
	if s.id == "" {
		return platform.FetchResult{}, errors.New("weibo:detail 需要 id")
	}
	if s.sc.HTTP == nil || s.sc.Creds == nil {
		return platform.FetchResult{}, errors.New("微博详情需要登录态：请到「登录态与密钥」页扫码登录微博（dev 模式需加 -anon=false）")
	}
	baseCookie, _ := s.sc.Creds.ResolveCookie(nil, "weibo")
	if baseCookie == "" {
		return platform.FetchResult{}, errors.New("微博详情需要登录态：请到「登录态与密钥」页扫码登录微博（dev 模式需加 -anon=false）")
	}
	post, err := fetchWeiboDetailWithWarmup(ctx, s.sc, s.id, baseCookie)
	if err != nil {
		return platform.FetchResult{}, err
	}
	item := mapWeiboPost("", post, s.sc.NowMs())
	item.SourceID = weiboDetailChannelKey
	return platform.FetchResult{Items: []platform.Item{item}}, nil
}

func fetchWeiboDetailWithWarmup(ctx context.Context, sc *platform.ServiceContext, id, baseCookie string) (weiboPost, error) {
	post, retryRisk, err := fetchWeiboDetailOnce(ctx, sc, id, baseCookie)
	if err != nil && retryRisk {
		invalidateWebSession(baseCookie)
		post, _, err = fetchWeiboDetailOnce(ctx, sc, id, baseCookie)
	}
	return post, err
}

func fetchWeiboDetailOnce(ctx context.Context, sc *platform.ServiceContext, id, baseCookie string) (weiboPost, bool, error) {
	cookie, xsrf, err := warmWeiboWebSession(ctx, sc, "", baseCookie)
	if err != nil && cookie == "" {
		return weiboPost{}, false, err
	}
	q := url.Values{"id": {id}}
	res, err := sc.HTTP.Do(ctx, platform.Request{
		URL:     weiboShowAPI + "?" + q.Encode(),
		Headers: weiboAjaxHeaders("", cookie, xsrf),
	})
	if err != nil {
		return weiboPost{}, false, err
	}
	if res.Status < 200 || res.Status >= 300 {
		return weiboPost{}, false, fmt.Errorf("微博详情 HTTP %d", res.Status)
	}
	var payload struct {
		OK  any    `json:"ok"`
		Msg string `json:"msg"`
		weiboPost
	}
	if err := json.Unmarshal([]byte(res.Body), &payload); err != nil {
		return weiboPost{}, false, err
	}
	if okVal, hasOK := platform.JSNumber(payload.OK); hasOK && okVal != 1 {
		msg := payload.Msg
		if msg == "" {
			msg = "ok=" + platform.JSString(payload.OK)
		}
		return weiboPost{}, okVal == -100, errors.New(msg)
	}
	post := payload.weiboPost
	if post.IsLongText {
		longID := post.MblogID
		if longID == "" {
			longID = id
		}
		if full := fetchWeiboLongText(ctx, sc, longID, cookie, xsrf); full != "" {
			post.TextRaw = full
		}
	}
	return post, false, nil
}

func fetchWeiboLongText(ctx context.Context, sc *platform.ServiceContext, id, cookie, xsrf string) string {
	res, err := sc.HTTP.Do(ctx, platform.Request{
		URL:     weiboLongTextAPI + "?id=" + url.QueryEscape(id),
		Headers: weiboAjaxHeaders("", cookie, xsrf),
	})
	if err != nil || res.Status < 200 || res.Status >= 300 {
		return ""
	}
	var body struct {
		OK   any `json:"ok"`
		Data *struct {
			LongTextContent string `json:"longTextContent"`
		} `json:"data"`
	}
	if json.Unmarshal([]byte(res.Body), &body) != nil || body.Data == nil {
		return ""
	}
	return strings.TrimSpace(body.Data.LongTextContent)
}
