package platform

import (
	"strconv"
	"sync"
	"testing"
	"time"
)

func TestSharedStreamBroadcastAndReuse(t *testing.T) {
	pool := &sharedStreamGroup{streams: map[string]*sharedStreamEntry{}}
	key := "room"
	var mu sync.Mutex
	builds := 0
	emit := func([]DanmakuItem) {}
	stream := pool.subscribe(key, SharedStreamOptions{Reusable: true, IdleTTL: time.Minute}, func(onItems func([]DanmakuItem)) func() {
		mu.Lock()
		builds++
		mu.Unlock()
		emit = onItems
		return func() {}
	})

	var first, second []DanmakuItem
	unsubFirst := stream(func(items []DanmakuItem) { first = append(first, items...) })
	unsubSecond := stream(func(items []DanmakuItem) { second = append(second, items...) })
	emit([]DanmakuItem{{Text: "one"}})

	if len(first) != 1 || len(second) != 1 {
		t.Fatalf("first=%d second=%d", len(first), len(second))
	}
	mu.Lock()
	gotBuilds := builds
	mu.Unlock()
	if gotBuilds != 1 {
		t.Fatalf("builds=%d", gotBuilds)
	}

	unsubFirst()
	unsubFirst()
	mu.Lock()
	gotBuilds = builds
	mu.Unlock()
	if gotBuilds != 1 {
		t.Fatalf("first unsubscribe rebuilt: builds=%d", gotBuilds)
	}
	emit([]DanmakuItem{{Text: "two"}})
	if len(first) != 1 || len(second) != 2 {
		t.Fatalf("after first unsubscribe: first=%d second=%d", len(first), len(second))
	}

	unsubSecond()
	mu.Lock()
	gotBuilds = builds
	mu.Unlock()
	if gotBuilds != 1 {
		t.Fatalf("last unsubscribe rebuilt: builds=%d", gotBuilds)
	}
	stream(func(items []DanmakuItem) { second = append(second, items...) })
	mu.Lock()
	gotBuilds = builds
	mu.Unlock()
	if gotBuilds != 1 {
		t.Fatalf("rebuild within TTL: builds=%d", gotBuilds)
	}
}

func TestSharedStreamOneShotRemoved(t *testing.T) {
	pool := &sharedStreamGroup{streams: map[string]*sharedStreamEntry{}}
	key := "video"
	builds := 0
	stream := pool.subscribe(key, SharedStreamOptions{}, func(func([]DanmakuItem)) func() {
		builds++
		return func() {}
	})
	unsub := stream(func([]DanmakuItem) {})
	unsub()
	stream(func([]DanmakuItem) {})
	if builds != 2 {
		t.Fatalf("one-shot stream reused: builds=%d", builds)
	}
}

func TestSharedStreamUnsubscribeDuringBuild(t *testing.T) {
	pool := &sharedStreamGroup{streams: map[string]*sharedStreamEntry{}}
	key := "room"
	var opened bool
	stream := pool.subscribe(key, SharedStreamOptions{Reusable: true}, func(func([]DanmakuItem)) func() {
		opened = true
		return func() { opened = false }
	})
	unsub := stream(func([]DanmakuItem) {})
	unsub()
	stream(func([]DanmakuItem) {})
	if !opened {
		t.Fatal("stream should stay open when resubscribed during build")
	}
}

func TestSharedStreamOneShotUnsubscribeDuringBuild(t *testing.T) {
	pool := &sharedStreamGroup{streams: map[string]*sharedStreamEntry{}}
	stopped := false
	stream := pool.subscribe("video", SharedStreamOptions{}, func(onItems func([]DanmakuItem)) func() {
		onItems(nil)
		return func() { stopped = true }
	})
	unsub := stream(func([]DanmakuItem) {})
	unsub()
	if !stopped {
		t.Fatal("one-shot stream should stop after last subscriber leaves during build")
	}
}

func TestSharedStreamReusableUnsubscribeDuringBuild(t *testing.T) {
	pool := &sharedStreamGroup{streams: map[string]*sharedStreamEntry{}}
	stopped := false
	stream := pool.subscribe("room", SharedStreamOptions{Reusable: true, IdleTTL: 10 * time.Millisecond},
		func(func([]DanmakuItem)) func() { return func() { stopped = true } })
	unsub := stream(func([]DanmakuItem) {})
	unsub()
	time.Sleep(40 * time.Millisecond)
	if !stopped {
		t.Fatal("idle stream should stop after TTL")
	}
}

func TestSharedDanmakuOnlySharesLive(t *testing.T) {
	builds := 0
	build := func(func([]DanmakuItem)) func() {
		builds++
		return func() {}
	}
	liveID := "live-" + t.Name() + "-" + strconv.FormatInt(time.Now().UnixNano(), 10)
	live := SharedDanmaku("bili", liveID, "live", build)
	unsubLiveA := live(func([]DanmakuItem) {})
	unsubLiveB := live(func([]DanmakuItem) {})
	if builds != 1 {
		t.Fatalf("live builds=%d", builds)
	}
	unsubLiveA()
	unsubLiveB()

	vodID := "vod-" + t.Name() + "-" + strconv.FormatInt(time.Now().UnixNano(), 10)
	vod := SharedDanmaku("bili", vodID, "vod", build)
	unsubVodA := vod(func([]DanmakuItem) {})
	unsubVodB := vod(func([]DanmakuItem) {})
	if builds != 3 {
		t.Fatalf("vod builds=%d", builds)
	}
	unsubVodA()
	unsubVodB()
}
