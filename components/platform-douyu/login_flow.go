// 斗鱼登录配方：纯 HTTP 扫码，支持通过 safeAuth 后台静默续期主站 Cookie。

package douyu

import (
	"net/url"
	"strings"
	"time"

	"mygo-host/platform/login"
)

const douyuRefreshInterval = 4 * 24 * time.Hour

// LoginFlow 返回斗鱼登录配方。
func LoginFlow() login.Flow {
	return login.Flow{
		ID:              "douyu",
		Label:           label,
		Color:           "#ff5e23",
		Hosts:           []string{"douyu.com"},
		Origin:          "https://www.douyu.com",
		LoginCookie:     "acf_auth",
		Timeout:         300 * time.Second,
		TrustCookies:    true,
		Check:           douyuLoggedIn,
		HTTPStart:       douyuHTTPStart,
		HTTPPoll:        douyuHTTPPoll,
		UserHint:        douyuUser,
		RefreshInterval: douyuRefreshInterval,
		Refresh:         douyuHTTPRefresh,
	}
}

func validCookieVal(v string) bool {
	trimmed := strings.TrimSpace(v)
	return trimmed != "" && !strings.EqualFold(trimmed, "deleted")
}

func douyuLoggedIn(cookies map[string]string) bool {
	return validCookieVal(cookies["acf_auth"]) || validCookieVal(cookies["dy_auth"])
}

func douyuUser(cookies map[string]string) string {
	if nick := decodeCookieVal(cookies["acf_nickname"]); validCookieVal(nick) {
		return nick
	}
	if validCookieVal(cookies["acf_uid"]) {
		return cookies["acf_uid"]
	}
	return ""
}

func decodeCookieVal(raw string) string {
	if raw == "" {
		return ""
	}
	decoded, err := url.PathUnescape(raw)
	if err != nil {
		return raw
	}
	return decoded
}
