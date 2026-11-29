// client 请求体自检(移植 src/example/youtube-clients.check.ts):VISIONOS 设备字段
// 与 visitorData 必须透传(缺失会静默变成「不可播」);cpn 生成基本形状。

package youtube

import (
	"strings"
	"testing"
)

func TestVisionosPlayerBody(t *testing.T) {
	body := visionosPlayerBody("TxeCpgGK9Ok", "VISITOR_DATA_X", "CPN1234567890")
	client, ok := body["context"].(map[string]any)["client"].(map[string]any)
	if !ok {
		t.Fatal("context.client 缺失")
	}
	checks := map[string]string{
		"clientName":    "VISIONOS",
		"clientVersion": visionosClientVersion,
		"deviceMake":    "Apple",
		"deviceModel":   "RealityDevice17,1",
		"osName":        "visionOS",
		"visitorData":   "VISITOR_DATA_X",
	}
	for key, want := range checks {
		if got, _ := client[key].(string); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
	if version, _ := client["osVersion"].(string); !strings.HasPrefix(version, "26.") {
		t.Errorf("osVersion = %q", version)
	}
	if body["videoId"] != "TxeCpgGK9Ok" || body["cpn"] != "CPN1234567890" {
		t.Errorf("videoId/cpn = %v/%v", body["videoId"], body["cpn"])
	}
	if body["contentCheckOk"] != true || body["racyCheckOk"] != true {
		t.Error("contentCheckOk / racyCheckOk 都应开启")
	}
}

func TestGenerateCpn(t *testing.T) {
	const chars = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_"
	cpn := generateCpn()
	if len(cpn) != 13 {
		t.Fatalf("cpn 长度 = %d", len(cpn))
	}
	for _, c := range cpn {
		if !strings.ContainsRune(chars, c) {
			t.Errorf("cpn 含非法字符 %q", c)
		}
	}
}

func TestInnertubeClientsAndResetVisitorData(t *testing.T) {
	for _, key := range []string{"VISIONOS", "ANDROID_VR", "WEB", "IOS"} {
		spec, ok := innertubeClients[key]
		if !ok {
			t.Fatalf("missing innertube client %q", key)
		}
		if spec.clientVersion == "" || spec.userAgent == "" || spec.endpoint == "" {
			t.Fatalf("incomplete spec for %q: %+v", key, spec)
		}
	}

	visitorState.mu.Lock()
	visitorState.value = "cached_visitor"
	visitorState.mu.Unlock()
	resetVisitorData()
	visitorState.mu.Lock()
	got := visitorState.value
	visitorState.mu.Unlock()
	if got != "" {
		t.Fatalf("visitorState.value = %q after resetVisitorData, want empty", got)
	}
}

func TestCheckPlayabilityClassification(t *testing.T) {
	strPtr := func(s string) *string { return &s }

	if err := checkPlayability(&playerResponse{
		PlayabilityStatus: &playabilityStatus{Status: strPtr("OK")},
	}, "vid1"); err != nil {
		t.Fatalf("OK status returned error: %v", err)
	}

	cases := []struct {
		name     string
		status   *playabilityStatus
		contains string
	}{
		{
			name:     "bot_potoken",
			status:   &playabilityStatus{Status: strPtr("LOGIN_REQUIRED"), Reason: strPtr("Sign in to confirm you're not a bot")},
			contains: "poToken",
		},
		{
			name:     "geo_restricted",
			status:   &playabilityStatus{Status: strPtr("UNPLAYABLE"), Reason: strPtr("This video is not available in your country")},
			contains: "地区受限",
		},
		{
			name:     "live_offline",
			status:   &playabilityStatus{Status: strPtr("LIVE_STREAM_OFFLINE"), Reason: strPtr("This live event has ended")},
			contains: "未开播或不可用",
		},
		{
			name: "login_members",
			status: &playabilityStatus{
				Status: strPtr("LOGIN_REQUIRED"),
				Reason: strPtr("LOGIN_REQUIRED"),
				ErrorScreen: map[string]any{
					"playerErrorMessageRenderer": map[string]any{
						"reason": map[string]any{"simpleText": "Join this channel to get access to members-only content"},
					},
				},
			},
			contains: "需要登录或权限受限",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := checkPlayability(&playerResponse{PlayabilityStatus: tc.status}, "vid1")
			if err == nil || !strings.Contains(err.Error(), tc.contains) {
				t.Fatalf("err = %v, want containing %q", err, tc.contains)
			}
		})
	}
}
