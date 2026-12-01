// 宿主统一本机 loopback 媒体代理：单端口复用服务，按随机 token 代理需要防盗链 Referer 或
// 自定义请求头的图片/实况/配乐（/i/<token>）与渐进式音视频流（/s/<token>），支持 HTTP Range
// 拖拽及 302 跨域名重定向保留 Referer/User-Agent。

package platform

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	mediaProxyTTL      = 60 * time.Minute
	mediaProxyMaxItems = 2048
)

type proxyEntry struct {
	target         string
	headers        map[string]string
	defaultCache   string
	dedupeKey      string
	createdAt      time.Time
	expiresAt      time.Time
}

// MediaProxy 统一管理 /i/（按域名自动注入 Referer 的图/实况/配乐）与 /s/（显式带头流媒体）代理。
type MediaProxy struct {
	mu      sync.Mutex
	baseURL string
	srv     *http.Server
	entries map[string]proxyEntry
	byURL   map[string]string
	client  *http.Client
	now     func() time.Time
}

// NewMediaProxy 创建懒启动的本机 loopback 媒体代理实例。
func NewMediaProxy() *MediaProxy {
	transport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 20 * time.Second,
	}
	return &MediaProxy{
		entries: map[string]proxyEntry{},
		byURL:   map[string]string{},
		now:     time.Now,
		client: &http.Client{
			Transport: transport,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 10 {
					return errors.New("too many redirects")
				}
				if len(via) > 0 {
					for k, vals := range via[0].Header {
						if strings.EqualFold(k, "Range") || strings.EqualFold(k, "If-Range") || strings.EqualFold(k, "Host") {
							continue
						}
						if strings.EqualFold(k, "Referer") || strings.EqualFold(k, "User-Agent") {
							req.Header[k] = append([]string(nil), vals...)
							continue
						}
						if _, exists := req.Header[k]; !exists {
							req.Header[k] = append([]string(nil), vals...)
						}
					}
				}
				return nil
			},
		},
	}
}

func matchProxyHostSuffix(host string, suffixes ...string) bool {
	for _, s := range suffixes {
		if host == s || strings.HasSuffix(host, "."+s) {
			return true
		}
	}
	return false
}

// imageRefererFor 返回需要防盗链 Referer 的图片域名对应站点来源；其余图片保持直出。
func imageRefererFor(rawURL string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return "", false
	}
	host := strings.ToLower(u.Hostname())
	switch {
	case matchProxyHostSuffix(host, "sinaimg.cn"):
		return "https://weibo.com/", true
	case matchProxyHostSuffix(host, "douyinpic.com", "byteimg.com", "ibytedtos.com"):
		return "https://www.douyin.com/", true
	default:
		return "", false
	}
}

// mediaRefererFor 返回需要防盗链 Referer 的音视频/实况域名对应站点来源。
func mediaRefererFor(rawURL string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return "", false
	}
	host := strings.ToLower(u.Hostname())
	switch {
	case matchProxyHostSuffix(host, "sinaimg.cn", "weibocdn.com", "weibo.com"):
		return "https://weibo.com/", true
	case matchProxyHostSuffix(host, "douyinvod.com", "douyinpic.com", "douyin.com", "byteimg.com", "ibytedtos.com", "snssdk.com", "amemv.com", "zjcdn.com", "ixigua.com"):
		return "https://www.douyin.com/", true
	case matchProxyHostSuffix(host, "xhscdn.com"):
		return "https://www.xiaohongshu.com/", true
	default:
		return "", false
	}
}

// WrapURL 将防盗链图片 URL 包装为本机 /i/<token> 代理地址。
func (p *MediaProxy) WrapURL(raw string) string {
	referer, ok := imageRefererFor(raw)
	if !ok {
		return raw
	}
	return p.wrapImageReferer(raw, referer)
}

// WrapMediaURL 将防盗链音视频/实况 URL 包装为本机 /i/<token> 代理地址。
func (p *MediaProxy) WrapMediaURL(raw string) string {
	referer, ok := mediaRefererFor(raw)
	if !ok {
		return raw
	}
	return p.wrapImageReferer(raw, referer)
}

func (p *MediaProxy) wrapImageReferer(rawURL, referer string) string {
	if p == nil {
		return rawURL
	}
	normalized := strings.TrimSpace(rawURL)
	if strings.HasPrefix(normalized, "http://") {
		normalized = "https://" + normalized[7:]
	}
	dedupeKey := referer + "|" + normalized
	headers := map[string]string{
		"Referer":    referer,
		"User-Agent": DefaultUA,
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	if err := p.ensureStartedLocked(); err != nil {
		return rawURL
	}
	now := p.now()
	if tok, ok := p.byURL[dedupeKey]; ok {
		if entry, exists := p.entries[tok]; exists && !now.After(entry.expiresAt) {
			return p.baseURL + "/i/" + tok
		}
		delete(p.byURL, dedupeKey)
	}
	tok, err := randomMediaToken(16)
	if err != nil {
		return rawURL
	}
	p.pruneLocked(now)
	p.entries[tok] = proxyEntry{
		target:       normalized,
		headers:      headers,
		defaultCache: "public, max-age=3600",
		dedupeKey:    dedupeKey,
		createdAt:    now,
		expiresAt:    now.Add(mediaProxyTTL),
	}
	p.byURL[dedupeKey] = tok
	return p.baseURL + "/i/" + tok
}

// WrapItem 拷贝并将条目内的头像、封面、图集、实况与音视频地址统一经媒体代理包装。
func (p *MediaProxy) WrapItem(it Item) Item {
	if p == nil {
		return it
	}
	if it.Thumbnail != nil {
		it.Thumbnail = Str(p.WrapURL(*it.Thumbnail))
	}
	if it.Poster != nil {
		it.Poster = Str(p.WrapURL(*it.Poster))
	}
	if it.Video != nil {
		it.Video = Str(p.WrapMediaURL(*it.Video))
	}
	if it.Audio != nil {
		it.Audio = Str(p.WrapMediaURL(*it.Audio))
	}
	if it.Author != nil {
		a := *it.Author
		if a.Avatar != nil {
			a.Avatar = Str(p.WrapURL(*a.Avatar))
		}
		it.Author = &a
	}
	if len(it.Images) > 0 {
		imgs := make([]SocialImage, len(it.Images))
		for i, img := range it.Images {
			img.URL = p.WrapURL(img.URL)
			if img.LiveVideo != nil {
				img.LiveVideo = Str(p.WrapMediaURL(*img.LiveVideo))
			}
			imgs[i] = img
		}
		it.Images = imgs
	}
	return it
}

// WrapItems 批量包装条目数组内的防盗链图片及音视频地址。
func (p *MediaProxy) WrapItems(items []Item) []Item {
	if p == nil || len(items) == 0 {
		return items
	}
	out := make([]Item, len(items))
	for i, it := range items {
		out[i] = p.WrapItem(it)
	}
	return out
}

// Register 注册需要注入自定义请求头的渐进式媒体流并返回 /s/<token> 地址。
func (p *MediaProxy) Register(target string, headers map[string]string) (string, error) {
	if p == nil {
		return target, nil
	}
	tok, err := randomMediaToken(16)
	if err != nil {
		return "", err
	}
	hdrCopy := make(map[string]string, len(headers))
	for k, v := range headers {
		hdrCopy[k] = v
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	if err := p.ensureStartedLocked(); err != nil {
		return "", err
	}
	now := p.now()
	p.pruneLocked(now)
	p.entries[tok] = proxyEntry{
		target:    target,
		headers:   hdrCopy,
		createdAt: now,
		expiresAt: now.Add(mediaProxyTTL),
	}
	return p.baseURL + "/s/" + tok, nil
}

// WrapStreams 对带自定义请求头的渐进式流做本机 /s/ 代理包装，HLS/FLV/DASH 原样透传。
func (p *MediaProxy) WrapStreams(streams []Stream) []Stream {
	if p == nil || len(streams) == 0 {
		return streams
	}
	out := make([]Stream, len(streams))
	copy(out, streams)
	for i, s := range out {
		if !needsHeaderProxy(s) {
			continue
		}
		proxied, err := p.Register(s.URL, s.Headers)
		if err != nil {
			continue
		}
		out[i].URL = proxied
		out[i].Headers = nil
	}
	return out
}

func needsHeaderProxy(s Stream) bool {
	if s.URL == "" || s.DashManifest != nil || len(s.Headers) == 0 {
		return false
	}
	lowerURL := strings.ToLower(s.URL)
	if !strings.HasPrefix(lowerURL, "http://") && !strings.HasPrefix(lowerURL, "https://") {
		return false
	}
	fmtLower := ""
	if s.Format != nil {
		fmtLower = strings.ToLower(strings.TrimSpace(*s.Format))
	}
	if fmtLower == "hls" || fmtLower == "flv" || fmtLower == "dash" {
		return false
	}
	if parsed, err := url.Parse(lowerURL); err == nil {
		path := parsed.Path
		if strings.HasSuffix(path, ".m3u8") || strings.HasSuffix(path, ".flv") || strings.HasSuffix(path, ".mpd") {
			return false
		}
	}
	return true
}

func (p *MediaProxy) ensureStartedLocked() error {
	if p.baseURL != "" {
		return nil
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	p.baseURL = "http://" + ln.Addr().String()
	p.srv = &http.Server{Handler: http.HandlerFunc(p.serveHTTP)}
	go func() {
		_ = p.srv.Serve(ln)
	}()
	return nil
}

func (p *MediaProxy) pruneLocked(now time.Time) {
	for tok, e := range p.entries {
		if now.After(e.expiresAt) {
			p.deleteEntryLocked(tok, e)
		}
	}
	for len(p.entries) >= mediaProxyMaxItems {
		var oldestTok string
		var oldestEntry proxyEntry
		for tok, e := range p.entries {
			if oldestTok == "" || e.createdAt.Before(oldestEntry.createdAt) {
				oldestTok = tok
				oldestEntry = e
			}
		}
		if oldestTok == "" {
			break
		}
		p.deleteEntryLocked(oldestTok, oldestEntry)
	}
}

func (p *MediaProxy) deleteEntryLocked(tok string, e proxyEntry) {
	delete(p.entries, tok)
	if e.dedupeKey != "" && p.byURL[e.dedupeKey] == tok {
		delete(p.byURL, e.dedupeKey)
	}
}

func (p *MediaProxy) lookup(token string) (proxyEntry, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	entry, ok := p.entries[token]
	if !ok || p.now().After(entry.expiresAt) {
		if ok {
			p.deleteEntryLocked(token, entry)
		}
		return proxyEntry{}, false
	}
	return entry, true
}

func (p *MediaProxy) serveHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var token string
	switch {
	case strings.HasPrefix(r.URL.Path, "/i/"):
		token = strings.TrimPrefix(r.URL.Path, "/i/")
	case strings.HasPrefix(r.URL.Path, "/s/"):
		token = strings.TrimPrefix(r.URL.Path, "/s/")
	default:
		http.NotFound(w, r)
		return
	}
	if token == "" || strings.Contains(token, "/") {
		http.NotFound(w, r)
		return
	}
	entry, ok := p.lookup(token)
	if !ok {
		http.NotFound(w, r)
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), r.Method, entry.target, nil)
	if err != nil {
		http.Error(w, "bad upstream url", http.StatusBadGateway)
		return
	}
	for k, v := range entry.headers {
		req.Header.Set(k, v)
	}
	if rng := r.Header.Get("Range"); rng != "" {
		req.Header.Set("Range", rng)
	}
	if ifRng := r.Header.Get("If-Range"); ifRng != "" {
		req.Header.Set("If-Range", ifRng)
	}
	resp, err := p.client.Do(req)
	if err != nil {
		http.Error(w, "upstream error", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	for _, h := range []string{"Content-Type", "Content-Length", "Content-Range", "Accept-Ranges", "ETag", "Last-Modified", "Cache-Control"} {
		if v := resp.Header.Get(h); v != "" {
			w.Header().Set(h, v)
		}
	}
	if entry.defaultCache != "" && w.Header().Get("Cache-Control") == "" {
		w.Header().Set("Cache-Control", entry.defaultCache)
	}
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.WriteHeader(resp.StatusCode)
	if r.Method != http.MethodHead {
		_, _ = io.Copy(w, resp.Body)
	}
}

// Close 关闭底层本机 HTTP 代理服务。
func (p *MediaProxy) Close() {
	if p == nil {
		return
	}
	p.mu.Lock()
	srv := p.srv
	p.mu.Unlock()
	if srv != nil {
		_ = srv.Close()
	}
}

func randomMediaToken(nBytes int) (string, error) {
	buf := make([]byte, nBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}
