package multiplex

import (
	"testing"
	"time"
)

func TestOwnerCache_PutGet(t *testing.T) {
	now := time.Unix(1000, 0)
	c := newOwnerCache(func() time.Time { return now })
	c.put("d8a0118dc5c3", "wiz")
	got, ok := c.get("d8a0118dc5c3")
	if !ok || got != "wiz" {
		t.Fatalf("get: %q %v", got, ok)
	}
}

func TestOwnerCache_Expiry(t *testing.T) {
	now := time.Unix(1000, 0)
	c := newOwnerCache(func() time.Time { return now })
	c.put("abc", "tuya")
	now = now.Add(59 * time.Second)
	if _, ok := c.get("abc"); !ok {
		t.Fatal("entry should still be live at 59s")
	}
	now = now.Add(2 * time.Second) // total 61s
	if _, ok := c.get("abc"); ok {
		t.Fatal("entry should have expired past 60s")
	}
}

func TestOwnerCache_MissUnknown(t *testing.T) {
	c := newOwnerCache(time.Now)
	if _, ok := c.get("never-cached"); ok {
		t.Fatal("unknown MAC should miss")
	}
}

func TestOwnerCache_NormalizesMAC(t *testing.T) {
	c := newOwnerCache(time.Now)
	c.put("D8:A0:11:8D:C5:C3", "wiz")
	// lookup with different case + no colons must hit the same entry
	got, ok := c.get("d8a0118dc5c3")
	if !ok || got != "wiz" {
		t.Fatalf("MAC normalization failed: %q %v", got, ok)
	}
}
