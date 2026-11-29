// 服务面单测：登录态以 cookie 镜像为准、登录成功镜像进 credentials.json、
// 退出登录清域 cookie、刷新复用 pin、旧轮询不误关心会话、密钥脱敏。
// 平台私有配方不在这里测，见各 platform-* 包的 login*_test.go。

package credentials

import (
	"context"
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"mygo-host/components/platform-bangumi"
	"mygo-host/components/platform-tmdb"
	"mygo-host/platform"
	"mygo-host/platform/login"
	"mygo-host/platform/login/logintest"
)

func newTestService(t *testing.T, b login.Browser) (*Service, *platform.Credentials) {
	t.Helper()
	creds := platform.NewCredentials(filepath.Join(t.TempDir(), "credentials.json"))
	svc, _, err := NewService(creds, b, nil, t.Logf, []login.Flow{
		fakeFlow("weibo", "微博", []string{"weibo.com", "weibo.cn"}, "SUB"),
		fakeFlow("xhs", "小红书", []string{"xiaohongshu.com"}, "user_id"),
		fakeFlow("douyin", "抖音", []string{"douyin.com"}, "sessionid"),
		fakeFlow("douban", "豆瓣", []string{"douban.com"}, "dbcl2"),
		fakeFlow("bili", "B站", []string{"bilibili.com"}, "SESSDATA"),
	}, []platform.KeySpec{
		{Name: tmdb.KeyName, Label: tmdb.KeyLabel},
		{Name: bangumi.KeyName, Label: bangumi.KeyLabel},
	})
	if err != nil {
		t.Fatal(err)
	}
	return svc, creds
}

func fakeFlow(id, label string, hosts []string, loginCookie string) login.Flow {
	return login.Flow{
		ID: id, Label: label, Hosts: hosts, Origin: "https://example.com",
		LoginCookie: loginCookie, Timeout: time.Minute, TrustCookies: true,
	}
}

// browserFlow 模拟需要登录页的浏览器平台：Open 固定返回 already。
func browserFlow(id, label string, loginCookie string, already bool) login.Flow {
	f := fakeFlow(id, label, []string{"example.com"}, loginCookie)
	f.TrustCookies = false
	f.BaselineCookie = loginCookie
	f.Open = func(context.Context, *login.Env, platform.BrowserPage) (string, bool, error) {
		return "", already, nil
	}
	return f
}

func cookie(name, value, domain string) platform.BrowserCookie {
	return platform.BrowserCookie{Name: name, Value: value, Domain: domain, Path: "/"}
}

func TestStatus(t *testing.T) {
	svc, creds := newTestService(t, &logintest.Browser{})
	if err := creds.Set("weibo", "SUB=s1; SUBP=12345"); err != nil {
		t.Fatal(err)
	}
	if err := creds.Set("xhs", "user_id=u1"); err != nil {
		t.Fatal(err)
	}
	res, err := svc.Status(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]PlatformStatus{}
	for _, p := range res.Platforms {
		byID[p.ID] = p
	}
	if !byID["weibo"].LoggedIn || byID["weibo"].User != "" || !byID["weibo"].Stored {
		t.Fatalf("weibo 状态 = %+v", byID["weibo"])
	}
	if !byID["xhs"].LoggedIn || !byID["xhs"].Stored {
		t.Fatalf("xhs 状态 = %+v", byID["xhs"])
	}
	if byID["douyin"].LoggedIn || byID["douban"].LoggedIn {
		t.Fatalf("douyin/douban 不应登录: %+v", byID)
	}
}

// -anon 只影响平台请求;登录态页仍应显示镜像里的已登录状态。
func TestStatusIgnoresAnonymous(t *testing.T) {
	svc, creds := newTestService(t, &logintest.Browser{})
	if err := creds.Set("douyin", "sessionid=s1"); err != nil {
		t.Fatal(err)
	}
	creds.SetAnonymous(true)
	res, err := svc.Status(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range res.Platforms {
		if p.ID == "douyin" && (!p.LoggedIn || !p.Stored) {
			t.Errorf("匿名模式下 douyin 状态 = %+v, want 已登录", p)
		}
	}
}

func TestLogoutClearsDomainAndMirror(t *testing.T) {
	b := &logintest.Browser{}
	svc, creds := newTestService(t, b)
	if err := creds.Set("weibo", "SUB=s1"); err != nil {
		t.Fatal(err)
	}
	res, err := svc.Logout(context.Background(), PlatformParams{Platform: "weibo"})
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Cleared) != 1 || len(b.Cleared[0]) != 2 {
		t.Fatalf("Logout = %+v cleared=%v", res, b.Cleared)
	}
	if got := strings.Join(b.Cleared[0], ","); got != "weibo.com,weibo.cn" {
		t.Fatalf("清除域名 = %s", got)
	}
	if _, ok := creds.Lookup("weibo"); ok {
		t.Fatal("退出登录后镜像未清除")
	}
}

func TestLoginStartAlreadyTrusted(t *testing.T) {
	b := &logintest.Browser{Cookies: []platform.BrowserCookie{
		cookie("SUB", "s1", ".weibo.com"), cookie("SUBP", "12345", ".weibo.com"),
	}}
	svc, creds := newTestService(t, b)
	if err := creds.Set("weibo", "SUB=s1"); err != nil {
		t.Fatal(err)
	}
	res, err := svc.LoginStart(context.Background(), PlatformParams{Platform: "weibo"})
	if err != nil {
		t.Fatal(err)
	}
	if res.State != "already" || b.DoAsCalls != 0 {
		t.Fatalf("LoginStart = %+v doAs=%d", res, b.DoAsCalls)
	}
	if got, _ := creds.Lookup("weibo"); !strings.Contains(got, "SUB=s1") {
		t.Fatalf("cookie 未镜像: %q", got)
	}
}

// 刷新会再次 LoginStart;已有登录 pin 时必须复用 CookiesAs,不能重新
// Acquire 同一 profile 把请求卡到旧会话释放。
func TestLoginStartRefreshReusesPinnedCookies(t *testing.T) {
	b := &logintest.Browser{Cookies: []platform.BrowserCookie{cookie("user_id", "u1", ".example.com")}}
	svc, _ := newTestService(t, b)
	svc.flows["xhs"] = browserFlow("xhs", "小红书", "user_id", true)
	svc.setSession(&login.Session{Platform: "xhs", UsedBrowser: true, Deadline: time.Now().Add(time.Minute)})
	_, _ = svc.LoginStart(context.Background(), PlatformParams{Platform: "xhs"})
	if b.CookieAs == 0 {
		t.Fatal("刷新未走 CookiesAs,会重新 Acquire 被 pin 住的 profile")
	}
}

// 浏览器路径返回 already 时也要镜像 cookie。
func TestLoginStartBrowserAlready(t *testing.T) {
	b := &logintest.Browser{
		Cookies: []platform.BrowserCookie{cookie("user_id", "u1", ".example.com")},
		Page:    &logintest.Page{},
	}
	svc, creds := newTestService(t, b)
	svc.flows["xhs"] = browserFlow("xhs", "小红书", "user_id", true)
	res, err := svc.LoginStart(context.Background(), PlatformParams{Platform: "xhs"})
	if err != nil {
		t.Fatal(err)
	}
	if res.State != "already" || b.DoAsCalls != 1 {
		t.Fatalf("LoginStart = %+v doAs=%d", res, b.DoAsCalls)
	}
	if got, _ := creds.Lookup("xhs"); !strings.Contains(got, "user_id=u1") {
		t.Fatalf("cookie 未镜像: %q", got)
	}
}

// 旧轮询迟到时不能删除/关闭刷新后创建的新会话。
func TestStalePollDoesNotDropNewSession(t *testing.T) {
	svc, _ := newTestService(t, &logintest.Browser{})
	old := &login.Session{Platform: "xhs", Deadline: time.Now().Add(time.Minute)}
	cur := &login.Session{Platform: "xhs", Deadline: time.Now().Add(time.Minute)}
	svc.setSession(cur)
	if svc.dropSessionIf("xhs", old) {
		t.Fatal("旧轮询不应删除新会话")
	}
	if svc.session("xhs") != cur {
		t.Fatal("新会话被旧轮询删除")
	}
}

func TestLoginPollMirrorsCookies(t *testing.T) {
	b := &logintest.Browser{Cookies: []platform.BrowserCookie{cookie("user_id", "u2", ".example.com")}}
	svc, creds := newTestService(t, b)
	svc.flows["xhs"] = browserFlow("xhs", "小红书", "user_id", false)
	svc.setSession(&login.Session{Platform: "xhs", BaselineUserID: "u1", Deadline: time.Now().Add(time.Minute)})
	res, err := svc.LoginPoll(context.Background(), PlatformParams{Platform: "xhs"})
	if err != nil {
		t.Fatal(err)
	}
	if res.State != "success" {
		t.Fatalf("LoginPoll = %+v", res)
	}
	if got, _ := creds.Lookup("xhs"); !strings.Contains(got, "user_id=u2") {
		t.Fatalf("cookie 未镜像: %q", got)
	}
}

func TestKeysMasking(t *testing.T) {
	svc, _ := newTestService(t, &logintest.Browser{})
	ctx := context.Background()
	if err := svc.SetKey(ctx, SetKeyParams{Name: "tmdb", Value: "  abcd1234  "}); err != nil {
		t.Fatal(err)
	}
	keys, err := svc.Keys(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(keys) != 2 || keys[0].Name != "bangumi" || keys[1].Name != "tmdb" {
		t.Fatalf("keys = %+v", keys)
	}
	if !keys[1].Set || keys[1].Masked != "••••1234" {
		t.Fatalf("tmdb 脱敏 = %+v", keys[1])
	}
	if err := svc.SetKey(ctx, SetKeyParams{Name: "tmdb", Value: ""}); err != nil {
		t.Fatal(err)
	}
	keys, _ = svc.Keys(ctx)
	if keys[1].Set {
		t.Fatalf("清除后仍标记已设置: %+v", keys[1])
	}
	if err := svc.SetKey(ctx, SetKeyParams{Name: "nope", Value: "x"}); err == nil {
		t.Fatal("未知密钥名应报错")
	}
}

func TestRefreshIfNeeded(t *testing.T) {
	now := time.Unix(1_700_500_000, 0)
	refreshCalls := 0
	var refreshErr error

	creds := platform.NewCredentials(filepath.Join(t.TempDir(), "credentials.json"))
	flow := fakeFlow("douyu", "斗鱼", []string{"douyu.com"}, "acf_auth")
	flow.RefreshInterval = 4 * 24 * time.Hour
	flow.Refresh = func(_ context.Context, _ *login.Env, cookies map[string]string) (map[string]string, error) {
		refreshCalls++
		if refreshErr != nil {
			return nil, refreshErr
		}
		out := map[string]string{}
		for k, v := range cookies {
			out[k] = v
		}
		out["acf_auth"] = "renewed_" + strconv.Itoa(refreshCalls)
		return out, nil
	}

	svc, _, err := NewService(creds, &logintest.Browser{}, nil, t.Logf, []login.Flow{flow}, nil)
	if err != nil {
		t.Fatal(err)
	}
	svc.nowFn = func() time.Time { return now }

	_ = creds.Set("douyu", "acf_auth=old; LTP0=keep")
	_ = creds.Set(refreshKey("douyu"), strconv.FormatInt(now.Add(-3*24*time.Hour).Unix(), 10))
	svc.RefreshIfNeeded(context.Background())
	if refreshCalls != 0 {
		t.Fatalf("未超阈值不应触发续期: calls=%d", refreshCalls)
	}

	// 超过 4 天 + 匿名模式：跳过。
	now = now.Add(2 * 24 * time.Hour)
	creds.SetAnonymous(true)
	svc.RefreshIfNeeded(context.Background())
	if refreshCalls != 0 {
		t.Fatalf("匿名模式不应触发续期: calls=%d", refreshCalls)
	}
	creds.SetAnonymous(false)

	// 续期失败：保留旧凭据且不刷新时间戳。
	oldTS, _ := creds.StoredLookup(refreshKey("douyu"))
	refreshErr = errors.New("network")
	svc.RefreshIfNeeded(context.Background())
	if refreshCalls != 1 {
		t.Fatalf("应尝试续期一次: calls=%d", refreshCalls)
	}
	if v, _ := creds.StoredLookup("douyu"); !strings.Contains(v, "acf_auth=old") {
		t.Fatalf("续期失败后旧 cookie 被覆盖: %q", v)
	}
	if ts, _ := creds.StoredLookup(refreshKey("douyu")); ts != oldTS {
		t.Fatalf("续期失败不应更新时间戳: %q vs %q", ts, oldTS)
	}

	// 续期成功：更新镜像与时间戳，紧接着再检查不重复刷新。
	refreshErr = nil
	svc.RefreshIfNeeded(context.Background())
	if refreshCalls != 2 {
		t.Fatalf("calls = %d, want 2", refreshCalls)
	}
	if v, _ := creds.StoredLookup("douyu"); !strings.Contains(v, "acf_auth=renewed_2") || !strings.Contains(v, "LTP0=keep") {
		t.Fatalf("续期成功镜像异常: %q", v)
	}
	svc.RefreshIfNeeded(context.Background())
	if refreshCalls != 2 {
		t.Fatalf("续期刚完成不应立即重刷: calls=%d", refreshCalls)
	}

	// Logout 同时清除 refreshed_at。
	if _, err := svc.Logout(context.Background(), PlatformParams{Platform: "douyu"}); err != nil {
		t.Fatal(err)
	}
	if _, ok := creds.StoredLookup(refreshKey("douyu")); ok {
		t.Fatal("Logout 后未清除 refreshed_at")
	}
}
