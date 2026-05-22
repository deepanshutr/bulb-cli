// Package groups implements the home/zone/room hierarchy from the bulb-stack
// amendment A5. Membership is keyed by MAC and stored at
// ~/.config/bulb/groups.json (mode 0600). It is part of the pinned public API
// of pkg/multiplex.
package groups

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Room is one room: the zone it belongs to and its MAC-keyed members.
type Room struct {
	Zone    string   `json:"zone"`
	Members []string `json:"members"`
}

// Store is the full hierarchy: one home, a flat list of zones, and a map of
// rooms. A bulb is in 0..1 rooms; a room is in exactly 1 zone.
type Store struct {
	Home  string          `json:"home"`
	Zones []string        `json:"zones"`
	Rooms map[string]Room `json:"rooms"`
}

// groupsPath returns ~/.config/bulb/groups.json.
func groupsPath() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		home = os.Getenv("HOME")
	}
	return filepath.Join(home, ".config", "bulb", "groups.json")
}

// Load reads groups.json. A missing file yields the empty default
// {home:"Home", zones:[], rooms:{}} (written lazily on first mutation).
func Load() (*Store, error) {
	data, err := os.ReadFile(groupsPath())
	if os.IsNotExist(err) {
		return &Store{Home: "Home", Zones: []string{}, Rooms: map[string]Room{}}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read groups.json: %w", err)
	}
	var s Store
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("parse groups.json: %w", err)
	}
	if s.Zones == nil {
		s.Zones = []string{}
	}
	if s.Rooms == nil {
		s.Rooms = map[string]Room{}
	}
	if s.Home == "" {
		s.Home = "Home"
	}
	return &s, nil
}

// Save writes the store to groups.json with mode 0600, creating the parent
// directory if needed.
func (s *Store) Save() error {
	p := groupsPath()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return fmt.Errorf("mkdir config dir: %w", err)
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(p, data, 0o600); err != nil {
		return fmt.Errorf("write groups.json: %w", err)
	}
	return nil
}

// zoneSet returns the zones as a lookup set.
func (s *Store) zoneSet() map[string]bool {
	set := make(map[string]bool, len(s.Zones))
	for _, z := range s.Zones {
		set[z] = true
	}
	return set
}

// Validate checks hierarchy integrity. An unknown zone in any room is a hard
// error. A member MAC not present in known is reported to stderr but kept
// (lenient default per A5.1 — the bulb may simply be offline). known maps
// normalized MACs the daemons currently report.
func (s *Store) Validate(known map[string]bool) error {
	zones := s.zoneSet()
	for _, name := range sortedRoomNames(s) {
		room := s.Rooms[name]
		if !zones[room.Zone] {
			return fmt.Errorf("room %q references unknown zone %q", name, room.Zone)
		}
		for _, mac := range room.Members {
			if !known[normalizeMAC(mac)] {
				fmt.Fprintf(os.Stderr,
					"warning: room %q member %s is not reported by any daemon (kept)\n",
					name, mac)
			}
		}
	}
	return nil
}

// sortedRoomNames returns room names in deterministic order.
func sortedRoomNames(s *Store) []string {
	names := make([]string, 0, len(s.Rooms))
	for n := range s.Rooms {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// normalizeMAC lowercases and strips separators so MAC comparison is
// format-insensitive. Kept package-local to avoid a multiplex import cycle.
func normalizeMAC(mac string) string {
	r := strings.ToLower(mac)
	r = strings.ReplaceAll(r, ":", "")
	r = strings.ReplaceAll(r, "-", "")
	return r
}

// AddZone appends a new zone. It errors if the zone already exists.
func (s *Store) AddZone(name string) error {
	if s.zoneSet()[name] {
		return fmt.Errorf("zone %q already exists", name)
	}
	s.Zones = append(s.Zones, name)
	return nil
}

// RemoveZone deletes a zone. It refuses if any room still references it.
func (s *Store) RemoveZone(name string) error {
	if !s.zoneSet()[name] {
		return fmt.Errorf("zone %q does not exist", name)
	}
	for rn, room := range s.Rooms {
		if room.Zone == name {
			return fmt.Errorf("zone %q still has room %q; remove the room first", name, rn)
		}
	}
	out := s.Zones[:0]
	for _, z := range s.Zones {
		if z != name {
			out = append(out, z)
		}
	}
	s.Zones = out
	return nil
}

// AddRoom creates an empty room in an existing zone. It errors on a duplicate
// room name or an unknown zone.
func (s *Store) AddRoom(name, zone string) error {
	if _, exists := s.Rooms[name]; exists {
		return fmt.Errorf("room %q already exists", name)
	}
	if !s.zoneSet()[zone] {
		return fmt.Errorf("zone %q does not exist", zone)
	}
	s.Rooms[name] = Room{Zone: zone, Members: []string{}}
	return nil
}

// RemoveRoom deletes a room; its members become unassigned.
func (s *Store) RemoveRoom(name string) error {
	if _, exists := s.Rooms[name]; !exists {
		return fmt.Errorf("room %q does not exist", name)
	}
	delete(s.Rooms, name)
	return nil
}

// Assign adds MACs to a room, removing each from any prior room so the
// single-room-per-bulb invariant holds. MACs are stored normalized.
func (s *Store) Assign(room string, macs []string) error {
	target, exists := s.Rooms[room]
	if !exists {
		return fmt.Errorf("room %q does not exist", room)
	}
	for _, raw := range macs {
		mac := normalizeMAC(raw)
		// remove from any other room
		for rn, r := range s.Rooms {
			if rn == room {
				continue
			}
			r.Members = removeMAC(r.Members, mac)
			s.Rooms[rn] = r
		}
		if !containsMAC(target.Members, mac) {
			target.Members = append(target.Members, mac)
		}
	}
	s.Rooms[room] = target
	return nil
}

// Unassign removes MACs from whatever room they are in. Unfiled MACs are a
// silent no-op.
func (s *Store) Unassign(macs []string) error {
	norm := make(map[string]bool, len(macs))
	for _, m := range macs {
		norm[normalizeMAC(m)] = true
	}
	for rn, room := range s.Rooms {
		out := room.Members[:0]
		for _, mac := range room.Members {
			if !norm[normalizeMAC(mac)] {
				out = append(out, mac)
			}
		}
		room.Members = out
		s.Rooms[rn] = room
	}
	return nil
}

// containsMAC reports whether list holds mac (both already normalized).
func containsMAC(list []string, mac string) bool {
	for _, m := range list {
		if normalizeMAC(m) == mac {
			return true
		}
	}
	return false
}

// removeMAC returns list without mac.
func removeMAC(list []string, mac string) []string {
	out := list[:0]
	for _, m := range list {
		if normalizeMAC(m) != mac {
			out = append(out, m)
		}
	}
	return out
}
