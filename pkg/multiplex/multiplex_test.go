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

// fakeDaemon spins up an httptest server that knows one bulb MAC. It serves
// GET /bulbs (registry — used by resolveOwner), GET /bulb/{mac} (live state),
// and POST /bulb/{mac}/{op}. Unknown MACs 404.
func fakeDaemon(t *testing.T, knownMAC string) (*httptest.Server, *int32) {
	t.Helper()
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		switch {
		case r.URL.Path == "/bulbs" && r.Method == "GET":
			_, _ = w.Write([]byte(`{"bulbs":[{"mac":"` + knownMAC + `"}]}`))
		case strings.HasPrefix(r.URL.Path, "/bulb/") && r.Method == "GET":
			target := strings.TrimPrefix(r.URL.Path, "/bulb/")
			if normalizeMAC(target) == normalizeMAC(knownMAC) {
				_, _ = w.Write([]byte(`{"mac":"` + knownMAC + `","state":true}`))
				return
			}
			w.WriteHeader(404)
			_, _ = w.Write([]byte(`{"detail":"not here"}`))
		case strings.HasPrefix(r.URL.Path, "/bulb/") && r.Method == "POST":
			target := strings.Split(strings.TrimPrefix(r.URL.Path, "/bulb/"), "/")[0]
			if normalizeMAC(target) == normalizeMAC(knownMAC) {
				_, _ = w.Write([]byte(`{}`))
				return
			}
			w.WriteHeader(404)
			_, _ = w.Write([]byte(`{"detail":"not here"}`))
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, &hits
}

func TestMultiplexer_State_ProbesAndResolves(t *testing.T) {
	wiz, _ := fakeDaemon(t, "d8a0118dc5c3")
	yee, _ := fakeDaemon(t, "aabbccddeeff")
	m := New(DaemonURLs{"wiz": wiz.URL, "yeelight": yee.URL})
	out, err := m.State(context.Background(), "d8a0118dc5c3")
	if err != nil {
		t.Fatal(err)
	}
	if out["mac"] != "d8a0118dc5c3" {
		t.Fatalf("resolved wrong bulb: %+v", out)
	}
}

func TestMultiplexer_State_CachesOwner(t *testing.T) {
	wiz, wizHits := fakeDaemon(t, "d8a0118dc5c3")
	yee, yeeHits := fakeDaemon(t, "aabbccddeeff")
	m := New(DaemonURLs{"wiz": wiz.URL, "yeelight": yee.URL})
	ctx := context.Background()
	if _, err := m.State(ctx, "d8a0118dc5c3"); err != nil {
		t.Fatal(err)
	}
	firstWiz, firstYee := atomic.LoadInt32(wizHits), atomic.LoadInt32(yeeHits)
	if _, err := m.State(ctx, "d8a0118dc5c3"); err != nil {
		t.Fatal(err)
	}
	// second call: wiz hit again (the actual state fetch), yeelight NOT
	// re-probed because the owner is cached.
	if atomic.LoadInt32(yeeHits) != firstYee {
		t.Fatalf("yeelight re-probed after cache: %d -> %d", firstYee, atomic.LoadInt32(yeeHits))
	}
	if atomic.LoadInt32(wizHits) <= firstWiz {
		t.Fatalf("wiz should be hit again for the state fetch")
	}
}

func TestMultiplexer_State_NotFoundAnywhere(t *testing.T) {
	wiz, _ := fakeDaemon(t, "d8a0118dc5c3")
	m := New(DaemonURLs{"wiz": wiz.URL})
	_, err := m.State(context.Background(), "ffffffffffff")
	if err == nil {
		t.Fatal("expected error when no daemon owns the MAC")
	}
	if !strings.Contains(err.Error(), "no bulb matches") {
		t.Fatalf("error wording: %v", err)
	}
}

func TestMultiplexer_State_Default(t *testing.T) {
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		_, _ = w.Write([]byte(`{"mac":"default-bulb"}`))
	}))
	t.Cleanup(srv.Close)
	t.Setenv("BULB_DEFAULT_PROTOCOL", "wiz")
	m := New(DaemonURLs{"wiz": srv.URL})
	out, err := m.State(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if path != "/bulb/_default" {
		t.Fatalf("default target path: %s", path)
	}
	if out["mac"] != "default-bulb" {
		t.Fatalf("got %+v", out)
	}
}

func TestMultiplexer_Rename_ResolvesAndPosts(t *testing.T) {
	var path, method string
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/bulbs" && r.Method == "GET" {
			_, _ = w.Write([]byte(`{"bulbs":[{"mac":"d8a0118dc5c3","name":"old","ip":"10.0.0.1"}]}`))
			return
		}
		if r.Method == "POST" {
			method, path = r.Method, r.URL.Path
			_ = json.NewDecoder(r.Body).Decode(&body)
		}
		_, _ = w.Write([]byte(`{"mac":"d8a0118dc5c3","name":"bedroom","ip":"10.0.0.1"}`))
	}))
	t.Cleanup(srv.Close)
	m := New(DaemonURLs{"wiz": srv.URL})
	bulb, err := m.Rename(context.Background(), "d8a0118dc5c3", "bedroom")
	if err != nil {
		t.Fatal(err)
	}
	if method != "POST" || path != "/bulb/d8a0118dc5c3/name" {
		t.Fatalf("rename dispatch: %s %s", method, path)
	}
	if body["name"] != "bedroom" {
		t.Fatalf("rename body: %+v", body)
	}
	if bulb.Name != "bedroom" || bulb.Protocol != "wiz" {
		t.Fatalf("renamed bulb: %+v", bulb)
	}
}

func TestMultiplexer_Rename_Default(t *testing.T) {
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			path = r.URL.Path
		}
		_, _ = w.Write([]byte(`{"mac":"default-bulb","name":"hall"}`))
	}))
	t.Cleanup(srv.Close)
	t.Setenv("BULB_DEFAULT_PROTOCOL", "wiz")
	m := New(DaemonURLs{"wiz": srv.URL})
	if _, err := m.Rename(context.Background(), "", "hall"); err != nil {
		t.Fatal(err)
	}
	if path != "/bulb/_default/name" {
		t.Fatalf("default rename path: %s", path)
	}
}

func TestMultiplexer_Rename_NotFoundAnywhere(t *testing.T) {
	wiz, _ := fakeDaemon(t, "d8a0118dc5c3")
	m := New(DaemonURLs{"wiz": wiz.URL})
	_, err := m.Rename(context.Background(), "ffffffffffff", "x")
	if err == nil {
		t.Fatal("expected error when no daemon owns the MAC")
	}
}

// TestMultiplexer_ResolveOwner_UsesListNotLiveProbe pins the behavior that
// owner resolution is registry-only (GET /bulbs), never a live per-bulb probe
// (GET /bulb/{mac}). The daemons' /bulb/{mac} handler does a UDP round-trip to
// the bulb and hangs ~9s when the bulb is offline; resolving via the listing
// keeps owner-lookup fast regardless of bulb power state.
func TestMultiplexer_ResolveOwner_UsesListNotLiveProbe(t *testing.T) {
	var liveProbes int32
	wiz := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/bulbs" && r.Method == "GET":
			_, _ = w.Write([]byte(
				`{"bulbs":[{"mac":"d8a0118dc5c3","ip":"192.168.1.13","name":"bulb-1"}]}`))
		case strings.HasPrefix(r.URL.Path, "/bulb/") && r.Method == "GET":
			atomic.AddInt32(&liveProbes, 1)
			w.WriteHeader(500)
			_, _ = w.Write([]byte(`{"detail":"bulb offline"}`))
		case strings.HasPrefix(r.URL.Path, "/bulb/") && r.Method == "POST":
			_, _ = w.Write([]byte(`{}`))
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(wiz.Close)
	yee := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/bulbs" && r.Method == "GET" {
			_, _ = w.Write([]byte(`{"bulbs":[]}`))
			return
		}
		w.WriteHeader(404)
	}))
	t.Cleanup(yee.Close)

	m := New(DaemonURLs{"wiz": wiz.URL, "yeelight": yee.URL})
	res, err := m.Op(context.Background(), "d8a0118dc5c3", OpOn())
	if err != nil {
		t.Fatalf("Op on a registered-but-offline bulb must resolve via /bulbs: %v", err)
	}
	if res.Total != 1 || res.OK != 1 {
		t.Fatalf("expected dispatch to succeed (resolve via listing + POST op): %+v", res)
	}
	if got := atomic.LoadInt32(&liveProbes); got != 0 {
		t.Fatalf("resolveOwner must not call GET /bulb/{mac}; got %d live probes", got)
	}
}

// TestMultiplexer_ResolveOwner_ByIPAndName covers the two non-MAC target forms
// the package's doc.go advertises: an IPv4 string or a friendly bulb name.
// Both must match a daemon by the entry in its /bulbs listing.
func TestMultiplexer_ResolveOwner_ByIPAndName(t *testing.T) {
	wiz := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/bulbs" && r.Method == "GET" {
			_, _ = w.Write([]byte(
				`{"bulbs":[{"mac":"d8a0118dc5c3","ip":"192.168.1.13","name":"kitchen"}]}`))
			return
		}
		if strings.HasPrefix(r.URL.Path, "/bulb/") && r.Method == "POST" {
			_, _ = w.Write([]byte(`{}`))
			return
		}
		w.WriteHeader(404)
	}))
	t.Cleanup(wiz.Close)
	m := New(DaemonURLs{"wiz": wiz.URL})
	for _, target := range []string{"192.168.1.13", "kitchen"} {
		res, err := m.Op(context.Background(), target, OpOn())
		if err != nil {
			t.Fatalf("resolve by %q: %v", target, err)
		}
		if res.Total != 1 || res.OK != 1 {
			t.Fatalf("resolve by %q expected OK=1: %+v", target, res)
		}
	}
}
