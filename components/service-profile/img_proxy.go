// 本机 loopback 图片代理：仅针对需要防盗链 Referer 的 sinaimg.cn（微博头像与配图）
// 按 URL 分配随机 token 并附带 Referer: https://weibo.com/ 转发；其他域名原样直出。

package profile

import (
	"crypto/rand"
	"encoding/hex"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"mygo-host/platform"
)

const (
	imgProxyTTL      = 60 * time.Minute
	imgProxyMaxItems = 512
)

type imgProxyEntry struct {
	target    string
	createdAt time.Time
	expiresAt time.Time
}

type imageProxy struct {
	mu      sync.Mutex
	baseURL string
	srv     *http.Server
	entries map[string]imgProxyEntry
	byURL   map[string]string
	client  *http.Client
	now     func() time.Time
}

func newImageProxy() *imageProxy {
	return &imageProxy{
		entries: map[string]imgProxyEntry{},
		byURL:   map[string]string{},
		now:     time.Now,
		client:  &http.Client{Timeout: 20 * time.Second},
	}
}

func isSinaImgURL(rawURL string) bool {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "sinaimg.cn" || strings.HasSuffix(host, ".sinaimg.cn")
}

func (p *imageProxy) wrapURL(rawURL string) string {
	if p == nil || !isSinaImgURL(rawURL) {
		return rawURL
	}
	normalized := strings.TrimSpace(rawURL)
	if strings.HasPrefix(normalized, "http://") {
		normalized = "https://" + normalized[7:]
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := p.ensureStartedLocked(); err != nil {
		return rawURL
	}
	now := p.now()
	if tok, ok := p.byURL[normalized]; ok {
		if entry, exists := p.entries[tok]; exists && !now.After(entry.expiresAt) {
			return p.baseURL + "/i/" + tok
		}
		delete(p.byURL, normalized)
	}
	tok, err := randomImgToken(16)
	if err != nil {
		return rawURL
	}
	p.pruneLocked(now)
	p.entries[tok] = imgProxyEntry{
		target:    normalized,
		createdAt: now,
		expiresAt: now.Add(imgProxyTTL),
	}
	p.byURL[normalized] = tok
	return p.baseURL + "/i/" + tok
}

func (p *imageProxy) wrapTarget(t ProfileTarget) ProfileTarget {
	t.Avatar = p.wrapURL(t.Avatar)
	t.LiveCover = p.wrapURL(t.LiveCover)
	return t
}

func (p *imageProxy) wrapItems(items []platform.Item) []platform.Item {
	out := make([]platform.Item, len(items))
	for i, it := range items {
		out[i] = p.wrapItem(it)
	}
	return out
}

func (p *imageProxy) wrapItem(it platform.Item) platform.Item {
	if p == nil {
		return it
	}
	if it.Thumbnail != nil {
		it.Thumbnail = platform.Str(p.wrapURL(*it.Thumbnail))
	}
	if it.Poster != nil {
		it.Poster = platform.Str(p.wrapURL(*it.Poster))
	}
	if it.Author != nil {
		a := *it.Author
		if a.Avatar != nil {
			a.Avatar = platform.Str(p.wrapURL(*a.Avatar))
		}
		it.Author = &a
	}
	if len(it.Images) > 0 {
		imgs := make([]platform.SocialImage, len(it.Images))
		for i, img := range it.Images {
			img.URL = p.wrapURL(img.URL)
			imgs[i] = img
		}
		it.Images = imgs
	}
	return it
}

func (p *imageProxy) ensureStartedLocked() error {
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

func (p *imageProxy) pruneLocked(now time.Time) {
	for tok, e := range p.entries {
		if now.After(e.expiresAt) {
			delete(p.entries, tok)
			if p.byURL[e.target] == tok {
				delete(p.byURL, e.target)
			}
		}
	}
	for len(p.entries) >= imgProxyMaxItems {
		var oldestTok string
		var oldestTime time.Time
		for tok, e := range p.entries {
			if oldestTok == "" || e.createdAt.Before(oldestTime) {
				oldestTok = tok
				oldestTime = e.createdAt
			}
		}
		if oldestTok == "" {
			break
		}
		target := p.entries[oldestTok].target
		delete(p.entries, oldestTok)
		if p.byURL[target] == oldestTok {
			delete(p.byURL, target)
		}
	}
}

func (p *imageProxy) lookup(token string) (imgProxyEntry, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	entry, ok := p.entries[token]
	if !ok || p.now().After(entry.expiresAt) {
		delete(p.entries, token)
		return imgProxyEntry{}, false
	}
	return entry, true
}

func (p *imageProxy) serveHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !strings.HasPrefix(r.URL.Path, "/i/") {
		http.NotFound(w, r)
		return
	}
	tok := strings.TrimPrefix(r.URL.Path, "/i/")
	if tok == "" || strings.Contains(tok, "/") {
		http.NotFound(w, r)
		return
	}
	entry, ok := p.lookup(tok)
	if !ok {
		http.NotFound(w, r)
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), r.Method, entry.target, nil)
	if err != nil {
		http.Error(w, "bad upstream url", http.StatusBadGateway)
		return
	}
	req.Header.Set("Referer", "https://weibo.com/")
	req.Header.Set("User-Agent", platform.DefaultUA)
	resp, err := p.client.Do(req)
	if err != nil {
		http.Error(w, "upstream error", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	for _, h := range []string{"Content-Type", "Content-Length", "ETag", "Last-Modified"} {
		if v := resp.Header.Get(h); v != "" {
			w.Header().Set(h, v)
		}
	}
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.WriteHeader(resp.StatusCode)
	if r.Method != http.MethodHead {
		_, _ = io.Copy(w, resp.Body)
	}
}

func (p *imageProxy) close() {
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

func randomImgToken(nBytes int) (string, error) {
	buf := make([]byte, nBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}
