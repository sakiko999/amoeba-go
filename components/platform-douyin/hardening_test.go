// douyin 安全与健壮性测试:匿名 Cookie TTL/失效重试、signed URL 脱敏、
// reflow_room_info 占位流过滤以及三级取流结构化日志。

package douyin

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"mygo-host/platform"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func makeResp(status int, body string, headers http.Header) *http.Response {
	if headers == nil {
		headers = make(http.Header)
	}
	return &http.Response{
		StatusCode: status,
		Header:     headers,
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func TestCookieJarStateTTLAndInvalidate(t *testing.T) {
	var state cookieJarState
	calls := 0

	// 1. Warmup fails -> fallback defaultTTWID with 1-minute TTL.
	got := state.load(1000, func() string {
		calls++
		return ""
	})
	if got != defaultTTWID || calls != 1 {
		t.Fatalf("got=%q calls=%d, want defaultTTWID and 1 call", got, calls)
	}
	// Within 1m -> cached.
	_ = state.load(1000+30*1000, func() string {
		calls++
		return "ttwid=real1"
	})
	if calls != 1 {
		t.Fatalf("calls=%d within fallback TTL, want 1", calls)
	}
	// Past 1m -> refreshes and gets real cookie with 30-minute TTL.
	got = state.load(1000+anonFallbackTTLMs, func() string {
		calls++
		return "ttwid=real1"
	})
	if got != "ttwid=real1" || calls != 2 {
		t.Fatalf("got=%q calls=%d, want real1 and 2 calls", got, calls)
	}
	// Within 30m -> cached.
	got = state.load(1000+anonFallbackTTLMs+10*60*1000, func() string {
		calls++
		return "ttwid=real2"
	})
	if got != "ttwid=real1" || calls != 2 {
		t.Fatalf("got=%q calls=%d within 30m TTL, want cached real1", got, calls)
	}
	// Invalidate forces immediate refresh.
	state.invalidate()
	got = state.load(1000+anonFallbackTTLMs+10*60*1000, func() string {
		calls++
		return "ttwid=real2"
	})
	if got != "ttwid=real2" || calls != 3 {
		t.Fatalf("got=%q calls=%d after invalidate, want real2 and 3 calls", got, calls)
	}
}

func TestFetchRoomRedactionAndAnonRetry(t *testing.T) {
	resetState()
	t.Cleanup(resetState)

	enterCalls := 0
	warmupCalls := 0
	var seenCookies []string

	sc := testContext()
	sc.HTTP = &platform.HostClient{HTTP: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if strings.HasPrefix(r.URL.Path, "/webcast/room/web/enter/") {
			enterCalls++
			seenCookies = append(seenCookies, r.Header.Get("Cookie"))
			if enterCalls == 1 {
				return makeResp(http.StatusUnsupportedMediaType, "bad session", nil), nil
			}
			return makeResp(http.StatusOK, `{"status_code":0,"data":{"data":[{"status":2}]}}`, nil), nil
		}
		warmupCalls++
		h := make(http.Header)
		h.Add("Set-Cookie", fmt.Sprintf("ttwid=anon_%d; Path=/", warmupCalls))
		return makeResp(http.StatusOK, "ok", h), nil
	})}}

	data, err := fetchRoom(context.Background(), sc, "88888")
	if err != nil {
		t.Fatalf("expected retry to succeed, got %v", err)
	}
	statusCode, ok := platform.ToInt(data.StatusCode)
	if enterCalls != 2 || warmupCalls != 2 || !ok || statusCode != 0 {
		t.Fatalf("enterCalls=%d warmupCalls=%d status=%v", enterCalls, warmupCalls, data.StatusCode)
	}
	if seenCookies[0] == seenCookies[1] {
		t.Fatalf("expected refreshed cookie on retry, got %v", seenCookies)
	}

	// Logged-in 415 does not anon-retry; HTTP and empty body errors preserve messages without signed URL params.
	creds := platform.NewCredentials(filepath.Join(t.TempDir(), "creds.json"))
	_ = creds.Set("douyin", "ttwid=user_logged_in")
	loggedSC := testContext()
	loggedSC.Creds = creds
	enterCalls = 0
	loggedSC.HTTP = &platform.HostClient{HTTP: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		enterCalls++
		if enterCalls == 1 {
			return makeResp(http.StatusUnsupportedMediaType, "415", nil), nil
		}
		return makeResp(http.StatusOK, "", nil), nil
	})}}

	_, err = fetchRoom(context.Background(), loggedSC, "88888")
	if err == nil || enterCalls != 1 {
		t.Fatalf("logged-in 415 should not anon-retry: enterCalls=%d err=%v", enterCalls, err)
	}
	if strings.Contains(err.Error(), "msToken") || strings.Contains(err.Error(), "a_bogus") {
		t.Fatalf("error leaked signed URL params: %v", err)
	}

	_, err = fetchRoom(context.Background(), loggedSC, "88888")
	if err == nil || !strings.Contains(err.Error(), "douyin empty body for room 88888") {
		t.Fatalf("unexpected empty body error: %v", err)
	}
	if strings.Contains(err.Error(), "msToken") || strings.Contains(err.Error(), "a_bogus") {
		t.Fatalf("empty body error leaked signed URL params: %v", err)
	}
}

func TestFilterPlayableRejectsReflowReplayAndLogsTiers(t *testing.T) {
	resetState()
	t.Cleanup(resetState)

	raw := json.RawMessage(`{
		"flv_pull_url": {
			"FULL_HD1": "https://cdn.example.com/replay.flv?rtm_expr_tag=reflow_room_info&k=1",
			"HD1": "https://cdn.example.com/live_hd.flv"
		}
	}`)
	streams := parseReflowStreams(raw)
	if len(streams) != 1 || streams[0].URL != "https://cdn.example.com/live_hd.flv" {
		t.Fatalf("expected reflow_room_info to be filtered out, got %+v", streams)
	}

	var logs []string
	sc := testContext()
	sc.Logf = func(format string, args ...any) {
		logs = append(logs, fmt.Sprintf(format, args...))
	}
	sc.HTTP = &platform.HostClient{HTTP: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/webcast/room/web/enter/"):
			return makeResp(http.StatusOK, `{"status_code":0,"data":{"data":[{"id_str":"7001","status":2,"stream_url":{}}]}}`, nil), nil
		case strings.HasPrefix(r.URL.Path, "/webcast/room/reflow/info/"):
			return makeResp(http.StatusOK, `{"data":{"room":{"stream_url":{"flv_pull_url":{"HD1":"https://cdn.example.com/ok.flv"}}}}}`, nil), nil
		default:
			h := make(http.Header)
			h.Add("Set-Cookie", "ttwid=anon_log; Path=/")
			return makeResp(http.StatusOK, "ok", h), nil
		}
	})}}

	streams, err := resolveLiveStreams(context.Background(), sc, "12345")
	if err != nil || len(streams) != 1 {
		t.Fatalf("streams=%+v err=%v", streams, err)
	}
	joined := strings.Join(logs, "\n")
	if !strings.Contains(joined, "tier=enter") || !strings.Contains(joined, "tier=reflow") || !strings.Contains(joined, "ms=") {
		t.Fatalf("expected structured tier/latency logs, got:\n%s", joined)
	}
}
