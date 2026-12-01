// 小红书笔记详情渠道单元测试：/api/sns/web/v1/feed 捕获解析与 SSR 回落。

package xhs

import (
	"context"
	"strings"
	"testing"

	"mygo-host/platform"
)

func TestXhsNoteDetailCaptureAndSSRFallback(t *testing.T) {
	fake, page := newFakeBrowser()
	page.pageLogged = true
	page.navResponses = []platform.CapturedResponse{{
		URL: "https://edith.xiaohongshu.com/api/sns/web/v1/feed",
		Body: `{
			"code": 0,
			"data": {
				"items": [{
					"id": "n100",
					"note_card": {
						"note_id": "n100",
						"title": "完整笔记标题",
						"desc": "这是完整的笔记正文\n第二段内容",
						"type": "normal",
						"time": 1700000000000,
						"image_list": [
							{"url_default": "http://sns-webpic.xhscdn.com/1.jpg", "width": 1080, "height": 1440, "stream": {"h264": [{"master_url": "http://sns-video.xhscdn.com/live1.mp4"}]}},
							{"url_pre": "//sns-webpic.xhscdn.com/2.jpg", "width": 1080, "height": 1080}
						],
						"interact_info": {"liked_count": "1.2万", "comment_count": "88", "share_count": "15"},
						"user": {"user_id": "u1", "nickname": "作者", "avatar": "//sns-avatar.xhscdn.com/a.jpg"}
					}
				}]
			}
		}`,
	}}

	ch := channels(testContext(fake))[1]
	res, err := ch.GetSource(platform.SourceInfo{"noteId": "n100", "xsecToken": "tok1"}).Fetch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items) != 1 || fake.closed != 1 {
		t.Fatalf("items=%d closed=%d", len(res.Items), fake.closed)
	}
	it := res.Items[0]
	if it.Title != "完整笔记标题" || it.Content == nil || !strings.Contains(*it.Content, "第二段内容") ||
		it.PublishedAt == nil || *it.PublishedAt != 1700000000000 {
		t.Errorf("detail = %+v", it)
	}
	if len(it.Images) != 2 || it.Images[0].URL != "https://sns-webpic.xhscdn.com/1.jpg" ||
		it.Images[0].LiveVideo == nil || *it.Images[0].LiveVideo != "https://sns-video.xhscdn.com/live1.mp4" ||
		it.Images[1].URL != "https://sns-webpic.xhscdn.com/2.jpg" {
		t.Errorf("images = %+v", it.Images)
	}
	if *it.Likes != 12000 || *it.Replies != 88 || *it.Reposts != 15 {
		t.Errorf("counts = %v/%v/%v", it.Likes, it.Replies, it.Reposts)
	}

	// 捕获为空回落 SSR
	fake2, page2 := newFakeBrowser()
	page2.pageLogged = true
	page2.detailState = `{"noteId":"n200","title":"SSR标题","desc":"SSR正文","images":[{"url":"http://img.xhscdn.com/s1.jpg"}],"likedCount":9}`
	res2, err := channels(testContext(fake2))[1].GetSource(platform.SourceInfo{"noteId": "n200"}).Fetch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(res2.Items) != 1 || *res2.Items[0].Content != "SSR正文" ||
		res2.Items[0].Images[0].URL != "https://img.xhscdn.com/s1.jpg" {
		t.Errorf("ssr detail = %+v", res2.Items)
	}

	// video 笔记 + backup_urls / h265 回落验证
	vDetail := extractDetailCard("n300", map[string]any{
		"title": "视频笔记",
		"type":  "video",
		"image_list": []any{
			map[string]any{"url_default": "https://sns-webpic.xhscdn.com/cover.jpg", "stream": map[string]any{"h265": []any{map[string]any{"master_url": "http://sns-video.xhscdn.com/live265.mp4"}}}},
		},
		"video": map[string]any{
			"media": map[string]any{
				"stream": map[string]any{
					"h264": []any{map[string]any{"backup_urls": []any{"http://sns-video.xhscdn.com/v_bak.mp4"}}},
				},
			},
		},
	})
	if vDetail == nil || vDetail.VideoURL != "https://sns-video.xhscdn.com/v_bak.mp4" ||
		len(vDetail.Images) != 1 || vDetail.Images[0].LiveVideo != "https://sns-video.xhscdn.com/live265.mp4" {
		t.Fatalf("video/live fallback = %+v", vDetail)
	}
}
