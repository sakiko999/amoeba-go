// xhs:user_notes 的浏览器会话滚动分页:首页与翻页共享同一 profile:<instanceId>
// target,支持切片缓冲、见底主动关页与过期重导航恢复。

package xhs

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"mygo-host/platform"
)

const (
	xhsNotesPageSize     = 30
	xhsScrollIdle        = 1800 * time.Millisecond
	xhsScrollTimeout     = 10 * time.Second
	xhsScrollMaxAttempts = 2
	xhsSessionCacheCap   = 16
)

type xhsNotesSession struct {
	mu            sync.Mutex
	uid           string
	items         []xhsNoteRaw
	seen          map[string]bool
	remoteHasMore *bool
	updatedAt     time.Time
}

type xhsSessionCache struct {
	mu sync.Mutex
	m  map[string]*xhsNotesSession
}

var xhsNotesSessions = xhsSessionCache{m: map[string]*xhsNotesSession{}}

func (c *xhsSessionCache) reset(key, uid string) *xhsNotesSession {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.m) >= xhsSessionCacheCap {
		c.evictOldestLocked(key)
	}
	st := &xhsNotesSession{
		uid:       uid,
		seen:      map[string]bool{},
		updatedAt: time.Now(),
	}
	c.m[key] = st
	return st
}

func (c *xhsSessionCache) get(key, uid string) *xhsNotesSession {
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

func (c *xhsSessionCache) ensure(key, uid string) *xhsNotesSession {
	c.mu.Lock()
	defer c.mu.Unlock()
	if st := c.m[key]; st != nil && st.uid == uid {
		return st
	}
	if len(c.m) >= xhsSessionCacheCap {
		c.evictOldestLocked(key)
	}
	st := &xhsNotesSession{
		uid:       uid,
		seen:      map[string]bool{},
		updatedAt: time.Now(),
	}
	c.m[key] = st
	return st
}

func (c *xhsSessionCache) delete(key string) {
	c.mu.Lock()
	delete(c.m, key)
	c.mu.Unlock()
}

func (c *xhsSessionCache) evictOldestLocked(except string) {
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

func (s *xhsNotesSession) appendUnique(notes []xhsNoteRaw, remoteHasMore *bool) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	added := 0
	for _, n := range notes {
		if n.NoteID == "" || s.seen[n.NoteID] {
			continue
		}
		s.seen[n.NoteID] = true
		s.items = append(s.items, n)
		added++
	}
	if remoteHasMore != nil {
		v := *remoteHasMore
		s.remoteHasMore = &v
	}
	s.updatedAt = time.Now()
	return added
}

func (s *xhsNotesSession) len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.items)
}

func (s *xhsNotesSession) hasNoMore() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.remoteHasMore != nil && !*s.remoteHasMore
}

func (s *xhsNotesSession) slicePage(startIdx, pageSize int) ([]xhsNoteRaw, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if startIdx < 0 {
		startIdx = 0
	}
	if startIdx >= len(s.items) {
		return nil, false
	}
	end := min(len(s.items), startIdx+pageSize)
	slice := append([]xhsNoteRaw(nil), s.items[startIdx:end]...)
	hasMore := end < len(s.items) || (s.remoteHasMore == nil || *s.remoteHasMore)
	return slice, hasMore
}

func (s *xhsNotesSession) takeCachedPage(startIdx, pageSize int) ([]xhsNoteRaw, bool, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if startIdx < 0 || startIdx >= len(s.items) {
		return nil, false, false
	}
	end := min(len(s.items), startIdx+pageSize)
	slice := append([]xhsNoteRaw(nil), s.items[startIdx:end]...)
	hasMore := end < len(s.items) || (s.remoteHasMore == nil || *s.remoteHasMore)
	return slice, hasMore, true
}

func fetchUserNotesSession(ctx context.Context, sc *platform.ServiceContext, bs platform.BrowserSession, sessionKey, uid string) (platform.FetchResult, error) {
	st := xhsNotesSessions.reset(sessionKey, uid)
	var notes []xhsNoteRaw
	var remoteHasMore *bool
	err := bs.DoSession(ctx, sessionKey, xhsBase, func(page platform.BrowserPage) error {
		var collectErr error
		notes, remoteHasMore, collectErr = collectUserNotesWithMeta(ctx, page, sc, uid)
		return collectErr
	})
	if err != nil {
		xhsNotesSessions.delete(sessionKey)
		closeUserNotesSession(ctx, bs, sc, sessionKey)
		return platform.FetchResult{}, err
	}
	st.appendUnique(notes, remoteHasMore)
	slice, hasMore := st.slicePage(0, xhsNotesPageSize)
	if !hasMore {
		xhsNotesSessions.delete(sessionKey)
		closeUserNotesSession(ctx, bs, sc, sessionKey)
	}
	res := platform.FetchResult{
		Items:   notesToItems(uid, slice, sc.NowMs()),
		HasMore: platform.Bool(hasMore),
	}
	if hasMore {
		res.Cursor = platform.Str(strconv.Itoa(len(slice)))
	}
	return res, nil
}

func fetchMoreUserNotesSession(ctx context.Context, sc *platform.ServiceContext, bs platform.BrowserSession, sessionKey, uid, cursor string) (platform.FetchPage, error) {
	startIdx, err := strconv.Atoi(strings.TrimSpace(cursor))
	if err != nil || startIdx < 0 {
		startIdx = 0
	}
	st := xhsNotesSessions.get(sessionKey, uid)
	if st != nil {
		if slice, hasMore, hit := st.takeCachedPage(startIdx, xhsNotesPageSize); hit {
			return buildUserNotesPage(ctx, bs, sc, sessionKey, uid, startIdx, slice, hasMore), nil
		}
		if st.hasNoMore() {
			xhsNotesSessions.delete(sessionKey)
			closeUserNotesSession(ctx, bs, sc, sessionKey)
			return platform.FetchPage{Items: []platform.Item{}, HasMore: platform.Bool(false)}, nil
		}
	} else {
		st = xhsNotesSessions.ensure(sessionKey, uid)
	}

	err = bs.DoSession(ctx, sessionKey, xhsBase, func(page platform.BrowserPage) error {
		return scrollMoreUserNotes(ctx, page, sc, uid, st, startIdx)
	})
	if err != nil {
		return platform.FetchPage{}, err
	}
	slice, hasMore := st.slicePage(startIdx, xhsNotesPageSize)
	return buildUserNotesPage(ctx, bs, sc, sessionKey, uid, startIdx, slice, hasMore), nil
}

func buildUserNotesPage(ctx context.Context, bs platform.BrowserSession, sc *platform.ServiceContext, sessionKey, uid string, startIdx int, slice []xhsNoteRaw, hasMore bool) platform.FetchPage {
	if !hasMore {
		xhsNotesSessions.delete(sessionKey)
		closeUserNotesSession(ctx, bs, sc, sessionKey)
	}
	page := platform.FetchPage{
		Items:   notesToItems(uid, slice, sc.NowMs()),
		HasMore: platform.Bool(hasMore),
	}
	if hasMore {
		page.Cursor = platform.Str(strconv.Itoa(startIdx + len(slice)))
	}
	return page
}

func scrollMoreUserNotes(ctx context.Context, page platform.BrowserPage, sc *platform.ServiceContext, uid string, st *xhsNotesSession, startIdx int) error {
	onPage, heightBefore := checkUserProfilePage(ctx, page, uid)
	if !onPage {
		notes, remoteHasMore, err := collectUserNotesWithMeta(ctx, page, sc, uid)
		if err != nil {
			return err
		}
		st.appendUnique(notes, remoteHasMore)
		if st.len() > startIdx || st.hasNoMore() {
			return nil
		}
		_, heightBefore = checkUserProfilePage(ctx, page, uid)
	} else {
		if err := assertNotBlocked(ctx, page); err != nil {
			return err
		}
		if err := assertLoggedIn(ctx, page); err != nil {
			return err
		}
	}
	for range xhsScrollMaxAttempts {
		var heightAfter float64
		responses, capErr := page.Capture(ctx, func() error {
			var evalErr error
			heightAfter, evalErr = evalScrollStep(ctx, page)
			return evalErr
		}, isXhsUserPostedAPI, xhsScrollIdle, xhsScrollTimeout)
		if capErr != nil && ctx.Err() != nil {
			return capErr
		}
		firstPage, paged, remoteHasMore := parseCapturedNotesWithMeta(responses)
		added := st.appendUnique(mergeUniqueNotes(firstPage, paged), remoteHasMore)
		if added == 0 {
			if ssrNotes, ssrErr := readStateUserNotes(ctx, page); ssrErr == nil && len(ssrNotes) > 0 {
				st.appendUnique(ssrNotes, nil)
			}
		}
		if st.len() > startIdx || st.hasNoMore() {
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

func checkUserProfilePage(ctx context.Context, page platform.BrowserPage, uid string) (bool, float64) {
	raw, err := page.Evaluate(ctx, pageLocationExpr)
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
	wantPath := "/user/profile/" + uid
	gotPath := strings.TrimRight(loc.Pathname, "/")
	return strings.EqualFold(loc.Origin, xhsBase) && gotPath == wantPath, loc.ScrollHeight
}

func evalScrollStep(ctx context.Context, page platform.BrowserPage) (float64, error) {
	raw, err := page.Evaluate(ctx, scrollStepExpr)
	if err != nil {
		return 0, err
	}
	h, _ := platform.JSNumber(raw)
	return h, nil
}

func closeUserNotesSession(ctx context.Context, bs platform.BrowserSession, sc *platform.ServiceContext, sessionKey string) {
	closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), closeTimeout)
	defer cancel()
	if err := bs.CloseSession(closeCtx, sessionKey); err != nil && !errors.Is(err, context.Canceled) {
		sc.Log("xhs: 关闭主页会话失败: %v", err)
	}
}

func parseCapturedNotesWithMeta(responses []platform.CapturedResponse) (firstPage, paged []xhsNoteRaw, remoteHasMore *bool) {
	seenFirst := map[string]bool{}
	seenPaged := map[string]bool{}
	for _, resp := range responses {
		u, err := url.Parse(resp.URL)
		if err != nil || !isXhsUserPostedAPI(u) {
			continue
		}
		isFirst := strings.TrimSpace(u.Query().Get("cursor")) == ""
		target, seen := &paged, seenPaged
		if isFirst {
			target, seen = &firstPage, seenFirst
		}
		if hasMore, ok := appendResponseNotes(resp.Body, target, seen); ok {
			v := hasMore
			remoteHasMore = &v
		}
	}
	return firstPage, paged, remoteHasMore
}

func notesToItems(uid string, notes []xhsNoteRaw, now int64) []platform.Item {
	items := make([]platform.Item, 0, len(notes))
	for _, n := range notes {
		items = append(items, noteToItem(uid, n, now))
	}
	return items
}
