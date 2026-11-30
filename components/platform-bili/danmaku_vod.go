// bilibili 视频弹幕：view 拿 cid+duration → 首段 seg.so 优先 + 其余分段限流并发 →
// protobuf 解码后按时间升序分批（500 条/批）流式推送；支持退订立即取消在途请求。

package bili

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"

	"mygo-host/platform"
)

const (
	segmentSec          = 360
	vodDanmakuBatchSize = 500
	vodSegConcurrency   = 4
)

// fetchDanmakuSeg 抓一段 seg.so；非 200、JSON 风控响应或空段返回 nil。
func (c *client) fetchDanmakuSeg(ctx context.Context, cid, n int, referer, cookie string) []byte {
	url := fmt.Sprintf("%s/x/v2/dm/web/seg.so?type=1&oid=%d&segment_index=%d", apiMain, cid, n)
	headers := map[string]string{
		"user-agent": bilibiliUA,
		"referer":    referer,
	}
	if cookie != "" {
		headers["cookie"] = cookie
	}
	res, err := c.sc.HTTP.Do(ctx, platform.Request{
		URL:     url,
		Headers: headers,
	})
	if err != nil || res.Status != 200 {
		return nil
	}
	if strings.Contains(strings.ToLower(res.Headers["content-type"]), "application/json") {
		return nil
	}
	if len(res.Raw) > 0 {
		return res.Raw
	}
	if res.Body == "" {
		return nil
	}
	return []byte(res.Body)
}

// decodeSegToItems 将单段 protobuf 字节解码为按 timeMs 升序排列的 DanmakuItem 切片。
func decodeSegToItems(buf []byte) []platform.DanmakuItem {
	elems := decodeDanmakuSeg(buf)
	if len(elems) == 0 {
		return nil
	}
	items := make([]platform.DanmakuItem, 0, len(elems))
	for _, e := range elems {
		items = append(items, platform.DanmakuItem{
			Text:   e.content,
			Mode:   platform.Int(e.mode),
			TimeMs: platform.Int64(int64(e.progress)),
			Color:  platform.Str(argbToHex(e.color)),
		})
	}
	sort.SliceStable(items, func(i, j int) bool {
		return *items[i].TimeMs < *items[j].TimeMs
	})
	return items
}

func (c *client) resolveVideoDanmakuMeta(ctx context.Context, itemID string, cookie *string) (int, int, string, error) {
	referer := "https://www.bilibili.com/video/" + itemID
	raw, _, err := c.getJSON(ctx, apiMain+"/x/web-interface/view?"+viewIDParam(itemID), reqOptions{
		Referer: referer,
		Cookie:  cookie,
	})
	if err != nil {
		return 0, 0, "", err
	}
	var view viewResp
	if err := platform.UnmarshalJSON(raw, &view); err != nil {
		return 0, 0, "", err
	}
	if view.Data == nil || view.Data.Cid == nil || *view.Data.Cid == 0 {
		return 0, 0, "", fmt.Errorf("bilibili danmaku: no cid for %s", itemID)
	}
	cid := int(*view.Data.Cid)
	duration := jnumPtr(view.Data.Duration)
	segments := int(math.Ceil(duration/segmentSec)) + 1
	if segments < 1 {
		segments = 1
	}
	return cid, segments, referer, nil
}

// pushBatched 将同一分段的弹幕按 vodDanmakuBatchSize 切批，确保退订后不再回调且串行发送。
func pushBatched(ctx context.Context, mu *sync.Mutex, stopped *bool, items []platform.DanmakuItem, onItems func([]platform.DanmakuItem)) {
	for start := 0; start < len(items); start += vodDanmakuBatchSize {
		end := start + vodDanmakuBatchSize
		if end > len(items) {
			end = len(items)
		}
		batch := items[start:end]
		mu.Lock()
		isStopped := *stopped || ctx.Err() != nil
		if !isStopped {
			onItems(batch)
		}
		mu.Unlock()
		if isStopped {
			return
		}
	}
}

func (c *client) streamSeg(ctx context.Context, mu *sync.Mutex, stopped *bool, cid, segIndex int, referer, resolvedCookie string, onItems func([]platform.DanmakuItem)) {
	if ctx.Err() != nil {
		return
	}
	buf := c.fetchDanmakuSeg(ctx, cid, segIndex, referer, resolvedCookie)
	if len(buf) == 0 || ctx.Err() != nil {
		return
	}
	if items := decodeSegToItems(buf); len(items) > 0 {
		pushBatched(ctx, mu, stopped, items, onItems)
	}
}

// vodDanmakuStream 订阅时优先推首段弹幕再限流并发拉其余分段，退订立即取消在途请求。
func (c *client) vodDanmakuStream(itemID string, cookie *string) platform.DanmakuStream {
	return func(onItems func([]platform.DanmakuItem)) func() {
		ctx, cancel := context.WithCancel(context.Background())
		var (
			mu      sync.Mutex
			stopped bool
		)
		go func() {
			cid, segments, referer, err := c.resolveVideoDanmakuMeta(ctx, itemID, cookie)
			if err != nil {
				if ctx.Err() == nil {
					c.log("bili: 视频弹幕解析失败: %v", err)
				}
				return
			}
			resolvedCookie := c.resolveCookie(cookie)
			// 首段优先推送，让起播瞬间立刻出弹幕。
			c.streamSeg(ctx, &mu, &stopped, cid, 1, referer, resolvedCookie, onItems)
			if segments <= 1 || ctx.Err() != nil {
				return
			}
			sem := make(chan struct{}, vodSegConcurrency)
			var wg sync.WaitGroup
			for segIdx := 2; segIdx <= segments; segIdx++ {
				if ctx.Err() != nil {
					break
				}
				wg.Add(1)
				go func(idx int) {
					defer wg.Done()
					select {
					case sem <- struct{}{}:
						defer func() { <-sem }()
					case <-ctx.Done():
						return
					}
					c.streamSeg(ctx, &mu, &stopped, cid, idx, referer, resolvedCookie, onItems)
				}(segIdx)
			}
			wg.Wait()
		}()
		return func() {
			mu.Lock()
			stopped = true
			mu.Unlock()
			cancel()
		}
	}
}
