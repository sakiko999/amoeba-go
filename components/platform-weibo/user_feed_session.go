// 微博用户动态的浏览器会话滚动分页:设为 browser 方案时在同一 profile:<instanceId>
// target 上连续向下滚动捕获 /ajax/statuses/mymblog 响应并按页切片返回。

package weibo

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
	weiboBrowserCursorPrefix = "browser:"
	weiboBrowserPageSize     = 20
	weiboScrollIdle          = 1800 * time.Millisecond
	weiboScrollTimeout       = 10 * time.Second
	weiboScrollMaxAttempts   = 2
	weiboSessionCacheCap     = 16
)

const weiboLocationExpr = `(() => {
  let h = Math.max(document.documentElement?.scrollHeight || 0, document.body?.scrollHeight || 0);
  for (const el of document.querySelectorAll('main, [class*="scroll"], [class*="feed"], [class*="container"]')) {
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

const weiboScrollStepExpr = `(async () => {
  const maxH = () => {
    let h = Math.max(document.documentElement?.scrollHeight || 0, document.body?.scrollHeight || 0);
    for (const el of document.querySelectorAll('main, [class*="scroll"], [class*="feed"], [class*="container"]')) {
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
    for (const el of document.querySelectorAll('main, [class*="scroll"], [class*="feed"], [class*="container"]')) {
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

type weiboFeedSession struct {
	mu            sync.Mutex
	uid           string
	posts         []weiboPost
	seen          map[string]bool
	remoteHasMore bool
	updatedAt     time.Time
}

type weiboFeedSessionCache struct {
	mu sync.Mutex
	m  map[string]*weiboFeedSession
}

var weiboFeedSessions = weiboFeedSessionCache{m: map[string]*weiboFeedSession{}}

func (c *weiboFeedSessionCache) resetAll() {
	c.mu.Lock()
	c.m = map[string]*weiboFeedSession{}
	c.mu.Unlock()
}

func (c *weiboFeedSessionCache) reset(key, uid string) *weiboFeedSession {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.m) >= weiboSessionCacheCap {
		c.evictOldestLocked(key)
	}
	st := &weiboFeedSession{
		uid:       uid,
		seen:      map[string]bool{},
		updatedAt: time.Now(),
	}
	c.m[key] = st
	return st
}

func (c *weiboFeedSessionCache) get(key, uid string) *weiboFeedSession {
	c.mu.Lock()
	defer c.mu.Unlock()
	st := c.m[key]
	if st == nil || st.uid != uid {
		return nil
	}
	st.mu.Lock()
	st.updatedAt = time.Now()
	st.mu.Unlock()
	return st
}

func (c *weiboFeedSessionCache) ensure(key, uid string) *weiboFeedSession {
	c.mu.Lock()
	defer c.mu.Unlock()
	if st := c.m[key]; st != nil && st.uid == uid {
		return st
	}
	if len(c.m) >= weiboSessionCacheCap {
		c.evictOldestLocked(key)
	}
	st := &weiboFeedSession{
		uid:       uid,
		seen:      map[string]bool{},
		updatedAt: time.Now(),
	}
	c.m[key] = st
	return st
}

func (c *weiboFeedSessionCache) delete(key string) {
	c.mu.Lock()
	delete(c.m, key)
	c.mu.Unlock()
}

func (c *weiboFeedSessionCache) evictOldestLocked(except string) {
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

func (s *weiboFeedSession) appendResponses(responses []platform.CapturedResponse) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	matched := 0
	for _, resp := range responses {
		var body weiboFeedResp
		if json.Unmarshal([]byte(resp.Body), &body) != nil {
			continue
		}
		if okVal, hasOK := platform.JSNumber(body.OK); !hasOK || okVal != 1 || body.Data == nil {
			continue
		}
		matched++
		nextSince := strings.TrimSpace(platform.JSString(body.Data.SinceID))
		if nextSince == "0" {
			nextSince = ""
		}
		s.remoteHasMore = nextSince != "" && len(body.Data.List) > 0
		for _, post := range body.Data.List {
			id := weiboPostKey(post)
			if id == "" || s.seen[id] {
				continue
			}
			s.seen[id] = true
			s.posts = append(s.posts, post)
		}
	}
	s.updatedAt = time.Now()
	return matched
}

func (s *weiboFeedSession) len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.posts)
}

func (s *weiboFeedSession) hasRemoteMore() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.remoteHasMore
}

func (s *weiboFeedSession) slicePage(startIdx, pageSize int) ([]weiboPost, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if startIdx < 0 {
		startIdx = 0
	}
	if startIdx >= len(s.posts) {
		return nil, false
	}
	end := min(len(s.posts), startIdx+pageSize)
	slice := append([]weiboPost(nil), s.posts[startIdx:end]...)
	hasMore := end < len(s.posts) || s.remoteHasMore
	return slice, hasMore
}

func (s *weiboFeedSession) takeCachedPage(startIdx, pageSize int) ([]weiboPost, bool, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if startIdx < 0 || startIdx >= len(s.posts) {
		return nil, false, false
	}
	end := min(len(s.posts), startIdx+pageSize)
	slice := append([]weiboPost(nil), s.posts[startIdx:end]...)
	hasMore := end < len(s.posts) || s.remoteHasMore
	return slice, hasMore, true
}

func captureWeiboPostsSession(ctx context.Context, sc *platform.ServiceContext, bs platform.BrowserSession, sessionKey, uid string) (platform.FetchPage, error) {
	st := weiboFeedSessions.reset(sessionKey, uid)
	var captured []platform.CapturedResponse
	err := bs.DoSession(ctx, sessionKey, weiboWebOrigin, func(page platform.BrowserPage) error {
		var capErr error
		captured, capErr = page.CaptureNavigate(ctx, weiboWebOrigin+"/u/"+uid, isWeiboUserFeedAPI, captureIdle, captureTimeout)
		return capErr
	})
	if err != nil {
		weiboFeedSessions.delete(sessionKey)
		closeWeiboSession(ctx, bs, sc, sessionKey)
		return platform.FetchPage{}, err
	}
	if matched := st.appendResponses(captured); matched == 0 {
		weiboFeedSessions.delete(sessionKey)
		closeWeiboSession(ctx, bs, sc, sessionKey)
		return platform.FetchPage{}, errors.New("未捕获到微博用户动态响应")
	}
	slice, hasMore := st.slicePage(0, weiboBrowserPageSize)
	return buildWeiboSessionPage(ctx, bs, sc, sessionKey, uid, 0, slice, hasMore), nil
}

func fetchMoreWeiboPostsSession(ctx context.Context, sc *platform.ServiceContext, bs platform.BrowserSession, sessionKey, uid string, startIdx int) (platform.FetchPage, error) {
	if startIdx < 0 {
		startIdx = 0
	}
	st := weiboFeedSessions.get(sessionKey, uid)
	if st != nil {
		if slice, hasMore, hit := st.takeCachedPage(startIdx, weiboBrowserPageSize); hit {
			return buildWeiboSessionPage(ctx, bs, sc, sessionKey, uid, startIdx, slice, hasMore), nil
		}
		if !st.hasRemoteMore() {
			weiboFeedSessions.delete(sessionKey)
			closeWeiboSession(ctx, bs, sc, sessionKey)
			return platform.FetchPage{Items: []platform.Item{}, HasMore: platform.Bool(false)}, nil
		}
	} else {
		st = weiboFeedSessions.ensure(sessionKey, uid)
	}

	err := bs.DoSession(ctx, sessionKey, weiboWebOrigin, func(page platform.BrowserPage) error {
		return scrollMoreWeiboPosts(ctx, page, uid, st, startIdx)
	})
	if err != nil {
		return platform.FetchPage{}, err
	}
	slice, hasMore := st.slicePage(startIdx, weiboBrowserPageSize)
	return buildWeiboSessionPage(ctx, bs, sc, sessionKey, uid, startIdx, slice, hasMore), nil
}

func buildWeiboSessionPage(ctx context.Context, bs platform.BrowserSession, sc *platform.ServiceContext, sessionKey, uid string, startIdx int, posts []weiboPost, hasMore bool) platform.FetchPage {
	if !hasMore {
		weiboFeedSessions.delete(sessionKey)
		closeWeiboSession(ctx, bs, sc, sessionKey)
	}
	fetchedAt := sc.NowMs()
	items := make([]platform.Item, 0, len(posts))
	for _, post := range posts {
		items = append(items, mapWeiboPost(uid, post, fetchedAt))
	}
	page := platform.FetchPage{
		Items:   items,
		HasMore: platform.Bool(hasMore),
	}
	if hasMore {
		page.Cursor = platform.Str(weiboBrowserCursorPrefix + strconv.Itoa(startIdx+len(posts)))
	}
	return page
}

func scrollMoreWeiboPosts(ctx context.Context, page platform.BrowserPage, uid string, st *weiboFeedSession, startIdx int) error {
	onPage, heightBefore := checkWeiboProfilePage(ctx, page, uid)
	if !onPage {
		captured, err := page.CaptureNavigate(ctx, weiboWebOrigin+"/u/"+uid, isWeiboUserFeedAPI, captureIdle, captureTimeout)
		if err != nil {
			return err
		}
		st.appendResponses(captured)
		if st.len() > startIdx || !st.hasRemoteMore() {
			return nil
		}
		_, heightBefore = checkWeiboProfilePage(ctx, page, uid)
	}
	for range weiboScrollMaxAttempts {
		var heightAfter float64
		captured, capErr := page.Capture(ctx, func() error {
			var evalErr error
			heightAfter, evalErr = evalWeiboScrollStep(ctx, page)
			return evalErr
		}, isWeiboUserFeedAPI, weiboScrollIdle, weiboScrollTimeout)
		if capErr != nil && ctx.Err() != nil {
			return capErr
		}
		st.appendResponses(captured)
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

func checkWeiboProfilePage(ctx context.Context, page platform.BrowserPage, uid string) (bool, float64) {
	raw, err := page.Evaluate(ctx, weiboLocationExpr)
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
	wantPath := "/u/" + uid
	gotPath := strings.TrimRight(loc.Pathname, "/")
	return strings.EqualFold(loc.Origin, weiboWebOrigin) && gotPath == wantPath, loc.ScrollHeight
}

func evalWeiboScrollStep(ctx context.Context, page platform.BrowserPage) (float64, error) {
	raw, err := page.Evaluate(ctx, weiboScrollStepExpr)
	if err != nil {
		return 0, err
	}
	h, _ := platform.JSNumber(raw)
	return h, nil
}

func closeWeiboSession(ctx context.Context, bs platform.BrowserSession, sc *platform.ServiceContext, sessionKey string) {
	closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), closeTimeout)
	defer cancel()
	if err := bs.CloseSession(closeCtx, sessionKey); err != nil && !errors.Is(err, context.Canceled) {
		sc.Log("weibo: 关闭主页会话失败: %v", err)
	}
}

func weiboPostKey(p weiboPost) string {
	if id := strings.TrimSpace(p.IDStr); id != "" {
		return id
	}
	return strings.TrimSpace(platform.JSString(p.ID))
}
