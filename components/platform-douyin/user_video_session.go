// 抖音个人投稿的浏览器会话滚动分页:当签名 HTTP 首页受限时,在同一
// profile:<instanceId> target 上连续向下滚动捕获 aweme/post 响应并填充流缓存。

package douyin

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"sync"
	"time"

	"mygo-host/platform"
)

const (
	douyinBrowserCursorPrefix = "browser:"
	douyinBrowserPageSize     = 18
	douyinScrollIdle          = 1800 * time.Millisecond
	douyinScrollTimeout       = 10 * time.Second
	douyinScrollMaxAttempts   = 2
	douyinSessionCacheCap     = 16
)

const douyinLocationExpr = `(() => {
  let h = Math.max(document.documentElement?.scrollHeight || 0, document.body?.scrollHeight || 0);
  for (const el of document.querySelectorAll('main, [class*="scroll"], [class*="list"], [class*="container"]')) {
    if (el.scrollHeight > el.clientHeight + 40 && el.clientHeight > 200) {
      h = Math.max(h, el.scrollHeight);
    }
  }
  return JSON.stringify({
    origin: location.origin,
    pathname: location.pathname,
    scrollHeight: h,
  });
})()`

const douyinScrollStepExpr = `(async () => {
  const maxH = () => {
    let h = Math.max(document.documentElement?.scrollHeight || 0, document.body?.scrollHeight || 0);
    for (const el of document.querySelectorAll('main, [class*="scroll"], [class*="list"], [class*="container"]')) {
      if (el.scrollHeight > el.clientHeight + 40 && el.clientHeight > 200) {
        h = Math.max(h, el.scrollHeight);
      }
    }
    return h;
  };
  const stepTo = (ratio) => {
    const docH = Math.max(document.documentElement?.scrollHeight || 0, document.body?.scrollHeight || 0);
    const targetY = Math.max(0, docH - window.innerHeight);
    window.scrollTo(0, window.scrollY + (targetY - window.scrollY) * ratio);
    for (const el of document.querySelectorAll('main, [class*="scroll"], [class*="list"], [class*="container"]')) {
      if (el.scrollHeight > el.clientHeight + 40 && el.clientHeight > 200) {
        const maxTop = el.scrollHeight - el.clientHeight;
        el.scrollTop = el.scrollTop + (maxTop - el.scrollTop) * ratio;
      }
    }
  };
  for (let i = 1; i <= 3; i++) {
    stepTo(i / 3);
    await new Promise((r) => setTimeout(r, 300 + Math.floor(Math.random() * 150)));
  }
  return maxH();
})()`

type douyinVideoSession struct {
	mu            sync.Mutex
	secUID        string
	socialMode    bool
	items         []platform.Item
	seen          map[string]bool
	remoteHasMore bool
	updatedAt     time.Time
}

type douyinSessionCache struct {
	mu sync.Mutex
	m  map[string]*douyinVideoSession
}

var douyinVideoSessions = douyinSessionCache{m: map[string]*douyinVideoSession{}}

func (c *douyinSessionCache) resetAll() {
	c.mu.Lock()
	c.m = map[string]*douyinVideoSession{}
	c.mu.Unlock()
}

func (c *douyinSessionCache) reset(key, secUID string, socialMode bool) *douyinVideoSession {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.m) >= douyinSessionCacheCap {
		c.evictOldestLocked(key)
	}
	st := &douyinVideoSession{
		secUID:     secUID,
		socialMode: socialMode,
		seen:       map[string]bool{},
		updatedAt:  time.Now(),
	}
	c.m[key] = st
	return st
}

func (c *douyinSessionCache) get(key, secUID string, socialMode bool) *douyinVideoSession {
	c.mu.Lock()
	defer c.mu.Unlock()
	st := c.m[key]
	if st == nil || st.secUID != secUID || st.socialMode != socialMode {
		return nil
	}
	st.mu.Lock()
	st.updatedAt = time.Now()
	st.mu.Unlock()
	return st
}

func (c *douyinSessionCache) ensure(key, secUID string, socialMode bool) *douyinVideoSession {
	c.mu.Lock()
	defer c.mu.Unlock()
	if st := c.m[key]; st != nil && st.secUID == secUID && st.socialMode == socialMode {
		return st
	}
	if len(c.m) >= douyinSessionCacheCap {
		c.evictOldestLocked(key)
	}
	st := &douyinVideoSession{
		secUID:     secUID,
		socialMode: socialMode,
		seen:       map[string]bool{},
		updatedAt:  time.Now(),
	}
	c.m[key] = st
	return st
}

func (c *douyinSessionCache) delete(key string) {
	c.mu.Lock()
	delete(c.m, key)
	c.mu.Unlock()
}

func (c *douyinSessionCache) evictOldestLocked(except string) {
	var oldestKey string
	var oldestTime time.Time
	for k, st := range c.m {
		if k == except {
			continue
		}
		st.mu.Lock()
		t := st.updatedAt
		st.mu.Unlock()
		if oldestKey == "" || t.Before(oldestTime) {
			oldestKey, oldestTime = k, t
		}
	}
	if oldestKey != "" {
		delete(c.m, oldestKey)
	}
}

func (s *douyinVideoSession) appendResponses(responses []platform.CapturedResponse, fetchedAt int64) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	matched := 0
	for _, resp := range responses {
		var data awemePostResp
		if platform.UnmarshalJSON(platform.RawJSON(resp.Body), &data) != nil {
			continue
		}
		if code, ok := platform.JSNumber(data.StatusCode); ok && code != 0 {
			continue
		}
		if len(data.AwemeList) == 0 && data.MaxCursor == nil {
			continue
		}
		matched++
		s.remoteHasMore = data.HasMore == 1
		for _, aweme := range data.AwemeList {
			if aweme.AwemeID == "" || s.seen[aweme.AwemeID] {
				continue
			}
			s.seen[aweme.AwemeID] = true
			if s.socialMode {
				if item, ok := mapAwemeSocialItem(aweme, fetchedAt); ok {
					s.items = append(s.items, item)
				}
				continue
			}
			streams := extractAwemeStreams(aweme)
			if len(streams) == 0 {
				continue
			}
			videoStreamCache.put(aweme.AwemeID, streams, fetchedAt)
			s.items = append(s.items, mapAwemeItem(aweme, fetchedAt))
		}
	}
	s.updatedAt = time.Now()
	return matched
}

func (s *douyinVideoSession) len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.items)
}

func (s *douyinVideoSession) hasRemoteMore() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.remoteHasMore
}

func (s *douyinVideoSession) slicePage(startIdx, pageSize int) ([]platform.Item, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if startIdx < 0 {
		startIdx = 0
	}
	if startIdx >= len(s.items) {
		return nil, false
	}
	end := min(len(s.items), startIdx+pageSize)
	slice := append([]platform.Item(nil), s.items[startIdx:end]...)
	hasMore := end < len(s.items) || s.remoteHasMore
	return slice, hasMore
}

func (s *douyinVideoSession) takeCachedPage(startIdx, pageSize int) ([]platform.Item, bool, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if startIdx < 0 || startIdx >= len(s.items) {
		return nil, false, false
	}
	end := min(len(s.items), startIdx+pageSize)
	slice := append([]platform.Item(nil), s.items[startIdx:end]...)
	hasMore := end < len(s.items) || s.remoteHasMore
	return slice, hasMore, true
}

func captureUserPostsSession(ctx context.Context, sc *platform.ServiceContext, bs platform.BrowserSession, sessionKey, secUID string, socialMode bool) (platform.FetchPage, error) {
	st := douyinVideoSessions.reset(sessionKey, secUID, socialMode)
	var captured []platform.CapturedResponse
	var hasLogin bool
	err := bs.DoSession(ctx, sessionKey, douyinOrigin, func(page platform.BrowserPage) error {
		if cookies, cErr := page.Cookies(ctx, douyinOrigin); cErr == nil && cookies["sessionid"] != "" {
			hasLogin = true
		}
		var capErr error
		captured, capErr = page.CaptureNavigate(ctx, douyinOrigin+"/user/"+secUID, isUserPostAPI, captureIdle, captureTimeout)
		return capErr
	})
	if err != nil {
		douyinVideoSessions.delete(sessionKey)
		closeDouyinSession(ctx, bs, sc, sessionKey)
		return platform.FetchPage{}, err
	}
	if matched := st.appendResponses(captured, sc.NowMs()); matched == 0 {
		douyinVideoSessions.delete(sessionKey)
		closeDouyinSession(ctx, bs, sc, sessionKey)
		if !hasLogin {
			return platform.FetchPage{}, errors.New("抖音个人投稿需要登录态或被风控拦截,请先在「登录态与密钥」页扫码登录抖音")
		}
		return platform.FetchPage{}, errors.New("抖音个人投稿未捕获到有效响应(可能被风控拦截或暂无投稿)")
	}
	slice, hasMore := st.slicePage(0, douyinBrowserPageSize)
	if len(slice) == 0 && st.hasRemoteMore() {
		hasMore = true
	}
	return buildDouyinSessionPage(ctx, bs, sc, sessionKey, 0, slice, hasMore), nil
}

func fetchMoreUserPostsSession(ctx context.Context, sc *platform.ServiceContext, bs platform.BrowserSession, sessionKey, secUID string, startIdx int, socialMode bool) (platform.FetchPage, error) {
	if startIdx < 0 {
		startIdx = 0
	}
	st := douyinVideoSessions.get(sessionKey, secUID, socialMode)
	if st != nil {
		if slice, hasMore, hit := st.takeCachedPage(startIdx, douyinBrowserPageSize); hit {
			return buildDouyinSessionPage(ctx, bs, sc, sessionKey, startIdx, slice, hasMore), nil
		}
		if !st.hasRemoteMore() {
			douyinVideoSessions.delete(sessionKey)
			closeDouyinSession(ctx, bs, sc, sessionKey)
			return platform.FetchPage{Items: []platform.Item{}, HasMore: platform.Bool(false)}, nil
		}
	} else {
		st = douyinVideoSessions.ensure(sessionKey, secUID, socialMode)
	}

	err := bs.DoSession(ctx, sessionKey, douyinOrigin, func(page platform.BrowserPage) error {
		return scrollMoreDouyinPosts(ctx, page, sc, secUID, st, startIdx)
	})
	if err != nil {
		return platform.FetchPage{}, err
	}
	slice, hasMore := st.slicePage(startIdx, douyinBrowserPageSize)
	return buildDouyinSessionPage(ctx, bs, sc, sessionKey, startIdx, slice, hasMore), nil
}

func buildDouyinSessionPage(ctx context.Context, bs platform.BrowserSession, sc *platform.ServiceContext, sessionKey string, startIdx int, slice []platform.Item, hasMore bool) platform.FetchPage {
	if !hasMore {
		douyinVideoSessions.delete(sessionKey)
		closeDouyinSession(ctx, bs, sc, sessionKey)
	}
	if slice == nil {
		slice = []platform.Item{}
	}
	page := platform.FetchPage{
		Items:   slice,
		HasMore: platform.Bool(hasMore),
	}
	if hasMore {
		page.Cursor = platform.Str(douyinBrowserCursorPrefix + strconv.Itoa(startIdx+len(slice)))
	}
	return page
}

func scrollMoreDouyinPosts(ctx context.Context, page platform.BrowserPage, sc *platform.ServiceContext, secUID string, st *douyinVideoSession, startIdx int) error {
	onPage, heightBefore := checkDouyinProfilePage(ctx, page, secUID)
	if !onPage {
		captured, err := page.CaptureNavigate(ctx, douyinOrigin+"/user/"+secUID, isUserPostAPI, captureIdle, captureTimeout)
		if err != nil {
			return err
		}
		st.appendResponses(captured, sc.NowMs())
		if st.len() > startIdx || !st.hasRemoteMore() {
			return nil
		}
		_, heightBefore = checkDouyinProfilePage(ctx, page, secUID)
	}
	for range douyinScrollMaxAttempts {
		var heightAfter float64
		captured, capErr := page.Capture(ctx, func() error {
			var evalErr error
			heightAfter, evalErr = evalDouyinScrollStep(ctx, page)
			return evalErr
		}, isUserPostAPI, douyinScrollIdle, douyinScrollTimeout)
		if capErr != nil && ctx.Err() != nil {
			return capErr
		}
		st.appendResponses(captured, sc.NowMs())
		if st.len() > startIdx || !st.hasRemoteMore() {
			return nil
		}
		if heightAfter > 0 && heightBefore > 0 && heightAfter <= heightBefore {
			return nil
		}
		if heightAfter > 0 {
			heightBefore = heightAfter
		}
	}
	return nil
}

func checkDouyinProfilePage(ctx context.Context, page platform.BrowserPage, secUID string) (bool, float64) {
	raw, err := page.Evaluate(ctx, douyinLocationExpr)
	if err != nil {
		return false, 0
	}
	text, _ := raw.(string)
	if text == "" {
		return false, 0
	}
	var loc struct {
		Origin       string  `json:"origin"`
		Pathname     string  `json:"pathname"`
		ScrollHeight float64 `json:"scrollHeight"`
	}
	if json.Unmarshal([]byte(text), &loc) != nil {
		return false, 0
	}
	wantPath := "/user/" + secUID
	gotPath := strings.TrimRight(loc.Pathname, "/")
	return strings.EqualFold(loc.Origin, douyinOrigin) && gotPath == wantPath, loc.ScrollHeight
}

func evalDouyinScrollStep(ctx context.Context, page platform.BrowserPage) (float64, error) {
	raw, err := page.Evaluate(ctx, douyinScrollStepExpr)
	if err != nil {
		return 0, err
	}
	h, _ := platform.JSNumber(raw)
	return h, nil
}

func closeDouyinSession(ctx context.Context, bs platform.BrowserSession, sc *platform.ServiceContext, sessionKey string) {
	closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), closeTimeout)
	defer cancel()
	if err := bs.CloseSession(closeCtx, sessionKey); err != nil && !errors.Is(err, context.Canceled) {
		sc.Log("douyin: 关闭主页会话失败: %v", err)
	}
}
