// 斗鱼纯 HTTP 扫码与 safeAuth 续期单测。

package douyu

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"mygo-host/platform/login"
	"mygo-host/platform/login/logintest"
)

func TestDouyuLoginFlowHTTP(t *testing.T) {
	var authCalls atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/scan/generateCode", func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Fatal(err)
		}
		if r.PostForm.Get("client_id") != "1" || !strings.Contains(r.Header.Get("Cookie"), "dy_did=b") {
			t.Fatalf("unexpected generateCode req: form=%v cookie=%q", r.PostForm, r.Header.Get("Cookie"))
		}
		w.Header().Add("Set-Cookie", "passport_sid=ps1; Path=/")
		_, _ = fmt.Fprint(w, `{"error":0,"data":{"code":"C1","expire":300,"url":"https://passport.douyu.com/scan/1"}}`)
	})
	mux.HandleFunc("/japi/scan/auth", func(w http.ResponseWriter, _ *http.Request) {
		if authCalls.Add(1) == 1 {
			_, _ = fmt.Fprint(w, `{"error":-2}`)
			return
		}
		w.Header().Add("Set-Cookie", "LTP0=ltp_secret; Path=/")
		_, _ = fmt.Fprint(w, `{"error":0,"data":{"url":"https://www.douyu.com/api/passport/login?t=1"}}`)
	})
	mux.HandleFunc("/api/passport/login", func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.Header.Get("Cookie"), "LTP0=ltp_secret") {
			t.Fatalf("main login missing LTP0: %q", r.Header.Get("Cookie"))
		}
		w.Header().Add("Set-Cookie", "acf_auth=auth1; Domain=.douyu.com; Path=/")
		w.Header().Add("Set-Cookie", "acf_uid=12345; Domain=.douyu.com; Path=/")
		w.Header().Add("Set-Cookie", "acf_nickname=%E6%B5%8B%E8%AF%95%20%E4%B8%BB%E6%92%AD; Domain=.douyu.com; Path=/")
		_, _ = w.Write([]byte(`appClient_json_callback({"error":0,"data":{"nickname":"%E6%B5%8B%E8%AF%95%20%E4%B8%BB%E6%92%AD"}})`))
	})

	b := &logintest.Browser{}
	env, srv := logintest.Env(mux, b)
	t.Cleanup(srv.Close)

	sess := &login.Session{}
	qr, qrText, err := douyuHTTPStart(context.Background(), env, sess)
	if err != nil {
		t.Fatal(err)
	}
	if qr != "" || qrText != "https://passport.douyu.com/scan/1" {
		t.Fatalf("start = %q / %q", qr, qrText)
	}

	done, _, _, err := douyuHTTPPoll(context.Background(), env, sess)
	if err != nil || done {
		t.Fatalf("first poll = done=%v err=%v", done, err)
	}
	sess.Data.(*douyuSession).lastPoll = time.Time{}

	done, cookies, user, err := douyuHTTPPoll(context.Background(), env, sess)
	if err != nil {
		t.Fatal(err)
	}
	if !done || user != "测试 主播" {
		t.Fatalf("second poll = done=%v user=%q", done, user)
	}
	if cookies["LTP0"] != "ltp_secret" || cookies["acf_auth"] != "auth1" || cookies["dy_did"] == "" {
		t.Fatalf("stored cookies missing fields: %+v", cookies)
	}
	sawAuth := false
	for _, c := range b.Injected {
		if strings.EqualFold(c.Name, "LTP0") {
			t.Fatalf("LTP0 leaked into browser cookies: %+v", c)
		}
		if c.Name == "acf_auth" && c.Domain == ".douyu.com" {
			sawAuth = true
		}
	}
	if !sawAuth {
		t.Fatalf("acf_auth not injected to browser: %+v", b.Injected)
	}
}

func TestDouyuLoginFlowExpiredAndInvalidCallback(t *testing.T) {
	mux := http.NewServeMux()
	mode := "expired"
	mainHits := 0
	mux.HandleFunc("/scan/generateCode", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, `{"error":0,"data":{"code":"C1","url":"https://passport.douyu.com/scan/1"}}`)
	})
	mux.HandleFunc("/japi/scan/auth", func(w http.ResponseWriter, _ *http.Request) {
		if mode == "expired" {
			_, _ = fmt.Fprint(w, `{"error":-3}`)
			return
		}
		_, _ = fmt.Fprint(w, `{"error":0,"data":{"url":"https://evil.example/api/passport/login"}}`)
	})
	mux.HandleFunc("/api/passport/login", func(w http.ResponseWriter, _ *http.Request) {
		mainHits++
		_, _ = fmt.Fprint(w, `{}`)
	})

	env, srv := logintest.Env(mux, &logintest.Browser{})
	t.Cleanup(srv.Close)

	sess := &login.Session{}
	if _, _, err := douyuHTTPStart(context.Background(), env, sess); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := douyuHTTPPoll(context.Background(), env, sess); !errors.Is(err, login.ErrExpired) {
		t.Fatalf("expired err = %v", err)
	}

	mode = "evil"
	sess.Data.(*douyuSession).lastPoll = time.Time{}
	if _, _, _, err := douyuHTTPPoll(context.Background(), env, sess); err == nil || mainHits != 0 {
		t.Fatalf("expected invalid callback rejection without hitting main login, err=%v hits=%d", err, mainHits)
	}
}

func TestDouyuHTTPRefresh(t *testing.T) {
	mode := "ok"
	mux := http.NewServeMux()
	mux.HandleFunc("/lapi/passport/iframe/safeAuth", func(w http.ResponseWriter, r *http.Request) {
		if ck := r.Header.Get("Cookie"); ck != "dy_did=did1; LTP0=ltp1" {
			t.Fatalf("safeAuth cookie = %q, want only dy_did and LTP0", ck)
		}
		switch mode {
		case "ok":
			w.Header().Add("Set-Cookie", "acf_auth=auth_new; Path=/")
			w.Header().Add("Set-Cookie", "acf_uid=12345; Path=/")
			_, _ = fmt.Fprint(w, `axiosJsonpCallback({"error":0})`)
		case "uid_mismatch":
			w.Header().Add("Set-Cookie", "acf_auth=auth_other; Path=/")
			w.Header().Add("Set-Cookie", "acf_uid=99999; Path=/")
			_, _ = fmt.Fprint(w, `axiosJsonpCallback({"error":0})`)
		case "no_set_cookie":
			_, _ = fmt.Fprint(w, `axiosJsonpCallback({"error":0})`)
		case "api_err":
			w.Header().Add("Set-Cookie", "acf_auth=auth_new; Path=/")
			_, _ = fmt.Fprint(w, `axiosJsonpCallback({"error":1})`)
		}
	})

	b := &logintest.Browser{}
	env, srv := logintest.Env(mux, b)
	t.Cleanup(srv.Close)

	base := map[string]string{
		"dy_did":   "did1",
		"LTP0":     "ltp1",
		"acf_uid":  "12345",
		"acf_auth": "auth_old",
	}
	updated, err := douyuHTTPRefresh(context.Background(), env, base)
	if err != nil {
		t.Fatal(err)
	}
	if updated["acf_auth"] != "auth_new" || updated["LTP0"] != "ltp1" {
		t.Fatalf("unexpected refreshed cookies: %+v", updated)
	}
	for _, c := range b.Injected {
		if strings.EqualFold(c.Name, "LTP0") {
			t.Fatalf("LTP0 injected on refresh: %+v", c)
		}
	}

	for _, bad := range []string{"uid_mismatch", "no_set_cookie", "api_err"} {
		mode = bad
		if _, err := douyuHTTPRefresh(context.Background(), env, base); err == nil {
			t.Fatalf("expected error in mode %s", bad)
		}
	}

	skipped, err := douyuHTTPRefresh(context.Background(), env, map[string]string{"acf_auth": "manual", "dy_did": "did1"})
	if err != nil || skipped != nil {
		t.Fatalf("expected skip without LTP0, got %+v / %v", skipped, err)
	}
}
