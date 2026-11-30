// 本机 loopback Range 代理:只转发平台解析后显式注册的带自定义请求头渐进式
// 媒体流(如抖音 douyinvod.com MP4 / B 站 durl 兜底),让原生 <video>/<audio>
// 能带 Referer/User-Agent 播放与拖拽进度;按随机 token 注册,绝非开放代理。

package player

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

	"mygo-host/platform"
)

const (
	proxyTTL      = 30 * time.Minute
	proxyMaxItems = 64
)

type proxyEntry struct {
	target    string
	headers   map[string]string
	createdAt time.Time
	expiresAt time.Time
}

type mediaProxy struct {
	mu      sync.Mutex
	baseURL string
	srv     *http.Server
	entries map[string]proxyEntry
	client  *http.Client
	now     func() time.Time
}

func newMediaProxy() *mediaProxy {
	transport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 15 * time.Second,
	}
	return &mediaProxy{
		entries: map[string]proxyEntry{},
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

func (p *mediaProxy) wrapStreams(streams []platform.Stream) []platform.Stream {
	if p == nil || len(streams) == 0 {
		return streams
	}
	out := make([]platform.Stream, len(streams))
	copy(out, streams)
	for i, s := range out {
		if !needsHeaderProxy(s) {
			continue
		}
		proxied, err := p.register(s.URL, s.Headers)
		if err != nil {
			continue
		}
		out[i].URL = proxied
		out[i].Headers = nil
	}
	return out
}

func needsHeaderProxy(s platform.Stream) bool {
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

func (p *mediaProxy) register(target string, headers map[string]string) (string, error) {
	token, err := randomHexToken(16)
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
	p.entries[token] = proxyEntry{
		target:    target,
		headers:   hdrCopy,
		createdAt: now,
		expiresAt: now.Add(proxyTTL),
	}
	return p.baseURL + "/s/" + token, nil
}

func (p *mediaProxy) ensureStartedLocked() error {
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

func (p *mediaProxy) pruneLocked(now time.Time) {
	for k, e := range p.entries {
		if now.After(e.expiresAt) {
			delete(p.entries, k)
		}
	}
	for len(p.entries) >= proxyMaxItems {
		var oldestKey string
		var oldestTime time.Time
		for k, e := range p.entries {
			if oldestKey == "" || e.createdAt.Before(oldestTime) {
				oldestKey = k
				oldestTime = e.createdAt
			}
		}
		if oldestKey == "" {
			break
		}
		delete(p.entries, oldestKey)
	}
}

func (p *mediaProxy) lookup(token string) (proxyEntry, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	entry, ok := p.entries[token]
	if !ok || p.now().After(entry.expiresAt) {
		delete(p.entries, token)
		return proxyEntry{}, false
	}
	return entry, true
}

func (p *mediaProxy) serveHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !strings.HasPrefix(r.URL.Path, "/s/") {
		http.NotFound(w, r)
		return
	}
	token := strings.TrimPrefix(r.URL.Path, "/s/")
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
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.WriteHeader(resp.StatusCode)
	if r.Method != http.MethodHead {
		_, _ = io.Copy(w, resp.Body)
	}
}

func (p *mediaProxy) close() {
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

func randomHexToken(nBytes int) (string, error) {
	buf := make([]byte, nBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}
