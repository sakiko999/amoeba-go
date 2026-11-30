// 小红书用户笔记渠道单元测试：捕获 user_posted（含 note_card 外层字段）与诊断日志、SSR 回落去重、未登录门禁与关页。

package xhs

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"mygo-host/platform"
)

func logRecorder(logs *[]string) func(string, ...any) {
	return func(format string, args ...any) {
		*logs = append(*logs, fmt.Sprintf(format, args...))
	}
}

func TestXhsUserNotesCaptureAndMapping(t *testing.T) {
	fake, page := newFakeBrowser()
	page.pageLogged = true
	page.navResponses = []platform.CapturedResponse{{
		URL: "https://edith.xiaohongshu.com/api/sns/web/v1/user_posted?num=30&cursor=&xsec_token=SECRET_API_TOK",
		Body: `{
			"code": 0,
			"data": {
				"notes": [{
					"note_id": "n100",
					"display_title": "咖啡拉花日记",
					"type": "video",
					"xsec_token": "tok_abc",
					"cover": {"url_default": "http://sns-webpic.xhscdn.com/c1.jpg", "width": 1080, "height": 1440},
					"interact_info": {"liked_count": "1.2万"},
					"user": {"user_id": "u1", "nickname": "咖啡师", "avatar": "//sns-avatar.xhscdn.com/a.jpg"}
				}, {
					"id": "n101",
					"xsec_token": "tok_outer",
					"note_card": {
						"display_title": "外层字段卡片",
						"type": "normal",
						"cover": {"url_default": "https://sns-webpic.xhscdn.com/c2.jpg"},
						"interactInfo": {"likedCount": 88}
					}
				}]
			}
		}`,
	}}

	var logs []string
	sc := testContext(fake)
	sc.Logf = logRecorder(&logs)
	res, err := channels(sc)[0].GetSource(platform.SourceInfo{"uid": "u1"}).Fetch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items) != 2 || fake.closed != 1 {
		t.Fatalf("items=%d closed=%d", len(res.Items), fake.closed)
	}
	it := res.Items[0]
	if it.Kind != platform.KindSocial || it.ID != "xhs-note-n100" ||
		it.URL == nil || !strings.Contains(*it.URL, "/explore/n100?xsec_token=tok_abc") {
		t.Errorf("item = %+v", it)
	}
	if it.HasVideo == nil || !*it.HasVideo || it.Likes == nil || *it.Likes != 12000 {
		t.Errorf("video/likes = %v/%v", it.HasVideo, it.Likes)
	}
	if len(it.Images) != 1 || it.Images[0].URL != "https://sns-webpic.xhscdn.com/c1.jpg" ||
		it.Author == nil || *it.Author.Avatar != "https://sns-avatar.xhscdn.com/a.jpg" {
		t.Errorf("images/author = %+v/%+v", it.Images, it.Author)
	}
	outer := res.Items[1]
	if outer.ID != "xhs-note-n101" || outer.URL == nil ||
		!strings.Contains(*outer.URL, "/explore/n101?xsec_token=tok_outer") ||
		outer.Likes == nil || *outer.Likes != 88 {
		t.Errorf("outer note_card = %+v", outer)
	}
	joined := strings.Join(logs, "\n")
	if !strings.Contains(joined, "source=api") ||
		!strings.Contains(joined, "/api/sns/web/v1/user_posted(cursor=empty,code=0,notes=2)") ||
		strings.Contains(joined, "SECRET_API_TOK") {
		t.Errorf("logs = %q", joined)
	}
	assertOrder(t, fake.calls, "Do:"+xhsBase, "CaptureNavigate", "CloseTab:"+xhsBase)
}

func TestXhsUserNotesNonEmptyCursorMergesSSRFirstPage(t *testing.T) {
	fake, page := newFakeBrowser()
	page.pageLogged = true
	page.noteState = `[
		{"noteId":"ssr1","displayTitle":"首屏置顶","coverUrl":"http://img.xhscdn.com/1.jpg","likedCount":100},
		{"noteId":"ssr2","displayTitle":"首屏第二条","coverUrl":"http://img.xhscdn.com/2.jpg","likedCount":20}
	]`
	page.navResponses = []platform.CapturedResponse{{
		URL:  "https://edith.xiaohongshu.com/api/sns/web/v1/user_posted?num=30&cursor=CUR_PAGE2&xsec_token=SECRET_P2",
		Body: `{"code":0,"data":{"notes":[{"note_id":"ssr2","display_title":"重复条"},{"note_id":"p2_1","display_title":"第二页新笔记","cover":{"url_default":"https://img.xhscdn.com/p2.jpg"}}]}}`,
	}}

	var logs []string
	sc := testContext(fake)
	sc.Logf = logRecorder(&logs)
	res, err := channels(sc)[0].GetSource(platform.SourceInfo{"uid": "u1"}).Fetch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items) != 3 {
		t.Fatalf("items = %d, want 3: %+v", len(res.Items), res.Items)
	}
	if res.Items[0].ID != "xhs-note-ssr1" || res.Items[1].ID != "xhs-note-ssr2" || res.Items[2].ID != "xhs-note-p2_1" {
		t.Errorf("order/dedupe = %s, %s, %s", res.Items[0].ID, res.Items[1].ID, res.Items[2].ID)
	}
	joined := strings.Join(logs, "\n")
	if !strings.Contains(joined, "source=ssr+api") ||
		!strings.Contains(joined, "/api/sns/web/v1/user_posted(cursor=set,code=0,notes=2)") ||
		strings.Contains(joined, "CUR_PAGE2") ||
		strings.Contains(joined, "SECRET_P2") {
		t.Errorf("logs = %q", joined)
	}
}

func TestXhsUserNotesSSRFallbackAndLoginGate(t *testing.T) {
	fake, page := newFakeBrowser()
	page.pageLogged = true
	page.navResponses = []platform.CapturedResponse{{
		URL:  "https://edith.xiaohongshu.com/api/sns/web/v1/user/otherinfo?xsec_token=SECRET_TOK",
		Body: `{"code":0,"data":{"notes":[{"note_id":"wrong"}]}}`,
	}}
	page.noteState = `[
		{"noteId":"n2","displayTitle":"SSR笔记","coverUrl":"http://img.xhscdn.com/2.jpg","likedCount":42},
		{"noteId":"n2","displayTitle":"重复SSR笔记","coverUrl":"http://img.xhscdn.com/2.jpg","likedCount":42}
	]`

	var logs []string
	sc := testContext(fake)
	sc.Logf = logRecorder(&logs)
	res, err := channels(sc)[0].GetSource(platform.SourceInfo{"uid": "u2"}).Fetch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items) != 1 || res.Items[0].ID != "xhs-note-n2" || *res.Items[0].Likes != 42 {
		t.Errorf("ssr fallback = %+v", res.Items)
	}
	joined := strings.Join(logs, "\n")
	if !strings.Contains(joined, "source=ssr") ||
		!strings.Contains(joined, "/api/sns/web/v1/user/otherinfo(code=0,notes=1)") ||
		strings.Contains(joined, "SECRET_TOK") {
		t.Errorf("logs = %q", joined)
	}

	fake2, page2 := newFakeBrowser()
	page2.pageLogged = false
	_, err = channels(testContext(fake2))[0].GetSource(platform.SourceInfo{"uid": "u2"}).Fetch(context.Background())
	if !errors.Is(err, platform.ErrBrowserLoginRequired) {
		t.Errorf("err = %v, want ErrBrowserLoginRequired", err)
	}
}
