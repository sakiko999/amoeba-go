package douyin

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"testing"

	"mygo-host/platform"
)

func TestChannelsDeclaration(t *testing.T) {
	list := channels(testContext())
	want := []struct{ key, name, kind string }{
		{"live:douyin:hot", "抖音直播热门", string(platform.KindLive)},
		{"live:douyin:category", "抖音分区直播", string(platform.KindLive)},
		{"live:douyin:categories", "抖音分区列表", string(platform.KindCategory)},
		{"live:douyin", "抖音直播房间", string(platform.KindLive)},
		{"douyin:user_video", "抖音个人投稿", string(platform.KindVideo)},
		{"douyin:user_social", "抖音用户作品（视频与图文）", string(platform.KindSocial)},
	}
	if len(list) != len(want) {
		t.Fatalf("channels = %d, want %d", len(list), len(want))
	}
	for i, w := range want {
		if list[i].Key() != w.key || list[i].Name() != w.name || string(list[i].Kind()) != w.kind {
			t.Errorf("channels[%d] = %s/%s/%s, want %s", i, list[i].Key(), list[i].Name(), list[i].Kind(), w.key)
		}
	}
}

func TestFetchLiveRooms(t *testing.T) {
	resetState()
	t.Cleanup(resetState)
	var query url.Values
	var header http.Header
	withLiveServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			w.Header().Add("Set-Cookie", "ttwid=warm; Path=/")
		case "/webcast/web/partition/detail/room/v2/":
			query, header = r.URL.Query(), r.Header.Clone()
			w.Write(fixture(t, "live_partition_rooms.json"))
		default:
			http.NotFound(w, r)
		}
	})
	items, err := fetchLiveRooms(context.Background(), testContext(), "live:douyin:category", "105", "4", 1)
	if err != nil {
		t.Fatal(err)
	}
	if query.Get("partition") != "105" || query.Get("partition_type") != "4" || query.Get("count") != "15" {
		t.Errorf("query = %v", query)
	}
	if header.Get("cookie") != "ttwid=warm" {
		t.Errorf("headers = %v", header)
	}
	if len(items) != 1 || items[0].ID != "douyin:6753235366" || items[0].SourceID != "live:douyin:category" {
		t.Fatalf("items = %+v", items)
	}
	if items[0].Online == nil || *items[0].Online != 1234 || items[0].RoomID == nil || *items[0].RoomID != "6753235366" {
		t.Errorf("item live fields = %+v", items[0])
	}
	if items[0].Author == nil || items[0].Author.Handle == nil || *items[0].Author.Handle != "MS4wLjABAAAAtest" ||
		items[0].Author.Avatar == nil || *items[0].Author.Avatar != "https://p.douyinpic.com/avatar.jpg" {
		t.Errorf("author = %+v", items[0].Author)
	}
}

func TestDouyinCategoryItems(t *testing.T) {
	tree := parseCategoryFixture(t)
	items := douyinCategoryItems("live:douyin:categories", testNow, tree)
	if len(items) != 2 {
		t.Fatalf("items = %+v", items)
	}
	top, sub := items[0], items[1]
	if top.ID != "douyin-partition:105" || top.Title != "舞蹈" || top.Summary == nil || *top.Summary != "1 个子分区" {
		t.Errorf("top = %+v", top)
	}
	if sub.CategoryChannel == nil || *sub.CategoryChannel != "live:douyin:category" ||
		sub.CategoryInfo["partition"] != "701" || sub.CategoryInfo["partitionType"] != "1" {
		t.Errorf("sub = %+v", sub)
	}
}

func parseCategoryFixture(t *testing.T) []douyinCategory {
	t.Helper()
	text, ok := extractCategoryJSON(string(fixture(t, "live_home.html")))
	if !ok {
		t.Fatal("fixture 未找到 categoryData")
	}
	var payload struct {
		CategoryData []struct {
			Partition    map[string]any `json:"partition"`
			SubPartition []struct {
				Partition map[string]any `json:"partition"`
			} `json:"sub_partition"`
		} `json:"categoryData"`
	}
	if err := json.Unmarshal([]byte(text), &payload); err != nil {
		t.Fatal(err)
	}
	tree := make([]douyinCategory, 0, len(payload.CategoryData))
	for _, row := range payload.CategoryData {
		category := douyinCategory{Partition: partitionOf(row.Partition)}
		for _, sub := range row.SubPartition {
			category.Subs = append(category.Subs, partitionOf(sub.Partition))
		}
		tree = append(tree, category)
	}
	return tree
}
