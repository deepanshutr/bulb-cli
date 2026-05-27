package multiplex

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// broadcastDaemon answers /bulb/all/{op} with a fixed result, /bulbs with the
// registry of macs, and /bulb/{mac}/{op} with success for MACs in its set.
func broadcastDaemon(t *testing.T, proto string, allResult string, macs ...string) *httptest.Server {
	t.Helper()
	set := map[string]bool{}
	for _, m := range macs {
		set[normalizeMAC(m)] = true
	}
	bulbsBody := `{"bulbs":[`
	for i, m := range macs {
		if i > 0 {
			bulbsBody += ","
		}
		bulbsBody += `{"mac":"` + m + `"}`
	}
	bulbsBody += `]}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/bulbs" && r.Method == "GET":
			_, _ = w.Write([]byte(bulbsBody))
		case strings.HasPrefix(r.URL.Path, "/bulb/all/"):
			_, _ = w.Write([]byte(allResult))
		case strings.HasPrefix(r.URL.Path, "/bulb/") && r.Method == "GET":
			tgt := strings.TrimPrefix(r.URL.Path, "/bulb/")
			if set[normalizeMAC(tgt)] {
				_, _ = w.Write([]byte(`{"mac":"` + tgt + `"}`))
				return
			}
			w.WriteHeader(404)
		case strings.HasPrefix(r.URL.Path, "/bulb/") && r.Method == "POST":
			tgt := strings.Split(strings.TrimPrefix(r.URL.Path, "/bulb/"), "/")[0]
			if set[normalizeMAC(tgt)] {
				_, _ = w.Write([]byte(`{}`))
				return
			}
			w.WriteHeader(404)
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestMultiplexer_Op_AllBroadcast(t *testing.T) {
	wizAll := `{"op":"on","total":2,"ok":2,"failed":0,"duration_ms":40,
	  "results":[{"mac":"w1","ok":true,"duration_ms":10},
	             {"mac":"w2","ok":true,"duration_ms":12}]}`
	yeeAll := `{"op":"on","total":1,"ok":0,"failed":1,"duration_ms":1500,
	  "results":[{"mac":"y1","ok":false,"error":"udp_timeout","duration_ms":1500}]}`
	wiz := broadcastDaemon(t, "wiz", wizAll)
	yee := broadcastDaemon(t, "yeelight", yeeAll)
	m := New(DaemonURLs{"wiz": wiz.URL, "yeelight": yee.URL})
	res, err := m.Op(context.Background(), "all", OpOn())
	if err != nil {
		t.Fatal(err)
	}
	if res.Total != 3 || res.OK != 2 || res.Failed != 1 {
		t.Fatalf("merged totals: %+v", res)
	}
	if res.ByProtocol["wiz"].OK != 2 || res.ByProtocol["yeelight"].Failed != 1 {
		t.Fatalf("by_protocol: %+v", res.ByProtocol)
	}
	if len(res.Results) != 3 {
		t.Fatalf("flat results: %d", len(res.Results))
	}
	// every flat result must carry its protocol
	for _, r := range res.Results {
		if r.Protocol == "" {
			t.Fatalf("result missing protocol: %+v", r)
		}
	}
	if res.Group != "" {
		t.Fatalf("all broadcast must not set group echo: %q", res.Group)
	}
}

func TestMultiplexer_Op_AllBroadcast_DaemonDown(t *testing.T) {
	wizAll := `{"op":"on","total":1,"ok":1,"failed":0,"duration_ms":10,
	  "results":[{"mac":"w1","ok":true,"duration_ms":10}]}`
	wiz := broadcastDaemon(t, "wiz", wizAll)
	m := New(DaemonURLs{"wiz": wiz.URL, "tuya": "http://127.0.0.1:1"})
	res, err := m.Op(context.Background(), "all", OpOn())
	if err != nil {
		t.Fatalf("partial success must not error: %v", err)
	}
	if res.OK != 1 {
		t.Fatalf("surviving daemon result: %+v", res)
	}
	if len(res.Errors) != 1 || res.Errors[0].Daemon != "tuya" {
		t.Fatalf("daemon-down error: %+v", res.Errors)
	}
}

func TestMultiplexer_Op_SingleMAC(t *testing.T) {
	var hits int32
	wiz := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		if r.URL.Path == "/bulbs" && r.Method == "GET" {
			_, _ = w.Write([]byte(`{"bulbs":[{"mac":"d8a0118dc5c3"}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"mac":"d8a0118dc5c3"}`))
	}))
	defer wiz.Close()
	m := New(DaemonURLs{"wiz": wiz.URL})
	res, err := m.Op(context.Background(), "d8a0118dc5c3", OpTemp(4000))
	if err != nil {
		t.Fatal(err)
	}
	if res.Total != 1 || res.OK != 1 {
		t.Fatalf("single-MAC op result: %+v", res)
	}
}

func TestMultiplexer_Op_Group(t *testing.T) {
	// two WiZ bulbs in room:bedroom, dispatched per-MAC.
	wiz := broadcastDaemon(t, "wiz", `{}`, "d8a0118dc5c3", "d8a011c07ad6")
	m := New(DaemonURLs{"wiz": wiz.URL})
	// inject a group store directly
	st := m.Groups()
	_ = st.AddZone("upstairs")
	_ = st.AddRoom("bedroom", "upstairs")
	_ = st.Assign("bedroom", []string{"d8a0118dc5c3", "d8a011c07ad6"})
	res, err := m.Op(context.Background(), "room:bedroom", OpOn())
	if err != nil {
		t.Fatal(err)
	}
	if res.Group != "room:bedroom" {
		t.Fatalf("group echo missing: %q", res.Group)
	}
	if res.Total != 2 || res.OK != 2 {
		t.Fatalf("group op totals: %+v", res)
	}
	if res.ByProtocol["wiz"].OK != 2 {
		t.Fatalf("group by_protocol: %+v", res.ByProtocol)
	}
}

func TestMultiplexer_Op_EmptyGroup(t *testing.T) {
	wiz := broadcastDaemon(t, "wiz", `{}`)
	m := New(DaemonURLs{"wiz": wiz.URL})
	st := m.Groups()
	_ = st.AddZone("z")
	_ = st.AddRoom("kitchen", "z") // no members
	res, err := m.Op(context.Background(), "room:kitchen", OpOn())
	if err != nil {
		t.Fatal(err)
	}
	if res.Total != 0 || res.OK != 0 || res.Failed != 0 {
		t.Fatalf("empty group must be {0,0,0}: %+v", res)
	}
	if res.Group != "room:kitchen" {
		t.Fatalf("empty group echo: %q", res.Group)
	}
}

func TestMultiplexer_Op_DefaultTarget(t *testing.T) {
	var path string
	wiz := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		_, _ = w.Write([]byte(`{}`))
	}))
	defer wiz.Close()
	t.Setenv("BULB_DEFAULT_PROTOCOL", "wiz")
	m := New(DaemonURLs{"wiz": wiz.URL})
	res, err := m.Op(context.Background(), "", OpOff())
	if err != nil {
		t.Fatal(err)
	}
	if path != "/bulb/_default/off" {
		t.Fatalf("default op path: %s", path)
	}
	if res.Total != 1 || res.OK != 1 {
		t.Fatalf("default op result: %+v", res)
	}
}

func TestMultiplexer_Op_DecodeBroadcastBody(t *testing.T) {
	// guard: the daemon all-result body is faithfully decoded.
	body := `{"op":"temp","total":1,"ok":1,"failed":0,"duration_ms":7,
	  "results":[{"mac":"w1","ok":true,"duration_ms":7}]}`
	var got BroadcastResult
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatal(err)
	}
	if got.Op != "temp" || got.Results[0].Mac != "w1" {
		t.Fatalf("decode: %+v", got)
	}
}
