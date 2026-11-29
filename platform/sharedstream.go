// 长连接复用:同一 key 的并发订阅共享一条底层流,最后一个订阅解除后延迟
// 销毁。延迟窗口覆盖页面 StrictMode 双挂载/快速重挂载的退订-重订空档,避免
// 每次都重连。一次性流(VOD 分页等)结束后必须从池中移除,否则后续订阅会
// 复用已完成的流而收不到数据。

package platform

import (
	"sync"
	"time"
)

// SharedStreamOptions 共享流生命周期选项。
type SharedStreamOptions struct {
	// IdleTTL 最后一个订阅解除后保留底层流的时长;0 用默认值,负值立即销毁。
	IdleTTL time.Duration
	// Reusable 底层流可被后续订阅复用;false 用于一次性的 VOD 分页流。
	Reusable bool
}

const defaultSharedStreamTTL = 5 * time.Second

type sharedStreamEntry struct {
	subs     map[uint64]func([]DanmakuItem)
	nextSub  uint64
	stop     func()
	timer    *time.Timer
	building bool
}

type sharedStreamGroup struct {
	streams map[string]*sharedStreamEntry
}

// SharedDanmaku 按 namespace + 条目 id 复用同一路直播弹幕。VOD 和 kind
// 未明确为 live 的流不共享:它们是一次性/历史数据流,后订阅者会漏掉已推
// 的历史批次。
func SharedDanmaku(namespace, id, kind string, subscribe DanmakuStream) DanmakuStream {
	if kind != "live" || subscribe == nil {
		return subscribe
	}
	return sharedStreams().subscribe(namespace+":live:"+id, SharedStreamOptions{Reusable: true}, subscribe)
}

// SharedStream 包装一个按 key 复用的流工厂。factory 只在首次订阅时调用;
// 返回的取消函数幂等,订阅者之间互不影响。
func SharedStream(key string, opts SharedStreamOptions, factory DanmakuStream) DanmakuStream {
	return sharedStreams().subscribe(key, opts, factory)
}

var (
	sharedStreamsOnce sync.Once
	sharedStreamsPool *sharedStreamGroup
	sharedStreamsMu   sync.Mutex
)

func sharedStreams() *sharedStreamGroup {
	sharedStreamsOnce.Do(func() {
		sharedStreamsPool = &sharedStreamGroup{streams: map[string]*sharedStreamEntry{}}
	})
	return sharedStreamsPool
}

func (g *sharedStreamGroup) subscribe(key string, opts SharedStreamOptions, factory DanmakuStream) DanmakuStream {
	return func(onItems func([]DanmakuItem)) func() {
		sharedStreamsMu.Lock()
		entry := g.streams[key]
		created := entry == nil
		if created {
			entry = &sharedStreamEntry{subs: map[uint64]func([]DanmakuItem){}, building: true}
			g.streams[key] = entry
		}
		if entry.timer != nil {
			entry.timer.Stop()
			entry.timer = nil
		}
		id := entry.nextSub
		entry.nextSub++
		entry.subs[id] = onItems
		sharedStreamsMu.Unlock()

		if created {
			stop := factory(func(batch []DanmakuItem) { g.broadcast(key, entry, batch) })
			sharedStreamsMu.Lock()
			entry.building = false
			var closeStop func()
			if g.streams[key] == entry {
				entry.stop = stop
				if len(entry.subs) == 0 {
					closeStop = g.scheduleCloseLocked(key, entry, opts)
				}
			} else {
				closeStop = stop
			}
			sharedStreamsMu.Unlock()
			if closeStop != nil {
				closeStop()
			}
		}

		var once sync.Once
		return func() {
			once.Do(func() {
				sharedStreamsMu.Lock()
				var closeStop func()
				if g.streams[key] == entry {
					delete(entry.subs, id)
					if len(entry.subs) == 0 {
						closeStop = g.scheduleCloseLocked(key, entry, opts)
					}
				}
				sharedStreamsMu.Unlock()
				if closeStop != nil {
					closeStop()
				}
			})
		}
	}
}

func (g *sharedStreamGroup) broadcast(key string, entry *sharedStreamEntry, batch []DanmakuItem) {
	sharedStreamsMu.Lock()
	if g.streams[key] != entry {
		sharedStreamsMu.Unlock()
		return
	}
	subs := make([]func([]DanmakuItem), 0, len(entry.subs))
	for _, fn := range entry.subs {
		subs = append(subs, fn)
	}
	sharedStreamsMu.Unlock()
	for _, fn := range subs {
		fn(batch)
	}
}

// scheduleCloseLocked 在持锁时调度关闭;一次性流的 stop 由调用方在解锁后执行。
func (g *sharedStreamGroup) scheduleCloseLocked(key string, entry *sharedStreamEntry, opts SharedStreamOptions) func() {
	if entry.building {
		return nil
	}
	if opts.IdleTTL < 0 || (!opts.Reusable && opts.IdleTTL == 0) {
		return g.removeLocked(key, entry)
	}
	ttl := opts.IdleTTL
	if ttl == 0 {
		ttl = defaultSharedStreamTTL
	}
	entry.timer = time.AfterFunc(ttl, func() {
		sharedStreamsMu.Lock()
		var stop func()
		if g.streams[key] == entry && len(entry.subs) == 0 {
			stop = g.removeLocked(key, entry)
		}
		sharedStreamsMu.Unlock()
		if stop != nil {
			stop()
		}
	})
	return nil
}

func (g *sharedStreamGroup) removeLocked(key string, entry *sharedStreamEntry) func() {
	if g.streams[key] != entry {
		return nil
	}
	delete(g.streams, key)
	if entry.timer != nil {
		entry.timer.Stop()
		entry.timer = nil
	}
	return entry.stop
}
