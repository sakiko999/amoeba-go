// bilibili VOD 弹幕测试：kind=video 路由、seg.so 分片拉取与 500 条分批推送、JSON 风控响应过滤、退订取消。

package bili

import (
	"bytes"
	"encoding/binary"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"mygo-host/platform"
)

func encodeDanmakuSeg(elems []danmakuElem) []byte {
	var out bytes.Buffer
	appendVarint := func(b *bytes.Buffer, v uint64) {
		var tmp [10]byte
		n := binary.PutUvarint(tmp[:], v)
		b.Write(tmp[:n])
	}
	for _, e := range elems {
		var elem bytes.Buffer
		appendVarint(&elem, 2<<3)
		appendVarint(&elem, uint64(e.progress))
		appendVarint(&elem, 3<<3)
		appendVarint(&elem, uint64(e.mode))
		appendVarint(&elem, 5<<3)
		appendVarint(&elem, uint64(e.color))
		appendVarint(&elem, (7<<3)|2)
		appendVarint(&elem, uint64(len(e.content)))
		elem.WriteString(e.content)

		appendVarint(&out, (1<<3)|2)
		appendVarint(&out, uint64(elem.Len()))
		out.Write(elem.Bytes())
	}
	return out.Bytes()
}

func bytesResponse(status int, ct string, data []byte) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{ct}},
		Body:       io.NopCloser(bytes.NewReader(data)),
	}
}

func TestVodDanmakuKindAndBatchStreaming(t *testing.T) {
	// 生成 600 条逆序弹幕（测试按 timeMs 升序 + 500 条分批推送）
	seg1Elems := make([]danmakuElem, 600)
	for i := 0; i < 600; i++ {
		seg1Elems[i] = danmakuElem{
			progress: (600 - i) * 100,
			mode:     1,
			color:    0xffffff,
			content:  "dm",
		}
	}
	seg1Bytes := encodeDanmakuSeg(seg1Elems)
	seg2Bytes := encodeDanmakuSeg([]danmakuElem{{progress: 400000, mode: 5, color: 0xff0000, content: "top"}})

	fs := &fakeServer{}
	fs.respond = func(req *http.Request) (*http.Response, error) {
		u := req.URL.String()
		switch {
		case strings.Contains(u, "/x/web-interface/view"):
			return jsonResponse(http.StatusOK, `{"code":0,"data":{"cid":1176840,"duration":400}}`), nil
		case strings.Contains(u, "segment_index=1"):
			return bytesResponse(http.StatusOK, "application/octet-stream", seg1Bytes), nil
		case strings.Contains(u, "segment_index=2"):
			return bytesResponse(http.StatusOK, "application/octet-stream", seg2Bytes), nil
		case strings.Contains(u, "segment_index=3"):
			// 模拟越界段或风控 JSON 响应：应被跳过而不解码乱码
			return jsonResponse(http.StatusOK, `{"code":-352,"message":"risk"}`), nil
		default:
			return jsonResponse(http.StatusNotFound, `{}`), nil
		}
	}
	sc := newTestContext(t, fs, testNow)
	c := newClient(sc)

	var (
		mu      sync.Mutex
		batches [][]platform.DanmakuItem
		total   int
	)
	done := make(chan struct{})
	cookie := "SESSDATA=abc"
	// 传入 kind="video"（前端/player-h5 默认透传的条目 kind）应同样走 VOD
	stream := c.getDanmaku("BV1xx411c7mD", platform.DanmakuInfo{Kind: "video", Cookie: &cookie})
	unsub := stream(func(items []platform.DanmakuItem) {
		mu.Lock()
		defer mu.Unlock()
		batches = append(batches, items)
		total += len(items)
		if total >= 601 {
			select {
			case <-done:
			default:
				close(done)
			}
		}
	})
	defer unsub()

	select {
	case <-done:
	case <-time.After(3 * time.Second):
		mu.Lock()
		got := total
		mu.Unlock()
		t.Fatalf("等待弹幕超时: got %d, want 601", got)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(batches) < 3 || len(batches[0]) != vodDanmakuBatchSize || len(batches[1]) != 100 || len(batches[2]) != 1 {
		t.Fatalf("batches 长度分布异常: count=%d", len(batches))
	}
	if *batches[0][0].TimeMs != 100 || *batches[1][99].TimeMs != 60000 {
		t.Errorf("首段应按 timeMs 升序: first=%d last=%d", *batches[0][0].TimeMs, *batches[1][99].TimeMs)
	}
	if batches[2][0].Text != "top" || *batches[2][0].Color != "#ff0000" {
		t.Errorf("二段弹幕异常: %+v", batches[2][0])
	}

	req1 := fs.find("segment_index=1")
	if req1 == nil || req1.Header.Get("cookie") != "SESSDATA=abc" ||
		req1.Header.Get("referer") != "https://www.bilibili.com/video/BV1xx411c7mD" {
		t.Errorf("seg 请求头缺失: %+v", req1)
	}
}

func TestVodDanmakuUnsubscribeStopsRequests(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	fs := &fakeServer{}
	fs.respond = func(req *http.Request) (*http.Response, error) {
		if strings.Contains(req.URL.String(), "/x/web-interface/view") {
			close(started)
			<-release
			return jsonResponse(http.StatusOK, `{"code":0,"data":{"cid":1,"duration":100}}`), nil
		}
		return bytesResponse(http.StatusOK, "application/octet-stream", encodeDanmakuSeg([]danmakuElem{{progress: 100, mode: 1, color: 0xffffff, content: "late"}})), nil
	}
	c := newClient(newTestContext(t, fs, testNow))
	called := make(chan struct{}, 1)
	unsub := c.getDanmaku("BV1test", platform.DanmakuInfo{Kind: "vod"})(func([]platform.DanmakuItem) {
		called <- struct{}{}
	})
	<-started
	unsub()
	close(release)
	time.Sleep(30 * time.Millisecond)
	select {
	case <-called:
		t.Fatal("退订后不应再推送弹幕")
	default:
	}
}
