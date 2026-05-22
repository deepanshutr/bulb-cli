package multiplex

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMultiplexer_List_MergesAndTagsProtocol(t *testing.T) {
	wiz := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"bulbs":[{"mac":"w1","name":"a","ip":"1"}]}`))
	}))
	defer wiz.Close()
	yee := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"bulbs":[{"mac":"y1","name":"b","ip":"2"}]}`))
	}))
	defer yee.Close()
	m := New(DaemonURLs{"wiz": wiz.URL, "yeelight": yee.URL})
	res, err := m.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Bulbs) != 2 {
		t.Fatalf("expected 2 merged bulbs, got %d", len(res.Bulbs))
	}
	protos := map[string]bool{}
	for _, b := range res.Bulbs {
		protos[b.Protocol] = true
	}
	if !protos["wiz"] || !protos["yeelight"] {
		t.Fatalf("protocol tags missing: %+v", res.Bulbs)
	}
}

func TestMultiplexer_List_PartialSuccess(t *testing.T) {
	wiz := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"bulbs":[{"mac":"w1","name":"a","ip":"1"}]}`))
	}))
	defer wiz.Close()
	// tuya daemon points at a dead URL.
	m := New(DaemonURLs{"wiz": wiz.URL, "tuya": "http://127.0.0.1:1"})
	res, err := m.List(context.Background())
	if err != nil {
		t.Fatalf("partial success must not error: %v", err)
	}
	if len(res.Bulbs) != 1 {
		t.Fatalf("expected 1 surviving bulb, got %d", len(res.Bulbs))
	}
	if len(res.Errors) != 1 || res.Errors[0].Daemon != "tuya" {
		t.Fatalf("expected one tuya error, got %+v", res.Errors)
	}
}

func TestMultiplexer_Discover_RollsUp(t *testing.T) {
	mk := func(disc, total int) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"discovered":` + itoa(disc) + `,"total":` + itoa(total) + `}`))
		}))
	}
	wiz := mk(2, 7)
	defer wiz.Close()
	yee := mk(1, 2)
	defer yee.Close()
	m := New(DaemonURLs{"wiz": wiz.URL, "yeelight": yee.URL})
	res, err := m.Discover(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if res.Discovered != 3 || res.Total != 9 {
		t.Fatalf("rollup: discovered=%d total=%d", res.Discovered, res.Total)
	}
	if res.ByProtocol["wiz"] != 2 || res.ByProtocol["yeelight"] != 1 {
		t.Fatalf("by_protocol: %+v", res.ByProtocol)
	}
}

func TestMultiplexer_Health_ReportsReachability(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}))
	defer up.Close()
	m := New(DaemonURLs{"wiz": up.URL, "tuya": "http://127.0.0.1:1"})
	res, err := m.Health(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !res.Daemons["wiz"].OK {
		t.Fatal("wiz should be healthy")
	}
	if res.Daemons["tuya"].OK {
		t.Fatal("tuya should be unreachable")
	}
}

func TestMultiplexer_Scenes_PerProtocol(t *testing.T) {
	wiz := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`["cozy","ocean"]`))
	}))
	defer wiz.Close()
	yee := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"scenes":["movie","night"]}`))
	}))
	defer yee.Close()
	m := New(DaemonURLs{"wiz": wiz.URL, "yeelight": yee.URL})
	res, err := m.Scenes(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.ByProtocol["wiz"]) != 2 || res.ByProtocol["wiz"][0] != "cozy" {
		t.Fatalf("wiz scenes: %+v", res.ByProtocol["wiz"])
	}
	if len(res.ByProtocol["yeelight"]) != 2 || res.ByProtocol["yeelight"][0] != "movie" {
		t.Fatalf("yeelight scenes: %+v", res.ByProtocol["yeelight"])
	}
}

func TestMultiplexer_List_AllDown(t *testing.T) {
	m := New(DaemonURLs{"wiz": "http://127.0.0.1:1", "tuya": "http://127.0.0.1:2"})
	_, err := m.List(context.Background())
	if err == nil {
		t.Fatal("expected error when every daemon is down")
	}
}

// itoa is a test-local int->string to keep the table tests terse.
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf []byte
	for n > 0 {
		buf = append([]byte{byte('0' + n%10)}, buf...)
		n /= 10
	}
	if neg {
		buf = append([]byte{'-'}, buf...)
	}
	return string(buf)
}
