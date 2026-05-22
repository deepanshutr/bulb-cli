package multiplex

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestProtocolForSSID(t *testing.T) {
	cases := map[string]string{
		"wiz_d8a011":                "wiz",
		"yeelink-light-color3_miap": "yeelight",
		"ESP_9D4039":                "tuya",
		"MyHomeWiFi":                "",
	}
	for ssid, want := range cases {
		if got := protocolForSSID(ssid); got != want {
			t.Fatalf("protocolForSSID(%q) = %q, want %q", ssid, got, want)
		}
	}
}

func TestOnboard_RoutesBySSIDPattern(t *testing.T) {
	var wizBody, tuyaBody map[string]any
	wiz := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&wizBody)
		_, _ = w.Write([]byte(`{"onboarded":[{"mac":"d8a011aaaa","name":"bulb-8"}]}`))
	}))
	defer wiz.Close()
	tuya := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&tuyaBody)
		_, _ = w.Write([]byte(`{"onboarded":[{"mac":"d8a011bbbb","name":"plug-1"}]}`))
	}))
	defer tuya.Close()

	m := New(DaemonURLs{"wiz": wiz.URL, "tuya": tuya.URL})
	m.scanFn = func(context.Context) ([]string, error) {
		return []string{"wiz_d8a011aa", "ESP_9D4039", "HomeWiFi"}, nil
	}
	res, err := m.Onboard(context.Background(), "HomeWiFi", "pw", 60, OnboardOpts{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Onboarded) != 2 {
		t.Fatalf("expected 2 onboarded, got %+v", res.Onboarded)
	}
	if res.ByProtocol["wiz"] != 1 || res.ByProtocol["tuya"] != 1 {
		t.Fatalf("by_protocol: %+v", res.ByProtocol)
	}
	// the wiz daemon must have received the home SSID + password
	if wizBody["ssid"] != "HomeWiFi" || wizBody["password"] != "pw" {
		t.Fatalf("wiz onboard body: %+v", wizBody)
	}
	// amendment §A6.1: each daemon must receive the matched setup-mode AP
	// SSID as setup_ssid (yeelight-core needs it to pick which AP to join).
	if wizBody["setup_ssid"] != "wiz_d8a011aa" {
		t.Fatalf("wiz setup_ssid not forwarded: %+v", wizBody)
	}
	if tuyaBody["setup_ssid"] != "ESP_9D4039" {
		t.Fatalf("tuya setup_ssid not forwarded: %+v", tuyaBody)
	}
	// onboarded entries must carry the protocol the multiplexer routed to
	gotProto := map[string]bool{}
	for _, o := range res.Onboarded {
		gotProto[o.Protocol] = true
	}
	if !gotProto["wiz"] || !gotProto["tuya"] {
		t.Fatalf("onboarded entries missing protocol tag: %+v", res.Onboarded)
	}
}

func TestOnboard_SkipsUnreachableDaemon(t *testing.T) {
	wiz := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"onboarded":[{"mac":"d8a011aaaa","name":"b8"}]}`))
	}))
	defer wiz.Close()
	m := New(DaemonURLs{"wiz": wiz.URL, "yeelight": "http://127.0.0.1:1"})
	m.scanFn = func(context.Context) ([]string, error) {
		return []string{"wiz_aa", "yeelink-light-bb"}, nil
	}
	res, err := m.Onboard(context.Background(), "Home", "pw", 60, OnboardOpts{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Onboarded) != 1 {
		t.Fatalf("expected 1 onboarded (wiz), got %+v", res.Onboarded)
	}
	if len(res.Errors) != 1 || res.Errors[0].Daemon != "yeelight" {
		t.Fatalf("expected one yeelight error: %+v", res.Errors)
	}
}

func TestOnboard_ForceProtocol(t *testing.T) {
	var tuyaHit bool
	tuya := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		tuyaHit = true
		_, _ = w.Write([]byte(`{"onboarded":[{"mac":"d8a011cccc","name":"x"}]}`))
	}))
	defer tuya.Close()
	m := New(DaemonURLs{"tuya": tuya.URL})
	m.scanFn = func(context.Context) ([]string, error) {
		// SSID looks like a generic ESP device; ForceProtocol pins it to tuya.
		return []string{"ESP_unknown123"}, nil
	}
	res, err := m.Onboard(context.Background(), "Home", "pw", 60,
		OnboardOpts{ForceProtocol: "tuya"})
	if err != nil {
		t.Fatal(err)
	}
	if !tuyaHit || len(res.Onboarded) != 1 {
		t.Fatalf("force-protocol route failed: hit=%v res=%+v", tuyaHit, res)
	}
}

func TestOnboard_SkipProtocol(t *testing.T) {
	wizHit := false
	wiz := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		wizHit = true
		_, _ = w.Write([]byte(`{"onboarded":[]}`))
	}))
	defer wiz.Close()
	m := New(DaemonURLs{"wiz": wiz.URL})
	m.scanFn = func(context.Context) ([]string, error) {
		return []string{"wiz_aa"}, nil
	}
	res, err := m.Onboard(context.Background(), "Home", "pw", 60,
		OnboardOpts{SkipProtocol: "wiz"})
	if err != nil {
		t.Fatal(err)
	}
	if wizHit {
		t.Fatal("wiz daemon must not be called when SkipProtocol=wiz")
	}
	if len(res.Skipped) != 1 || res.Skipped[0].SSID != "wiz_aa" {
		t.Fatalf("expected wiz_aa skipped: %+v", res.Skipped)
	}
}

func TestOnboard_NoSetupSSIDs(t *testing.T) {
	m := New(DaemonURLs{"wiz": "http://127.0.0.1:1"})
	m.scanFn = func(context.Context) ([]string, error) {
		return []string{"HomeWiFi", "Neighbor5G"}, nil
	}
	res, err := m.Onboard(context.Background(), "Home", "pw", 60, OnboardOpts{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Onboarded) != 0 || len(res.Errors) != 0 {
		t.Fatalf("no setup SSIDs => empty result: %+v", res)
	}
}
