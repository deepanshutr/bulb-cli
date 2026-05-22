package multiplex

import (
	"strings"
	"sync"
	"time"
)

// ownerTTL is how long a resolved MAC->daemon mapping stays valid (spec §2).
const ownerTTL = 60 * time.Second

// ownerEntry is a cached daemon ownership with its expiry.
type ownerEntry struct {
	daemon  string
	expires time.Time
}

// ownerCache maps a normalized MAC to its owning daemon for ownerTTL. It is
// safe for concurrent use.
type ownerCache struct {
	mu  sync.Mutex
	m   map[string]ownerEntry
	now func() time.Time
}

// newOwnerCache builds a cache; now is injectable so tests control time.
func newOwnerCache(now func() time.Time) *ownerCache {
	if now == nil {
		now = time.Now
	}
	return &ownerCache{m: map[string]ownerEntry{}, now: now}
}

// normalizeMAC lowercases a MAC and strips ':' / '-' separators so lookups
// match regardless of input formatting.
func normalizeMAC(mac string) string {
	r := strings.ToLower(mac)
	r = strings.ReplaceAll(r, ":", "")
	r = strings.ReplaceAll(r, "-", "")
	return r
}

// put records that daemon owns mac, expiring ownerTTL from now.
func (c *ownerCache) put(mac, daemon string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.m[normalizeMAC(mac)] = ownerEntry{daemon: daemon, expires: c.now().Add(ownerTTL)}
}

// get returns the owning daemon for mac if a non-expired entry exists.
func (c *ownerCache) get(mac string) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.m[normalizeMAC(mac)]
	if !ok {
		return "", false
	}
	if !c.now().Before(e.expires) {
		delete(c.m, normalizeMAC(mac))
		return "", false
	}
	return e.daemon, true
}
