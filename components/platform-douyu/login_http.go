// 斗鱼纯 HTTP 扫码与续期：passport generateCode → scan/auth → www.douyu.com/api/passport/login 换主站 Cookie；
// 超过 RefreshInterval 后使用保留的 LTP0 调 passport safeAuth 续期主站 Cookie。

package douyu

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"mygo-host/platform"
	"mygo-host/platform/login"
)

const (
	douyuQRGenerateURL = "https://passport.douyu.com/scan/generateCode"
	douyuQRAuthURL     = "https://passport.douyu.com/japi/scan/auth"
	douyuLoginReferer  = "https://passport.douyu.com/index/login?type=login&client_id=1"
	douyuMainOrigin    = "https://www.douyu.com"
	douyuMainLoginPath = "/api/passport/login"
	douyuSafeAuthURL   = "https://passport.douyu.com/lapi/passport/iframe/safeAuth"
	douyuPollGap       = 2 * time.Second
	douyuCookieDomain  = ".douyu.com"
)

type douyuSession struct {
	code            string
	passportCookies map[string]string
	lastPoll        time.Time
}

func createDeviceCookies() (map[string]string, error) {
	const alphabet = "0123456789abcdefghijklmnopqrstuvwxyz"
	buf := make([]byte, 31)
	if _, err := rand.Read(buf); err != nil {
		return nil, err
	}
	var sb strings.Builder
	sb.Grow(32)
	sb.WriteByte('b')
	for _, b := range buf {
		sb.WriteByte(alphabet[int(b)%len(alphabet)])
	}
	deviceID := sb.String()
	return map[string]string{
		"dy_did":   deviceID,
		"acf_did":  deviceID,
		"game_did": deviceID,
	}, nil
}

func douyuHTTPStart(ctx context.Context, env *login.Env, sess *login.Session) (string, string, error) {
	if env.HTTP == nil {
		return "", "", errors.New("douyu 扫码: 缺少 HTTP 客户端")
	}
	passportCookies, err := createDeviceCookies()
	if err != nil {
		return "", "", err
	}
	form := url.Values{"client_id": {"1"}, "isMultiAccount": {"0"}}.Encode()
	cctx, cancel := context.WithTimeout(ctx, login.HTTPTimeout)
	defer cancel()
	res, err := env.HTTP.Do(cctx, platform.Request{
		URL:        douyuQRGenerateURL,
		Method:     "POST",
		NoRedirect: true,
		Headers: map[string]string{
			"content-type":     "application/x-www-form-urlencoded; charset=UTF-8",
			"x-requested-with": "XMLHttpRequest",
			"user-agent":       clientUA,
			"referer":          douyuLoginReferer,
			"cookie":           login.CookieHeader(passportCookies),
		},
		Body: form,
	})
	if err != nil {
		return "", "", err
	}
	if res.Status < 200 || res.Status >= 300 {
		return "", "", fmt.Errorf("douyu 扫码: 接口请求失败（%d）", res.Status)
	}
	login.MergeSetCookies(passportCookies, res.Headers["set-cookie"])
	var body struct {
		Error int    `json:"error"`
		Msg   string `json:"msg"`
		Data  struct {
			Code   string `json:"code"`
			Expire int    `json:"expire"`
			URL    string `json:"url"`
		} `json:"data"`
	}
	if err := platform.UnmarshalJSON(res.Raw, &body); err != nil {
		return "", "", err
	}
	if body.Error != 0 || body.Data.Code == "" || body.Data.URL == "" {
		return "", "", errors.New("douyu 扫码: " + login.Fallback(body.Msg, "取码失败"))
	}
	if body.Data.Expire > 0 {
		sess.Deadline = time.Now().Add(time.Duration(body.Data.Expire) * time.Second)
	}
	sess.Data = &douyuSession{code: body.Data.Code, passportCookies: passportCookies}
	return "", body.Data.URL, nil
}

func douyuHTTPPoll(ctx context.Context, env *login.Env, sess *login.Session) (bool, map[string]string, string, error) {
	if env.HTTP == nil {
		return false, nil, "", errors.New("douyu 扫码: 缺少 HTTP 客户端")
	}
	ds, _ := sess.Data.(*douyuSession)
	if ds == nil || ds.code == "" {
		return false, nil, "", errors.New("douyu 登录会话缺失")
	}
	if time.Since(ds.lastPoll) < douyuPollGap {
		return false, nil, "", nil
	}
	ds.lastPoll = time.Now()
	q := url.Values{
		"time": {strconv.FormatInt(time.Now().UnixMilli(), 10)},
		"code": {ds.code},
	}
	cctx, cancel := context.WithTimeout(ctx, login.HTTPTimeout)
	defer cancel()
	res, err := login.GetNoRedirect(cctx, env.HTTP, douyuQRAuthURL+"?"+q.Encode(), map[string]string{
		"cookie":           login.CookieHeader(ds.passportCookies),
		"x-requested-with": "XMLHttpRequest",
		"user-agent":       clientUA,
		"referer":          douyuLoginReferer,
	})
	if err != nil {
		return false, nil, "", err
	}
	if res.Status < 200 || res.Status >= 300 {
		return false, nil, "", fmt.Errorf("douyu 扫码: 状态轮询失败（%d）", res.Status)
	}
	var body struct {
		Error   int    `json:"error"`
		Msg     string `json:"msg"`
		Message string `json:"message"`
		Data    struct {
			URL string `json:"url"`
		} `json:"data"`
	}
	if err := platform.UnmarshalJSON(res.Raw, &body); err != nil {
		return false, nil, "", err
	}
	switch body.Error {
	case -2, 1:
		return false, nil, "", nil
	case -3, 2:
		return false, nil, "", login.ErrExpired
	case 0:
	default:
		msg := login.Fallback(body.Msg, login.Fallback(body.Message, "斗鱼登录失败"))
		return false, nil, "", errors.New("douyu 扫码: " + msg)
	}
	if body.Data.URL == "" {
		return false, nil, "", errors.New("douyu 扫码已确认，但未返回主站登录地址")
	}
	login.MergeSetCookies(ds.passportCookies, res.Headers["set-cookie"])
	mainLoginURL, err := normalizeDouyuMainLoginURL(body.Data.URL)
	if err != nil {
		return false, nil, "", err
	}
	mainCookies, nickname, err := fetchDouyuMainCookies(cctx, env, ds.passportCookies, mainLoginURL)
	if err != nil {
		return false, nil, "", err
	}
	env.InjectCookies(ctx, douyuCookieDomain, mainCookies)

	stored := cloneWithoutLTP0(mainCookies)
	if ltp0 := cookieLookupFold(ds.passportCookies, "LTP0"); ltp0 != "" {
		stored["LTP0"] = ltp0
	}
	user := decodeCookieVal(nickname)
	if !validCookieVal(user) {
		user = douyuUser(mainCookies)
	}
	return true, stored, user, nil
}

func normalizeDouyuMainLoginURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme+"://"+u.Host != douyuMainOrigin || u.Path != douyuMainLoginPath {
		return "", errors.New("douyu 扫码: 主站登录地址无效")
	}
	q := u.Query()
	if !q.Has("callback") {
		q.Set("callback", "appClient_json_callback")
	}
	if !q.Has("_") {
		q.Set("_", strconv.FormatInt(time.Now().UnixMilli(), 10))
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}

func fetchDouyuMainCookies(
	ctx context.Context,
	env *login.Env,
	passportCookies map[string]string,
	mainLoginURL string,
) (map[string]string, string, error) {
	res, err := login.GetNoRedirect(ctx, env.HTTP, mainLoginURL, map[string]string{
		"cookie":     login.CookieHeader(passportCookies),
		"referer":    douyuMainOrigin + "/",
		"user-agent": clientUA,
	})
	if err != nil {
		return nil, "", err
	}
	if res.Status < 200 || res.Status >= 300 {
		return nil, "", fmt.Errorf("douyu 扫码: 主站换票失败（%d）", res.Status)
	}
	var mainBody struct {
		Error *int   `json:"error"`
		Msg   string `json:"msg"`
		Data  struct {
			Nickname string `json:"nickname"`
		} `json:"data"`
	}
	if ok, err := login.DecodeJSONP(res.Body, &mainBody); err == nil && ok {
		if mainBody.Error != nil && *mainBody.Error != 0 {
			return nil, "", errors.New("douyu 扫码: 主站登录失败")
		}
	}
	mainCookies := map[string]string{}
	if didVal := cookieLookupFold(passportCookies, "dy_did"); didVal != "" {
		mainCookies["dy_did"] = didVal
	}
	login.MergeSetCookies(mainCookies, res.Headers["set-cookie"])
	mainCookies = cloneWithoutLTP0(mainCookies)
	uid, uidErr := strconv.ParseInt(mainCookies["acf_uid"], 10, 64)
	if uidErr != nil || uid <= 0 || !douyuLoggedIn(mainCookies) {
		return nil, "", errors.New("douyu 扫码成功但未取到有效登录凭证")
	}
	return mainCookies, mainBody.Data.Nickname, nil
}

func douyuHTTPRefresh(ctx context.Context, env *login.Env, cookies map[string]string) (map[string]string, error) {
	if env.HTTP == nil {
		return nil, errors.New("斗鱼刷新缺少 HTTP 客户端")
	}
	ltp0 := cookieLookupFold(cookies, "LTP0")
	if ltp0 == "" {
		return nil, nil
	}
	activeDID := cookieLookupFold(cookies, "dy_did")
	if activeDID == "" {
		activeDID = cookieLookupFold(cookies, "acf_did")
	}
	if activeDID == "" {
		return nil, errors.New("斗鱼刷新缺少 dy_did")
	}
	nowMs := strconv.FormatInt(time.Now().UnixMilli(), 10)
	q := url.Values{
		"client_id": {"1"},
		"t":         {nowMs},
		"_":         {nowMs},
		"callback":  {"axiosJsonpCallback"},
	}
	cctx, cancel := context.WithTimeout(ctx, login.HTTPTimeout)
	defer cancel()
	res, err := login.GetNoRedirect(cctx, env.HTTP, douyuSafeAuthURL+"?"+q.Encode(), map[string]string{
		"cookie":     "dy_did=" + activeDID + "; LTP0=" + ltp0,
		"user-agent": clientUA,
		"referer":    douyuMainOrigin + "/",
		"origin":     douyuMainOrigin,
	})
	if err != nil {
		return nil, errors.New("斗鱼刷新请求失败")
	}
	if res.Status < 200 || res.Status >= 300 {
		return nil, fmt.Errorf("斗鱼刷新请求失败（%d）", res.Status)
	}
	var body struct {
		Error *int `json:"error"`
	}
	if ok, err := login.DecodeJSONP(res.Body, &body); err == nil && ok {
		if body.Error != nil && *body.Error != 0 {
			return nil, errors.New("斗鱼刷新登录态失败")
		}
	}
	setRaw := res.Headers["set-cookie"]
	if !hasValidSetCookie(setRaw) {
		return nil, errors.New("斗鱼刷新未返回 Cookie")
	}

	mainCookies := cloneWithoutLTP0(cookies)
	login.MergeSetCookies(mainCookies, setRaw)
	mainCookies = cloneWithoutLTP0(mainCookies)
	origUID := cookies["acf_uid"]
	if (origUID != "" && mainCookies["acf_uid"] != origUID) || !douyuLoggedIn(mainCookies) {
		return nil, errors.New("斗鱼刷新账号 UID 不匹配")
	}
	env.InjectCookies(ctx, douyuCookieDomain, mainCookies)

	merged := cloneWithoutLTP0(mainCookies)
	merged["LTP0"] = ltp0
	return merged, nil
}

func hasValidSetCookie(raw string) bool {
	tmp := map[string]string{}
	login.MergeSetCookies(tmp, raw)
	return len(tmp) > 0
}

func cloneWithoutLTP0(src map[string]string) map[string]string {
	dst := make(map[string]string, len(src))
	for k, v := range src {
		if strings.EqualFold(k, "ltp0") || v == "" {
			continue
		}
		dst[k] = v
	}
	return dst
}

func cookieLookupFold(cookies map[string]string, target string) string {
	if v := cookies[target]; v != "" {
		return v
	}
	for k, v := range cookies {
		if strings.EqualFold(k, target) && v != "" {
			return v
		}
	}
	return ""
}
