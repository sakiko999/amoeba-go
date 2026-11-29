// 斗鱼 H5Play V1 协议实现:websec/getEncryption + 纯 Go MD5 auth + getH5PlayV1。
// 优先使用登录态 Cookie(剥离 LTP0、隔离 dy_auth/acf_*、复用 dy_did/acf_did),
// 结合服务端 Date 响应头校准时间戳并按 did 缓存加密描述 5 分钟。

package douyu

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"

	"mygo-host/platform"
)

const (
	v1EncPath      = "/wgapi/livenc/liveweb/websec/getEncryption"
	v1PlayPath     = "/lapi/live/getH5PlayV1/"
	v1ClientVer    = "Douyu_new"
	v1EncCacheTTL  = 5 * 60 * 1000
	v1MaxEncTime   = 4096
)

type v1EncResponse struct {
	Error int       `json:"error"`
	Msg   string    `json:"msg"`
	Data  v1EncDesc `json:"data"`
}

type v1EncDesc struct {
	Key       string `json:"key"`
	RandStr   string `json:"rand_str"`
	EncTime   int    `json:"enc_time"`
	EncData   string `json:"enc_data"`
	IsSpecial int    `json:"is_special"`
	ExpireAt  int64  `json:"expire_at"`
}

type v1PlayResponse struct {
	Error int        `json:"error"`
	Msg   string     `json:"msg"`
	Data  v1PlayData `json:"data"`
}

type v1PlayData struct {
	RtmpURL      string          `json:"rtmp_url"`
	RtmpLive     string          `json:"rtmp_live"`
	RtmpCDN      string          `json:"rtmp_cdn"`
	Rate         int             `json:"rate"`
	Multirates   []v1QualityItem `json:"multirates"`
	CdnsWithName []v1CDNItem     `json:"cdnsWithName"`
}

type v1QualityItem struct {
	Name string `json:"name"`
	Rate int    `json:"rate"`
}

type v1CDNItem struct {
	CDN string `json:"cdn"`
}

type v1EncEntry struct {
	desc           v1EncDesc
	clockOffsetSec int64
	expiresAtMs    int64
}

type v1EncCache struct {
	mu    sync.Mutex
	byDID map[string]v1EncEntry
}

var defaultV1EncCache = &v1EncCache{byDID: make(map[string]v1EncEntry)}

func (c *v1EncCache) get(activeDID string, nowMs int64) (v1EncDesc, int64, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.byDID[activeDID]
	if !ok || nowMs >= entry.expiresAtMs {
		delete(c.byDID, activeDID)
		return v1EncDesc{}, 0, false
	}
	return entry.desc, nowMs/1000 + entry.clockOffsetSec, true
}

func (c *v1EncCache) set(activeDID string, desc v1EncDesc, serverTs, nowMs int64) {
	expiresAtMs := nowMs + v1EncCacheTTL
	if desc.ExpireAt > 0 {
		srvExpMs := desc.ExpireAt * 1000
		if desc.ExpireAt > 1_000_000_000_000 {
			srvExpMs = desc.ExpireAt
		}
		if srvExpMs < expiresAtMs {
			expiresAtMs = srvExpMs
		}
	}
	c.mu.Lock()
	c.byDID[activeDID] = v1EncEntry{
		desc:           desc,
		clockOffsetSec: serverTs - nowMs/1000,
		expiresAtMs:    expiresAtMs,
	}
	c.mu.Unlock()
}

func (c *v1EncCache) invalidate(activeDID string) {
	c.mu.Lock()
	delete(c.byDID, activeDID)
	c.mu.Unlock()
}

// douyuCookieAndDID 清洗斗鱼 Cookie（白名单）：剔除 LTP0 与无关浏览器 Cookie；
// acf_* 与 dy_auth 互斥（同时存在 acf_auth 与 dy_auth 时优先保留 acf_* + dy_did，
// 仅在缺失 acf_auth 时回退保留 dy_auth + dy_did），并优先复用 dy_did/acf_did。
func douyuCookieAndDID(raw string) (cookie string, activeDID string) {
	activeDID = did
	if strings.TrimSpace(raw) == "" {
		return "", activeDID
	}
	pairs := parseCookiePairs(raw)
	hasAcfAuth := false
	hasDyAuth := false
	var acfDID string
	for _, kv := range pairs {
		lower := strings.ToLower(kv[0])
		switch lower {
		case "acf_auth":
			if validCookieVal(kv[1]) {
				hasAcfAuth = true
			}
		case "dy_auth":
			if validCookieVal(kv[1]) {
				hasDyAuth = true
			}
		case "dy_did":
			if kv[1] != "" {
				activeDID = kv[1]
			}
		case "acf_did":
			if kv[1] != "" {
				acfDID = kv[1]
			}
		}
	}
	if activeDID == did && acfDID != "" {
		activeDID = acfDID
	}
	useDyAuthOnly := !hasAcfAuth && hasDyAuth
	kept := make([]string, 0, len(pairs))
	for _, kv := range pairs {
		lower := strings.ToLower(kv[0])
		if lower == "dy_did" {
			kept = append(kept, kv[0]+"="+kv[1])
			continue
		}
		if useDyAuthOnly {
			if lower == "dy_auth" {
				kept = append(kept, kv[0]+"="+kv[1])
			}
			continue
		}
		if strings.HasPrefix(lower, "acf_") {
			kept = append(kept, kv[0]+"="+kv[1])
		}
	}
	return strings.Join(kept, "; "), activeDID
}

func parseCookiePairs(raw string) [][2]string {
	parts := strings.Split(raw, ";")
	out := make([][2]string, 0, len(parts))
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed == "" {
			continue
		}
		eq := strings.IndexByte(trimmed, '=')
		if eq <= 0 {
			continue
		}
		out = append(out, [2]string{strings.TrimSpace(trimmed[:eq]), strings.TrimSpace(trimmed[eq+1:])})
	}
	return out
}

func computeV1Auth(randStr, key string, encTime, isSpecial int, roomID string, ts int64) string {
	u := randStr
	for i := 0; i < encTime; i++ {
		u = md5Hex(u + key)
	}
	suffix := ""
	if isSpecial != 1 {
		suffix = roomID + strconv.FormatInt(ts, 10)
	}
	return md5Hex(u + key + suffix)
}

func md5Hex(s string) string {
	sum := md5.Sum([]byte(s))
	return hex.EncodeToString(sum[:])
}

func fetchV1Encryption(ctx context.Context, sc *platform.ServiceContext, activeDID, cookie string) (v1EncDesc, int64, error) {
	headers := map[string]string{
		"user-agent": clientUA,
		"referer":    baseURL + "/",
	}
	if cookie != "" {
		headers["cookie"] = cookie
	}
	reqURL := baseURL + v1EncPath + "?did=" + url.QueryEscape(activeDID)
	res, err := sc.HTTP.Do(ctx, platform.Request{URL: reqURL, Headers: headers})
	if err != nil {
		return v1EncDesc{}, 0, err
	}
	if res.Status < 200 || res.Status >= 300 {
		return v1EncDesc{}, 0, fmt.Errorf("douyu V1 getEncryption HTTP %d", res.Status)
	}
	var env v1EncResponse
	if err := json.Unmarshal(res.Raw, &env); err != nil {
		return v1EncDesc{}, 0, fmt.Errorf("douyu V1 getEncryption decode: %w", err)
	}
	if env.Error != 0 {
		return v1EncDesc{}, 0, fmt.Errorf("douyu V1 getEncryption error %d: %s", env.Error, env.Msg)
	}
	if env.Data.EncTime < 0 || env.Data.EncTime > v1MaxEncTime {
		return v1EncDesc{}, 0, fmt.Errorf("douyu V1 invalid enc_time %d", env.Data.EncTime)
	}
	if env.Data.Key == "" || env.Data.RandStr == "" || env.Data.EncData == "" {
		return v1EncDesc{}, 0, fmt.Errorf("douyu V1 incomplete encryption descriptor")
	}
	ts := sc.NowMs() / 1000
	if rawDate := res.Headers["date"]; rawDate != "" {
		if parsed, parseErr := http.ParseTime(rawDate); parseErr == nil {
			ts = parsed.Unix()
		}
	}
	return env.Data, ts, nil
}

func loadV1Encryption(ctx context.Context, sc *platform.ServiceContext, cache *v1EncCache, activeDID, cookie string) (v1EncDesc, int64, bool, error) {
	nowMs := sc.NowMs()
	if desc, ts, ok := cache.get(activeDID, nowMs); ok {
		return desc, ts, true, nil
	}
	desc, ts, err := fetchV1Encryption(ctx, sc, activeDID, cookie)
	if err != nil {
		return v1EncDesc{}, 0, false, err
	}
	cache.set(activeDID, desc, ts, sc.NowMs())
	return desc, ts, false, nil
}

type v1APIError struct {
	code int
	msg  string
}

func (e v1APIError) Error() string {
	return fmt.Sprintf("douyu V1 getH5PlayV1 error %d: %s", e.code, e.msg)
}

func resolveH5PlayV1(
	ctx context.Context,
	sc *platform.ServiceContext,
	roomID, activeDID, cookie string,
	desc v1EncDesc,
	ts int64,
	cdn string,
	rate int,
) (v1PlayData, error) {
	auth := computeV1Auth(desc.RandStr, desc.Key, desc.EncTime, desc.IsSpecial, roomID, ts)
	form := url.Values{
		"enc_data": {desc.EncData},
		"tt":       {strconv.FormatInt(ts, 10)},
		"did":      {activeDID},
		"auth":     {auth},
		"cdn":      {cdn},
		"rate":     {strconv.Itoa(rate)},
		"ver":      {v1ClientVer},
		"iar":      {"0"},
		"hevc":     {"0"},
		"fa":       {"0"},
		"ive":      {"0"},
	}
	headers := map[string]string{
		"content-type": "application/x-www-form-urlencoded",
		"user-agent":   clientUA,
		"referer":      baseURL + "/" + roomID,
		"origin":       baseURL,
	}
	if cookie != "" {
		headers["cookie"] = cookie
	}
	res, err := sc.HTTP.Do(ctx, platform.Request{
		URL:     baseURL + v1PlayPath + roomID,
		Method:  "POST",
		Headers: headers,
		Body:    form.Encode(),
	})
	if err != nil {
		return v1PlayData{}, err
	}
	if res.Status < 200 || res.Status >= 300 {
		return v1PlayData{}, fmt.Errorf("douyu V1 getH5PlayV1 HTTP %d", res.Status)
	}
	var env v1PlayResponse
	if err := json.Unmarshal(res.Raw, &env); err != nil {
		return v1PlayData{}, fmt.Errorf("douyu V1 getH5PlayV1 decode: %w", err)
	}
	if env.Error != 0 {
		return v1PlayData{}, v1APIError{code: env.Error, msg: env.Msg}
	}
	return env.Data, nil
}

func resolveStreamsV1(ctx context.Context, sc *platform.ServiceContext, roomID string, explicit *string) ([]platform.Stream, error) {
	rawCookie, _ := sc.Creds.ResolveCookie(explicit, "douyu")
	cookie, activeDID := douyuCookieAndDID(rawCookie)
	desc, ts, fromCache, err := loadV1Encryption(ctx, sc, defaultV1EncCache, activeDID, cookie)
	if err != nil {
		return nil, err
	}
	first, err := resolveH5PlayV1(ctx, sc, roomID, activeDID, cookie, desc, ts, "", 0)
	if err != nil && fromCache {
		if _, isAPI := err.(v1APIError); isAPI {
			defaultV1EncCache.invalidate(activeDID)
			desc, ts, _, err = loadV1Encryption(ctx, sc, defaultV1EncCache, activeDID, cookie)
			if err != nil {
				return nil, err
			}
			first, err = resolveH5PlayV1(ctx, sc, roomID, activeDID, cookie, desc, ts, "", 0)
		}
	}
	if err != nil {
		return nil, err
	}
	return collectV1Streams(ctx, sc, roomID, activeDID, cookie, desc, ts, first)
}

func hasAuthCookie(cookie string) bool {
	return strings.Contains(cookie, "acf_auth=") || strings.Contains(cookie, "dy_auth=")
}

func v1QualityLabel(q v1QualityItem, appliedRate int, nameByRate map[int]string, cookie string) string {
	if appliedRate == q.Rate {
		return q.Name
	}
	actualName := nameByRate[appliedRate]
	if actualName == "" || actualName == q.Name {
		return q.Name
	}
	if !hasAuthCookie(cookie) {
		return fmt.Sprintf("%s(%s需登录)", actualName, q.Name)
	}
	return fmt.Sprintf("%s(请求%s)", actualName, q.Name)
}

func collectV1Streams(
	ctx context.Context,
	sc *platform.ServiceContext,
	roomID, activeDID, cookie string,
	desc v1EncDesc,
	ts int64,
	first v1PlayData,
) ([]platform.Stream, error) {
	cdns := orderedV1CDNs(first)
	qualities := first.Multirates
	if len(qualities) == 0 {
		if s, ok := buildV1Stream(roomID, first, "", first.Rate); ok {
			return []platform.Stream{s}, nil
		}
		return nil, fmt.Errorf("douyu V1: empty stream for room %s", roomID)
	}
	nameByRate := make(map[int]string, len(qualities))
	for _, q := range qualities {
		if q.Name != "" {
			nameByRate[q.Rate] = q.Name
		}
	}
	seenAppliedRate := make(map[int]bool, len(qualities))
	streams := make([]platform.Stream, 0, len(qualities))
	for i, q := range qualities {
		var data v1PlayData
		var ok bool
		if i == 0 && len(cdns) > 0 && cdns[0] == first.RtmpCDN && (first.Rate == q.Rate || q.Rate == 0) {
			data, ok = first, true
		} else {
			data, ok = fetchV1QualityAcrossCDNs(ctx, sc, roomID, activeDID, cookie, desc, ts, cdns, q)
		}
		if !ok {
			if i == 0 {
				return nil, fmt.Errorf("douyu V1: failed primary quality %d for room %s", q.Rate, roomID)
			}
			continue
		}
		appliedRate := data.Rate
		if appliedRate == 0 && q.Rate != 0 {
			appliedRate = q.Rate
		}
		if seenAppliedRate[appliedRate] {
			continue
		}
		label := v1QualityLabel(q, appliedRate, nameByRate, cookie)
		s, built := buildV1Stream(roomID, data, label, appliedRate)
		if !built {
			if i == 0 {
				return nil, fmt.Errorf("douyu V1: failed primary quality %d for room %s", q.Rate, roomID)
			}
			continue
		}
		seenAppliedRate[appliedRate] = true
		streams = append(streams, s)
	}
	if len(streams) == 0 {
		return nil, fmt.Errorf("douyu V1: no stream for room %s", roomID)
	}
	return streams, nil
}

func fetchV1QualityAcrossCDNs(
	ctx context.Context,
	sc *platform.ServiceContext,
	roomID, activeDID, cookie string,
	desc v1EncDesc,
	ts int64,
	cdns []string,
	q v1QualityItem,
) (v1PlayData, bool) {
	targets := cdns
	if len(targets) == 0 {
		targets = []string{""}
	}
	for _, cdn := range targets {
		data, err := resolveH5PlayV1(ctx, sc, roomID, activeDID, cookie, desc, ts, cdn, q.Rate)
		if err != nil {
			continue
		}
		if strings.TrimRight(data.RtmpURL, "/") != "" && strings.TrimLeft(data.RtmpLive, "/") != "" {
			return data, true
		}
	}
	return v1PlayData{}, false
}

func orderedV1CDNs(data v1PlayData) []string {
	seen := make(map[string]struct{}, len(data.CdnsWithName))
	cdns := make([]string, 0, len(data.CdnsWithName))
	for _, item := range data.CdnsWithName {
		if item.CDN == "" {
			continue
		}
		if _, dup := seen[item.CDN]; !dup {
			seen[item.CDN] = struct{}{}
			cdns = append(cdns, item.CDN)
		}
	}
	sort.SliceStable(cdns, func(i, j int) bool {
		return (cdns[i] == "scdn") != (cdns[j] == "scdn") && cdns[j] == "scdn"
	})
	return cdns
}

func buildV1Stream(roomID string, data v1PlayData, qualityName string, rate int) (platform.Stream, bool) {
	base := strings.TrimRight(data.RtmpURL, "/")
	live := strings.TrimLeft(html.UnescapeString(data.RtmpLive), "/")
	if base == "" || live == "" {
		return platform.Stream{}, false
	}
	streamURL := base + "/" + live
	if !strings.HasPrefix(streamURL, "http://") && !strings.HasPrefix(streamURL, "https://") {
		return platform.Stream{}, false
	}
	var qualityPtr *string
	if qualityName != "" {
		qualityPtr = platform.Str(qualityName)
	}
	return platform.Stream{
		URL:     streamURL,
		Format:  platform.Str("flv"),
		Quality: qualityPtr,
		Rate:    platform.Int(rate),
		Headers: map[string]string{
			"user-agent": clientUA,
			"referer":    baseURL + "/" + roomID,
		},
	}, true
}
