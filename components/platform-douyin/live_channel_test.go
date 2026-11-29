package douyin

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"mygo-host/platform"
)

func TestLiveChannelByRoomIDs(t *testing.T) {
	resetState()
	t.Cleanup(resetState)
	withLiveServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			w.Header().Add("Set-Cookie", "ttwid=warm; Path=/")
		case "/webcast/room/web/enter/":
			rid := r.URL.Query().Get("web_rid")
			switch rid {
			case "1001":
				w.Write([]byte(`{"status_code":0,"data":{"data":[{"id_str":"7001","status":2,"title":"开播测试","user_count":321,"cover":{"url_list":["https://img.test/cover.jpg"]},"owner":{"nickname":"主播甲","sec_uid":"MS4wLjAB_A","avatar_thumb":{"url_list":["https://img.test/avatar.jpg"]}}}]}}`))
			case "1002":
				w.Write([]byte(`{"status_code":0,"data":{"data":[{"id_str":"7002","status":4,"title":"下播测试"}],"user":{"nickname":"主播乙","sec_uid":"MS4wLjAB_B"}}}`))
			default:
				w.WriteHeader(http.StatusInternalServerError)
			}
		default:
			http.NotFound(w, r)
		}
	})

	ch := liveChannel(testContext())
	res, err := ch.GetSource(platform.SourceInfo{"roomIds": "1001, 1002, 1003"}).Fetch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items) != 2 {
		t.Fatalf("items = %d, want 2 (1003 failed should be skipped)", len(res.Items))
	}
	live := res.Items[0]
	if live.RoomID == nil || *live.RoomID != "1001" || live.LiveStatus == nil || *live.LiveStatus != platform.LiveStatusLive {
		t.Errorf("live item status/roomId = %+v", live)
	}
	if live.Online == nil || *live.Online != 321 || live.Title != "开播测试" || live.Thumbnail == nil || *live.Thumbnail != "https://img.test/cover.jpg" {
		t.Errorf("live item details = %+v", live)
	}
	if live.Author == nil || live.Author.Name != "主播甲" || live.Author.Handle == nil || *live.Author.Handle != "MS4wLjAB_A" {
		t.Errorf("live author = %+v", live.Author)
	}
	off := res.Items[1]
	if off.RoomID == nil || *off.RoomID != "1002" || off.LiveStatus == nil || *off.LiveStatus != platform.LiveStatusOffline {
		t.Errorf("offline item = %+v", off)
	}
}

func TestLiveChannelAllFailed(t *testing.T) {
	resetState()
	t.Cleanup(resetState)
	withLiveServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			w.Header().Add("Set-Cookie", "ttwid=warm; Path=/")
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
	})
	_, err := liveChannel(testContext()).GetSource(platform.SourceInfo{"roomIds": "1, 2"}).Fetch(context.Background())
	if err == nil || !strings.Contains(err.Error(), "全部房间拉取失败") {
		t.Fatalf("err = %v", err)
	}
}

func TestLiveChannelBySecUID(t *testing.T) {
	resetState()
	t.Cleanup(resetState)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			w.Header().Add("Set-Cookie", "ttwid=warm; Path=/")
		case "/aweme/v1/web/user/profile/other/":
			w.Write([]byte(`{"status_code":0,"user":{"live_status":1,"unique_id":"dy666","short_id":"0"}}`))
		case "/webcast/room/web/enter/":
			if r.URL.Query().Get("web_rid") != "dy666" {
				http.NotFound(w, r)
				return
			}
			w.Write([]byte(`{"status_code":0,"data":{"data":[{"id_str":"7009","status":2,"title":"抖音直播间标题","user_count":888,"owner":{"nickname":"测试主播"}}]}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	oldLive, oldReflow, oldProfile := liveBase, reflowBase, profileAPI
	liveBase, reflowBase, profileAPI = srv.URL, srv.URL, srv.URL+"/aweme/v1/web/user/profile/other/"
	t.Cleanup(func() {
		liveBase, reflowBase, profileAPI = oldLive, oldReflow, oldProfile
		srv.Close()
	})

	res, err := liveChannel(testContext()).GetSource(platform.SourceInfo{"secUid": "MS4wLjAB_TEST"}).Fetch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items) != 1 {
		t.Fatalf("items = %d, want 1", len(res.Items))
	}
	it := res.Items[0]
	if it.LiveStatus == nil || *it.LiveStatus != platform.LiveStatusLive {
		t.Errorf("liveStatus = %v", it.LiveStatus)
	}
	if it.RoomID == nil || *it.RoomID != "dy666" || it.Title != "抖音直播间标题" {
		t.Errorf("roomId/title = %v / %q", it.RoomID, it.Title)
	}
	if it.Author == nil || it.Author.Handle == nil || *it.Author.Handle != "MS4wLjAB_TEST" {
		t.Errorf("author handle = %+v", it.Author)
	}
}
