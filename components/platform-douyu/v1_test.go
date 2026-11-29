// 斗鱼 H5Play V1 协议单测:MD5 auth、Date 校时、Cookie 清洗/DID 复用、5 分钟缓存与 legacy 降级。

package douyu

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"mygo-host/platform"
)

func TestDouyuCookieAndDID(t *testing.T) {
	// 同时存在 acf_auth 与 dy_auth（扫码登录典型下发）：保留 acf_* + dy_did，剔除 dy_auth/LTP0/无关字段。
	cookie, gotDID := douyuCookieAndDID("LTP0=secret; dy_auth=token123; acf_auth=newauth; acf_uid=99; dy_did=dydid999; acf_did=acfdid111; foo=bar")
	if gotDID != "dydid999" {
		t.Fatalf("gotDID = %q, want dydid999", gotDID)
	}
	if strings.Contains(cookie, "LTP0") || strings.Contains(cookie, "dy_auth") || strings.Contains(cookie, "foo=") {
		t.Fatalf("unexpected leaked cookie keys in %q", cookie)
	}
	if !strings.Contains(cookie, "acf_auth=newauth") || !strings.Contains(cookie, "acf_uid=99") || !strings.Contains(cookie, "dy_did=dydid999") {
		t.Fatalf("expected kept pairs missing in %q", cookie)
	}

	// 缺失 acf_auth 时回退保留 dy_auth + dy_did，隔离 acf_*。
	cookie2, gotDID2 := douyuCookieAndDID("acf_did=acfdid222; LTP0=abc; foo=bar; dy_auth=onlydy; acf_uid=99")
	if gotDID2 != "acfdid222" {
		t.Fatalf("gotDID2 = %q, want acfdid222", gotDID2)
	}
	if strings.Contains(cookie2, "LTP0") || strings.Contains(cookie2, "acf_") || strings.Contains(cookie2, "foo=") || !strings.Contains(cookie2, "dy_auth=onlydy") {
		t.Fatalf("cookie2 = %q unexpected", cookie2)
	}
}

func TestComputeV1Auth(t *testing.T) {
	u := "rand0"
	key := "secretKey"
	for i := 0; i < 1000; i++ {
		u = md5Hex(u + key)
	}
	wantNormal := md5Hex(u + key + "99991700000000")
	if got := computeV1Auth("rand0", key, 1000, 0, "9999", 1700000000); got != wantNormal {
		t.Fatalf("normal auth = %q, want %q", got, wantNormal)
	}
	wantSpecial := md5Hex(u + key)
	if got := computeV1Auth("rand0", key, 1000, 1, "9999", 1700000000); got != wantSpecial {
		t.Fatalf("special auth = %q, want %q", got, wantSpecial)
	}
}

func TestResolveStreamsV1CacheDateCookieAndMultiQuality(t *testing.T) {
	origBase := baseURL
	defer func() { baseURL = origBase }()

	var nowMs int64 = 1795950000 * 1000 // intentional clock skew (-3600s vs server Date header)
	expectedTs := func() string {
		return strconv.FormatInt(nowMs/1000+3600, 10)
	}

	encCalls := 0
	var playForms []url.Values
	var gotCookie string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, v1EncPath):
			encCalls++
			gotCookie = r.Header.Get("Cookie")
			if got := r.URL.Query().Get("did"); got != "custom_did_1" {
				t.Fatalf("enc did = %q, want custom_did_1", got)
			}
			w.Header().Set("Date", time.Unix(nowMs/1000+3600, 0).UTC().Format(http.TimeFormat))
			_ = json.NewEncoder(w).Encode(map[string]any{
				"error": 0,
				"data": map[string]any{
					"key":        "k1",
					"rand_str":   "r1",
					"enc_time":   2,
					"enc_data":   "enc_blob",
					"is_special": 0,
				},
			})
		case strings.HasPrefix(r.URL.Path, v1PlayPath):
			if err := r.ParseForm(); err != nil {
				t.Fatal(err)
			}
			playForms = append(playForms, r.PostForm)
			if r.PostForm.Get("tt") != expectedTs() {
				t.Fatalf("tt = %q, want expected calibrated ts %q", r.PostForm.Get("tt"), expectedTs())
			}
			rate := r.PostForm.Get("rate")
			if rate == "0" {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"error": 0,
					"data": map[string]any{
						"rtmp_url":  "https://cdn.example.com/live",
						"rtmp_live": "room_8M.flv?k=1&amp;v=2",
						"rtmp_cdn":  "hw-h5",
						"rate":      8,
						"multirates": []map[string]any{
							{"name": "蓝光8M", "rate": 8},
							{"name": "高清", "rate": 2},
						},
						"cdnsWithName": []map[string]any{
							{"cdn": "scdn"},
							{"cdn": "hw-h5"},
						},
					},
				})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"error": 0,
				"data": map[string]any{
					"rtmp_url":  "https://cdn.example.com/live",
					"rtmp_live": "room_" + rate + ".flv",
					"rtmp_cdn":  r.PostForm.Get("cdn"),
					"rate":      2,
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	baseURL = srv.URL
	defaultV1EncCache.invalidate("custom_did_1")
	defer defaultV1EncCache.invalidate("custom_did_1")

	creds := platform.NewCredentials(filepath.Join(t.TempDir(), "creds.json"))
	_ = creds.Set("douyu", "LTP0=ban; acf_auth=keep_auth; dy_auth=drop_dy; PHPSESSID=drop; dy_did=custom_did_1")
	sc := &platform.ServiceContext{
		HTTP:  platform.NewHostClient(),
		Creds: creds,
		Now:   func() int64 { return nowMs },
	}

	streams, err := resolveStreams(context.Background(), sc, "666")
	if err != nil {
		t.Fatal(err)
	}
	if len(streams) != 2 {
		t.Fatalf("len(streams) = %d, want 2", len(streams))
	}
	if *streams[0].Quality != "蓝光8M" || !strings.Contains(streams[0].URL, "k=1&v=2") {
		t.Fatalf("stream[0] unexpected: %+v", streams[0])
	}
	if *streams[1].Quality != "高清" {
		t.Fatalf("stream[1] unexpected: %+v", streams[1])
	}
	if strings.Contains(gotCookie, "LTP0") || strings.Contains(gotCookie, "dy_auth") || strings.Contains(gotCookie, "PHPSESSID") {
		t.Fatalf("cookie sent to server leaked restricted keys: %q", gotCookie)
	}
	if !strings.Contains(gotCookie, "acf_auth=keep_auth") || !strings.Contains(gotCookie, "dy_did=custom_did_1") {
		t.Fatalf("expected acf_auth + dy_did missing in %q", gotCookie)
	}
	if len(playForms) < 2 || playForms[1].Get("cdn") != "hw-h5" {
		t.Fatalf("expected non-scdn hw-h5 before scdn, got %+v", playForms)
	}

	// Second call within 5 minutes hits cache.
	nowMs += 60 * 1000
	if _, err := resolveStreams(context.Background(), sc, "666"); err != nil {
		t.Fatal(err)
	}
	if encCalls != 1 {
		t.Fatalf("encCalls = %d within TTL, want 1", encCalls)
	}

	// Advance past 5 minutes -> cache expires and fetches encryption again.
	nowMs += 5 * 60 * 1000
	if _, err := resolveStreams(context.Background(), sc, "666"); err != nil {
		t.Fatal(err)
	}
	if encCalls != 2 {
		t.Fatalf("encCalls = %d after TTL, want 2", encCalls)
	}
}

func TestResolveStreamsV1CacheInvalidationAndLegacyFallback(t *testing.T) {
	origBase := baseURL
	defer func() { baseURL = origBase }()

	const testDID = did
	defaultV1EncCache.invalidate(testDID)
	defer defaultV1EncCache.invalidate(testDID)

	// Pre-populate stale cache entry, then return V1 API error on first play and succeed after refresh.
	defaultV1EncCache.set(testDID, v1EncDesc{Key: "stale", RandStr: "r", EncTime: 1, EncData: "e"}, 1700000000, 1700000000*1000)

	encCalls := 0
	playCalls := 0
	legacyCalls := 0
	failAllV1 := false

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, v1EncPath):
			if failAllV1 {
				http.Error(w, "v1 down", http.StatusBadGateway)
				return
			}
			encCalls++
			_ = json.NewEncoder(w).Encode(map[string]any{
				"error": 0,
				"data": map[string]any{
					"key":        "fresh",
					"rand_str":   "r2",
					"enc_time":   1,
					"enc_data":   "enc2",
					"is_special": 1,
				},
			})
		case strings.HasPrefix(r.URL.Path, v1PlayPath):
			playCalls++
			if err := r.ParseForm(); err != nil {
				t.Fatal(err)
			}
			if r.PostForm.Get("enc_data") == "e" {
				_ = json.NewEncoder(w).Encode(map[string]any{"error": 1002, "msg": "expired"})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"error": 0,
				"data": map[string]any{
					"rtmp_url":  "https://cdn.example.com/live",
					"rtmp_live": "fresh.flv",
					"rtmp_cdn":  "hw-h5",
					"rate":      0,
				},
			})
		case strings.HasPrefix(r.URL.Path, "/swf_api/homeH5Enc"):
			legacyCalls++
			http.Error(w, "stop after proving fallback", http.StatusInternalServerError)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	baseURL = srv.URL

	sc := &platform.ServiceContext{
		HTTP: platform.NewHostClient(),
		Now:  func() int64 { return 1700000010 * 1000 },
	}
	streams, err := resolveStreams(context.Background(), sc, "777")
	if err != nil {
		t.Fatal(err)
	}
	if encCalls != 1 || playCalls != 2 || len(streams) != 1 {
		t.Fatalf("unexpected retry behavior: encCalls=%d playCalls=%d streams=%d", encCalls, playCalls, len(streams))
	}

	failAllV1 = true
	defaultV1EncCache.invalidate(testDID)
	_, err = resolveStreams(context.Background(), sc, "777")
	if err == nil || legacyCalls != 1 {
		t.Fatalf("expected fallback to hit legacy homeH5Enc once, legacyCalls=%d err=%v", legacyCalls, err)
	}
}

func TestResolveLivePlayExplicitCookieOverridesCreds(t *testing.T) {
	origBase := baseURL
	defer func() { baseURL = origBase }()

	var seenCookies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenCookies = append(seenCookies, r.Header.Get("Cookie"))
		switch {
		case strings.HasPrefix(r.URL.Path, v1EncPath):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"error": 0,
				"data": map[string]any{
					"key": "k", "rand_str": "r", "enc_time": 1, "enc_data": "e", "is_special": 1,
				},
			})
		case strings.HasPrefix(r.URL.Path, v1PlayPath):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"error": 0,
				"data":  map[string]any{"rtmp_url": "https://cdn.example.com/live", "rtmp_live": "room.flv", "rate": 0},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	baseURL = srv.URL
	defaultV1EncCache.invalidate("explicit_did")
	defer defaultV1EncCache.invalidate("explicit_did")

	creds := platform.NewCredentials(filepath.Join(t.TempDir(), "creds.json"))
	_ = creds.Set("douyu", "acf_auth=default_auth; dy_did=default_did")
	sc := &platform.ServiceContext{HTTP: platform.NewHostClient(), Creds: creds}
	pb := newPlayback(sc)

	streams, err := pb.ResolveLivePlay(context.Background(), "888", platform.ResolveInfo{
		"cookie": "LTP0=drop; acf_auth=explicit_auth; dy_did=explicit_did; extra=drop",
	})
	if err != nil || len(streams) != 1 {
		t.Fatalf("ResolveLivePlay err=%v streams=%d", err, len(streams))
	}
	if len(seenCookies) < 2 || seenCookies[0] != "acf_auth=explicit_auth; dy_did=explicit_did" {
		t.Fatalf("seenCookies = %+v, want cleaned explicit cookie", seenCookies)
	}
}

func TestResolveStreamsV1SilentDowngradeDedup(t *testing.T) {
	origBase := baseURL
	defer func() { baseURL = origBase }()

	const testDID = did
	defaultV1EncCache.invalidate(testDID)
	defer defaultV1EncCache.invalidate(testDID)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, v1EncPath):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"error": 0,
				"data": map[string]any{
					"key": "k", "rand_str": "r", "enc_time": 1, "enc_data": "e", "is_special": 1,
				},
			})
		case strings.HasPrefix(r.URL.Path, v1PlayPath):
			if err := r.ParseForm(); err != nil {
				t.Fatal(err)
			}
			rate := r.PostForm.Get("rate")
			appliedRate := 4
			liveFile := "room_4000.flv"
			if rate == "3" {
				appliedRate = 3
				liveFile = "room_2000.flv"
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"error": 0,
				"data": map[string]any{
					"rtmp_url":  "https://cdn.example.com/live",
					"rtmp_live": liveFile,
					"rtmp_cdn":  "hw-h5",
					"rate":      appliedRate,
					"multirates": []map[string]any{
						{"name": "原画", "rate": 0},
						{"name": "蓝光8M", "rate": 8},
						{"name": "蓝光4M", "rate": 4},
						{"name": "超清", "rate": 3},
					},
					"cdnsWithName": []map[string]any{{"cdn": "hw-h5"}},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	baseURL = srv.URL

	sc := &platform.ServiceContext{HTTP: platform.NewHostClient()}
	streams, err := resolveStreams(context.Background(), sc, "9999")
	if err != nil {
		t.Fatal(err)
	}
	if len(streams) != 2 {
		t.Fatalf("len(streams) = %d, want 2 after downgrade dedup", len(streams))
	}
	if *streams[0].Rate != 4 || *streams[0].Quality != "蓝光4M(原画需登录)" {
		t.Fatalf("stream[0] = rate=%v quality=%v", streams[0].Rate, *streams[0].Quality)
	}
	if *streams[1].Rate != 3 || *streams[1].Quality != "超清" {
		t.Fatalf("stream[1] = rate=%v quality=%v", streams[1].Rate, *streams[1].Quality)
	}
}
