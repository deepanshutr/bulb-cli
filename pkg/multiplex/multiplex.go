package multiplex

import (
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/deepanshutr/bulb-cli/pkg/multiplex/groups"
)

// Multiplexer fans bulb operations across the per-protocol -core daemons.
// It is the single pinned entrypoint for bulb-cli, bulb-mcp, and orchctl-v2.
type Multiplexer struct {
	clients map[string]*daemonClient // protocol -> client
	cache   *ownerCache
	groups  *groups.Store
	gOnce   sync.Once
}

// New builds a Multiplexer over the given protocol->URL map.
func New(urls DaemonURLs) *Multiplexer {
	clients := make(map[string]*daemonClient, len(urls))
	for proto, url := range urls {
		clients[proto] = newDaemonClient(proto, url)
	}
	return &Multiplexer{clients: clients, cache: newOwnerCache(time.Now)}
}

// protocolsSorted returns daemon protocol names in a stable order so merged
// output and tests are deterministic.
func (m *Multiplexer) protocolsSorted() []string {
	ps := make([]string, 0, len(m.clients))
	for p := range m.clients {
		ps = append(ps, p)
	}
	sort.Strings(ps)
	return ps
}

// isMAC reports whether s looks like a 12-hex-digit MAC (any separators ok).
func isMAC(s string) bool {
	n := normalizeMAC(s)
	if len(n) != 12 {
		return false
	}
	for _, c := range n {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

// isIPv4 reports whether s parses as an IPv4 address.
func isIPv4(s string) bool {
	ip := net.ParseIP(s)
	return ip != nil && ip.To4() != nil
}

// resolveOwner returns the daemon that owns target, probing all daemons in
// parallel on a cache miss and caching the winner for 60s. target must be a
// MAC, IPv4, or friendly name (NOT "", "_default", "all", or a group token).
func (m *Multiplexer) resolveOwner(ctx context.Context, target string) (*daemonClient, error) {
	if isMAC(target) {
		if owner, ok := m.cache.get(target); ok {
			if c := m.clients[owner]; c != nil {
				return c, nil
			}
		}
	}
	type hit struct {
		proto string
		err   error
	}
	results := make(chan hit, len(m.clients))
	for proto, c := range m.clients {
		go func(proto string, c *daemonClient) {
			_, err := c.state(ctx, target)
			results <- hit{proto: proto, err: err}
		}(proto, c)
	}
	var owner string
	for range m.clients {
		h := <-results
		if h.err == nil && owner == "" {
			owner = h.proto
		}
	}
	if owner == "" {
		return nil, fmt.Errorf("no bulb matches %q across any daemon", target)
	}
	if isMAC(target) {
		m.cache.put(target, owner)
	}
	return m.clients[owner], nil
}

// defaultClient returns the daemon for the configured default protocol.
func (m *Multiplexer) defaultClient() (*daemonClient, error) {
	proto := DefaultProtocol()
	c := m.clients[proto]
	if c == nil {
		return nil, fmt.Errorf("default protocol %q has no configured daemon", proto)
	}
	return c, nil
}

// State resolves target and returns its live state. An empty or "_default"
// target uses the default-protocol daemon's default bulb.
func (m *Multiplexer) State(ctx context.Context, target string) (map[string]any, error) {
	if target == "" || target == "_default" {
		c, err := m.defaultClient()
		if err != nil {
			return nil, err
		}
		return c.state(ctx, "_default")
	}
	c, err := m.resolveOwner(ctx, target)
	if err != nil {
		return nil, err
	}
	return c.state(ctx, target)
}

// Rename sets a bulb's registry friendly-name via the owning daemon's
// POST /bulb/{target}/name and returns the updated bulb entry (amendment
// §A6.4). It is a single-bulb operation, dispatched exactly like State: an
// empty or "_default" target uses the default-protocol daemon's default bulb;
// "all" and group tokens are NOT accepted (a rename is per-bulb by nature).
func (m *Multiplexer) Rename(ctx context.Context, target, newName string) (Bulb, error) {
	if target == "" || target == "_default" {
		c, err := m.defaultClient()
		if err != nil {
			return Bulb{}, err
		}
		return c.rename(ctx, "_default", newName)
	}
	c, err := m.resolveOwner(ctx, target)
	if err != nil {
		return Bulb{}, err
	}
	return c.rename(ctx, target, newName)
}

// isGroupToken reports whether target is a group/broadcast keyword the
// multiplexer expands itself rather than sending to a daemon.
func isGroupToken(target string) bool {
	return target == "all" || target == "home" ||
		strings.HasPrefix(target, "zone:") || strings.HasPrefix(target, "room:")
}

// classifyErr converts a daemon call error into a DaemonError. Status is 0 for
// transport-level failures (connection refused, timeout).
func classifyErr(daemon string, err error) DaemonError {
	return DaemonError{Daemon: daemon, Status: 0, Error: err.Error()}
}

// fanout runs fn against every daemon concurrently and collects results in
// stable protocol order. fn returns a per-daemon value and error.
func fanout[T any](m *Multiplexer, fn func(proto string, c *daemonClient) (T, error)) (map[string]T, []DaemonError) {
	type res struct {
		proto string
		val   T
		err   error
	}
	ch := make(chan res, len(m.clients))
	for proto, c := range m.clients {
		go func(proto string, c *daemonClient) {
			v, err := fn(proto, c)
			ch <- res{proto: proto, val: v, err: err}
		}(proto, c)
	}
	vals := map[string]T{}
	errMap := map[string]DaemonError{}
	for range m.clients {
		r := <-ch
		if r.err != nil {
			errMap[r.proto] = classifyErr(r.proto, r.err)
			continue
		}
		vals[r.proto] = r.val
	}
	var errs []DaemonError
	for _, p := range m.protocolsSorted() {
		if e, ok := errMap[p]; ok {
			errs = append(errs, e)
		}
	}
	return vals, errs
}

// List runs GET /bulbs across all daemons and merges into one flat slice. A
// down daemon is excluded and surfaced in Errors. Errors only if every daemon
// failed.
func (m *Multiplexer) List(ctx context.Context) (ListResult, error) {
	vals, errs := fanout(m, func(_ string, c *daemonClient) ([]Bulb, error) {
		return c.list(ctx)
	})
	var out ListResult
	out.Errors = errs
	for _, p := range m.protocolsSorted() {
		out.Bulbs = append(out.Bulbs, vals[p]...)
	}
	if len(vals) == 0 {
		return out, fmt.Errorf("all %d daemons failed", len(m.clients))
	}
	return out, nil
}

// Discover runs POST /discover across all daemons and rolls up the counts.
func (m *Multiplexer) Discover(ctx context.Context) (DiscoverResult, error) {
	vals, errs := fanout(m, func(_ string, c *daemonClient) (map[string]any, error) {
		return c.discover(ctx)
	})
	out := DiscoverResult{ByProtocol: map[string]int{}, Errors: errs}
	for _, p := range m.protocolsSorted() {
		v, ok := vals[p]
		if !ok {
			continue
		}
		d := asInt(v["discovered"])
		out.Discovered += d
		out.Total += asInt(v["total"])
		out.ByProtocol[p] = d
	}
	if len(vals) == 0 {
		return out, fmt.Errorf("all %d daemons failed", len(m.clients))
	}
	return out, nil
}

// Health runs GET /health across all daemons and reports reachability. It
// never errors — an unreachable daemon is reported with OK=false.
func (m *Multiplexer) Health(ctx context.Context) (HealthResult, error) {
	out := HealthResult{Daemons: map[string]DaemonHealth{}}
	vals, errs := fanout(m, func(_ string, c *daemonClient) (bool, error) {
		return true, c.health(ctx)
	})
	for p := range vals {
		out.Daemons[p] = DaemonHealth{OK: true, Status: 200}
	}
	for _, e := range errs {
		out.Daemons[e.Daemon] = DaemonHealth{OK: false, Status: e.Status, Error: e.Error}
	}
	return out, nil
}

// Scenes runs GET /scenes across all daemons; each protocol's catalog is kept
// separate because protocols have distinct scene sets (spec §2).
func (m *Multiplexer) Scenes(ctx context.Context) (ScenesResult, error) {
	vals, errs := fanout(m, func(_ string, c *daemonClient) ([]string, error) {
		return c.scenes(ctx)
	})
	out := ScenesResult{ByProtocol: map[string][]string{}, Errors: errs}
	for p, v := range vals {
		out.ByProtocol[p] = v
	}
	if len(vals) == 0 {
		return out, fmt.Errorf("all %d daemons failed", len(m.clients))
	}
	return out, nil
}

// Op dispatches an operation to target. target may be a MAC/IP/name,
// "", "_default", "all", or a group token ("home", "zone:X", "room:X").
// This is a stub implementation; the broadcast and group paths are completed
// in Tasks 8-10.
func (m *Multiplexer) Op(ctx context.Context, target string, op Op) (BroadcastResult, error) {
	_ = isGroupToken(target)
	_ = isIPv4("")
	return BroadcastResult{}, fmt.Errorf("Op: not yet implemented")
}

// Onboard triggers unified Wi-Fi onboarding across applicable daemons.
// This is a stub implementation; the full onboard path is completed in Task 11.
func (m *Multiplexer) Onboard(ctx context.Context, ssid, password string, timeoutS int, opts OnboardOpts) (OnboardResult, error) {
	return OnboardResult{}, fmt.Errorf("Onboard: not yet implemented")
}

// Groups returns the lazily-loaded group hierarchy handle. The store is loaded
// once on first access; a load failure yields the empty default store so
// callers never get a nil handle.
func (m *Multiplexer) Groups() *groups.Store {
	m.gOnce.Do(func() {
		s, err := groups.Load()
		if err != nil {
			fmt.Fprintf(stderr, "warning: groups.json load failed (%v); using empty hierarchy\n", err)
			s = &groups.Store{Home: "Home", Zones: []string{}, Rooms: map[string]groups.Room{}}
		}
		m.groups = s
	})
	return m.groups
}

// stderr is the sink for non-fatal multiplexer warnings; a package var so
// tests can redirect it.
var stderr io.Writer = os.Stderr

// asInt coerces a JSON-decoded number (float64) or int into an int.
func asInt(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	default:
		return 0
	}
}
