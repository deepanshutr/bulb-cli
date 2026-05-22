package multiplex

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDaemonClient_Op_On(t *testing.T) {
	var path, method string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, path = r.Method, r.URL.Path
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	c := newDaemonClient("wiz", srv.URL)
	if err := c.op(context.Background(), "abc", OpOn()); err != nil {
		t.Fatal(err)
	}
	if method != "POST" || path != "/bulb/abc/on" {
		t.Fatalf("got %s %s", method, path)
	}
}

func TestDaemonClient_Op_TempBody(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&got)
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	c := newDaemonClient("wiz", srv.URL)
	if err := c.op(context.Background(), "abc", OpTemp(4000)); err != nil {
		t.Fatal(err)
	}
	if got["kelvin"].(float64) != 4000 {
		t.Fatalf("kelvin: %v", got["kelvin"])
	}
}

func TestDaemonClient_List_TagsProtocol(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"bulbs":[{"mac":"abc","name":"x","ip":"10.0.0.1"}]}`))
	}))
	defer srv.Close()
	c := newDaemonClient("yeelight", srv.URL)
	bulbs, err := c.list(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(bulbs) != 1 || bulbs[0].Protocol != "yeelight" {
		t.Fatalf("protocol not backfilled: %+v", bulbs)
	}
}

func TestDaemonClient_List_KeepsDaemonProtocol(t *testing.T) {
	// If the daemon already sets protocol, the client must not clobber it.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"bulbs":[{"protocol":"wiz","mac":"abc","name":"x","ip":"1"}]}`))
	}))
	defer srv.Close()
	c := newDaemonClient("wiz", srv.URL)
	bulbs, _ := c.list(context.Background())
	if bulbs[0].Protocol != "wiz" {
		t.Fatalf("protocol: %q", bulbs[0].Protocol)
	}
}

func TestDaemonClient_Op_HTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(404)
		_, _ = w.Write([]byte(`{"detail":"no bulb"}`))
	}))
	defer srv.Close()
	c := newDaemonClient("wiz", srv.URL)
	err := c.op(context.Background(), "abc", OpOn())
	if err == nil {
		t.Fatal("expected error on 404")
	}
}

func TestDaemonClient_Health(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}))
	defer srv.Close()
	c := newDaemonClient("wiz", srv.URL)
	if err := c.health(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestDaemonClient_Rename(t *testing.T) {
	var path, method string
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, path = r.Method, r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&got)
		// the daemon echoes the updated bulb entry
		_, _ = w.Write([]byte(`{"mac":"abc","name":"bedroom","ip":"10.0.0.1"}`))
	}))
	defer srv.Close()
	c := newDaemonClient("wiz", srv.URL)
	bulb, err := c.rename(context.Background(), "abc", "bedroom")
	if err != nil {
		t.Fatal(err)
	}
	if method != "POST" || path != "/bulb/abc/name" {
		t.Fatalf("got %s %s", method, path)
	}
	if got["name"] != "bedroom" {
		t.Fatalf("name body not sent: %+v", got)
	}
	// protocol is backfilled from the client when the daemon omits it
	if bulb.Name != "bedroom" || bulb.Protocol != "wiz" {
		t.Fatalf("decoded bulb wrong: %+v", bulb)
	}
}

func TestDaemonClient_Rename_HTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(404)
		_, _ = w.Write([]byte(`{"detail":"no bulb"}`))
	}))
	defer srv.Close()
	c := newDaemonClient("wiz", srv.URL)
	if _, err := c.rename(context.Background(), "abc", "x"); err == nil {
		t.Fatal("expected error on 404")
	}
}

func TestDaemonClient_BroadcastOp(t *testing.T) {
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		_, _ = w.Write([]byte(`{"op":"on","total":2,"ok":2,"failed":0,"duration_ms":10,
		         "results":[{"mac":"a","ok":true,"duration_ms":5},
		                    {"mac":"b","ok":true,"duration_ms":5}]}`))
	}))
	defer srv.Close()
	c := newDaemonClient("wiz", srv.URL)
	res, err := c.broadcast(context.Background(), OpOn())
	if err != nil {
		t.Fatal(err)
	}
	if path != "/bulb/all/on" {
		t.Fatalf("broadcast path: %s", path)
	}
	if res.Total != 2 || res.OK != 2 || len(res.Results) != 2 {
		t.Fatalf("broadcast result: %+v", res)
	}
}

func TestDaemonClient_Onboard_ForwardsSetupSSID(t *testing.T) {
	var path string
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&got)
		_, _ = w.Write([]byte(`{"onboarded":[]}`))
	}))
	defer srv.Close()
	c := newDaemonClient("yeelight", srv.URL)
	if _, err := c.onboard(context.Background(), "HomeWiFi", "pw",
		"yeelink-light-color3_miap", 60); err != nil {
		t.Fatal(err)
	}
	if path != "/onboard" {
		t.Fatalf("onboard path: %s", path)
	}
	// amendment §A6.1: the matched setup-mode AP SSID must be forwarded so
	// yeelight-core knows which AP to join.
	if got["setup_ssid"] != "yeelink-light-color3_miap" {
		t.Fatalf("setup_ssid not forwarded: %+v", got)
	}
	if got["ssid"] != "HomeWiFi" || got["password"] != "pw" {
		t.Fatalf("home creds wrong: %+v", got)
	}
}

func TestDaemonClient_Onboard_OmitsEmptySetupSSID(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&got)
		_, _ = w.Write([]byte(`{"onboarded":[]}`))
	}))
	defer srv.Close()
	c := newDaemonClient("wiz", srv.URL)
	if _, err := c.onboard(context.Background(), "HomeWiFi", "pw", "", 60); err != nil {
		t.Fatal(err)
	}
	// setup_ssid is optional (json:",omitempty"); WiZ never sends it.
	if _, present := got["setup_ssid"]; present {
		t.Fatalf("setup_ssid must be omitted when empty: %+v", got)
	}
}
