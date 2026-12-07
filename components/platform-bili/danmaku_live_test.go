package bili

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func danmuResponder(mid int, b3 string) func(*http.Request) (*http.Response, error) {
	return func(req *http.Request) (*http.Response, error) {
		u := req.URL.String()
		switch {
		case strings.Contains(u, "/x/web-interface/nav"):
			midField := ""
			if mid > 0 {
				midField = fmt.Sprintf(`"mid":%d,`, mid)
			}
			return jsonResponse(http.StatusOK, fmt.Sprintf(
				`{"code":0,"data":{%s"wbi_img":{"img_url":"https://i0.hdslb.com/bfs/wbi/img123.png","sub_url":"https://i0.hdslb.com/bfs/wbi/sub456.png"}}}`,
				midField,
			)), nil
		case strings.Contains(u, "/x/frontend/finger/spi"):
			return jsonResponse(http.StatusOK, fmt.Sprintf(`{"code":0,"data":{"b_3":%q,"b_4":"spi-b4"}}`, b3)), nil
		case strings.Contains(u, "/room/v1/Room/room_init"):
			return jsonResponse(http.StatusOK, `{"code":0,"data":{"room_id":21452505}}`), nil
		case strings.Contains(u, "/xlive/web-room/v1/index/getDanmuInfo"):
			return jsonResponse(http.StatusOK,
				`{"code":0,"data":{"token":"tok-abc","host_list":[{"host":"h1.example.com","wss_port":2245},{"host":"h2.example.com","wss_port":443}]}}`), nil
		default:
			return jsonResponse(http.StatusOK, `{"code":0,"data":{}}`), nil
		}
	}
}

func TestGetDanmuInfoUsesProviderCookie(t *testing.T) {
	f := &fakeServer{respond: danmuResponder(123456, "unused-b3")}
	sc := newTestContext(t, f, testNow)
	if err := sc.Creds.Set("bili", "SESSDATA=ok; buvid3=real-b3"); err != nil {
		t.Fatal(err)
	}
	c := newClient(sc)

	cred, err := c.getDanmuInfo(context.Background(), "24022841", nil)
	if err != nil {
		t.Fatal(err)
	}
	if cred.uid != 123456 || cred.buvid3 != "real-b3" || cred.roomID != 24022841 || len(cred.hosts) != 2 || cred.token != "tok-abc" {
		t.Fatalf("unexpected cred: %+v", cred)
	}
	req := f.find("/xlive/web-room/v1/index/getDanmuInfo")
	if req == nil {
		t.Fatal("missing getDanmuInfo request")
	}
	mustContain(t, req.URL, "id=24022841", "query room id")
	mustContain(t, req.URL, "type=0", "query type")
	mustContain(t, req.URL, "w_rid=", "query w_rid")
	mustContain(t, req.URL, "wts=", "query wts")
	cookie := req.Header.Get("Cookie")
	mustContain(t, cookie, "SESSDATA=ok", "request cookie")
	mustContain(t, cookie, "buvid3=real-b3", "request buvid3")
	if f.find("/finger/spi") != nil {
		t.Fatal("should not fetch /finger/spi when cookie already has buvid3")
	}
}

func TestGetDanmuInfoSyncsAnonBuvidWhenCookieMissingBuvid3(t *testing.T) {
	f := &fakeServer{respond: danmuResponder(7788, "spi-b3")}
	sc := newTestContext(t, f, testNow)
	if err := sc.Creds.Set("bili", "SESSDATA=ok"); err != nil {
		t.Fatal(err)
	}
	c := newClient(sc)

	cred, err := c.getDanmuInfo(context.Background(), "24022841", nil)
	if err != nil {
		t.Fatal(err)
	}
	if cred.uid != 7788 || cred.buvid3 != "spi-b3" {
		t.Fatalf("unexpected cred: %+v", cred)
	}
	req := f.find("/xlive/web-room/v1/index/getDanmuInfo")
	if req == nil {
		t.Fatal("missing getDanmuInfo request")
	}
	cookie := req.Header.Get("Cookie")
	mustContain(t, cookie, "SESSDATA=ok", "request cookie")
	mustContain(t, cookie, "buvid3=spi-b3", "synced anon buvid3")
}

func TestGetDanmuInfoAnonymousAndExplicitEmpty(t *testing.T) {
	cases := []struct {
		name           string
		providerCookie string
		explicit       *string
	}{
		{name: "no_provider_nil_cookie"},
		{name: "explicit_empty_overrides_provider", providerCookie: "SESSDATA=ok; buvid3=real-b3", explicit: func() *string { s := ""; return &s }()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeServer{respond: danmuResponder(999, "anon-b3")}
			sc := newTestContext(t, f, testNow)
			if tc.providerCookie != "" {
				if err := sc.Creds.Set("bili", tc.providerCookie); err != nil {
					t.Fatal(err)
				}
			}
			c := newClient(sc)

			cred, err := c.getDanmuInfo(context.Background(), "24022841", tc.explicit)
			if err != nil {
				t.Fatal(err)
			}
			if cred.uid != 0 || cred.buvid3 != "anon-b3" {
				t.Fatalf("unexpected cred: %+v", cred)
			}
			req := f.find("/xlive/web-room/v1/index/getDanmuInfo")
			if req == nil {
				t.Fatal("missing getDanmuInfo request")
			}
			cookie := req.Header.Get("Cookie")
			mustContain(t, cookie, "buvid3=anon-b3", "request anon buvid3")
			if strings.Contains(cookie, "SESSDATA") {
				t.Fatalf("anonymous request leaked SESSDATA: %q", cookie)
			}
		})
	}
}

func TestGetDanmuInfoExpiredSessionKeepsZeroUID(t *testing.T) {
	f := &fakeServer{respond: danmuResponder(0, "unused-b3")}
	sc := newTestContext(t, f, testNow)
	if err := sc.Creds.Set("bili", "SESSDATA=expired; DedeUserID=99999; buvid3=b3"); err != nil {
		t.Fatal(err)
	}
	c := newClient(sc)

	cred, err := c.getDanmuInfo(context.Background(), "24022841", nil)
	if err != nil {
		t.Fatal(err)
	}
	if cred.uid != 0 {
		t.Fatalf("expired session must yield uid=0, got %d", cred.uid)
	}
}

func TestGetDanmuInfoResolvesShortRoomID(t *testing.T) {
	f := &fakeServer{respond: danmuResponder(123456, "unused-b3")}
	sc := newTestContext(t, f, testNow)
	if err := sc.Creds.Set("bili", "SESSDATA=ok; buvid3=real-b3"); err != nil {
		t.Fatal(err)
	}
	c := newClient(sc)

	cred, err := c.getDanmuInfo(context.Background(), "6", nil)
	if err != nil {
		t.Fatal(err)
	}
	if cred.roomID != 21452505 {
		t.Fatalf("cred.roomID = %d, want 21452505", cred.roomID)
	}
	if f.find("/room/v1/Room/room_init?id=6") == nil {
		t.Fatal("expected room_init call for short room id")
	}
	req := f.find("/xlive/web-room/v1/index/getDanmuInfo")
	if req == nil {
		t.Fatal("missing getDanmuInfo request")
	}
	mustContain(t, req.URL, "id=21452505", "resolved room id in getDanmuInfo")
}

func TestLiveCredsHostRotation(t *testing.T) {
	initial := danmuCred{
		hosts: []danmuHost{
			{host: "h1.example.com", wssPort: 2245},
			{host: "h2.example.com", wssPort: 443},
		},
		roomID: 24022841,
		token:  "tok-1",
	}
	creds := &liveCreds{cur: initial}

	cur, idx := creds.current()
	if h := cur.hostAt(idx); h.host != "h1.example.com" || h.wssPort != 2245 {
		t.Fatalf("initial host = %+v", h)
	}

	next := initial
	next.token = "tok-2"
	creds.update(next)
	cur, idx = creds.current()
	if h := cur.hostAt(idx); h.host != "h2.example.com" || h.wssPort != 443 || cur.token != "tok-2" {
		t.Fatalf("rotated host #1 = %+v, token=%q", h, cur.token)
	}

	creds.update(next)
	cur, idx = creds.current()
	if h := cur.hostAt(idx); h.host != "h1.example.com" {
		t.Fatalf("rotated host #2 (wrap) = %+v", h)
	}
}
