// Package groups implements the home/zone/room hierarchy for bulb group
// operations (amendment §A5). This package is loaded lazily by Multiplexer.Groups().
package groups

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// Room is one named room in the group hierarchy.
type Room struct {
	Zone    string   `json:"zone"`
	Members []string `json:"members"`
}

// Store is the root of the group hierarchy, persisted at
// ~/.config/bulb/groups.json (mode 0600).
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

// Load reads ~/.config/bulb/groups.json. A missing file returns the default
// empty store {Home:"Home", Zones:[], Rooms:{}}.
func Load() (*Store, error) {
	data, err := os.ReadFile(groupsPath())
	if os.IsNotExist(err) {
		return &Store{Home: "Home", Zones: []string{}, Rooms: map[string]Room{}}, nil
	}
	if err != nil {
		return nil, err
	}
	var s Store
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, err
	}
	if s.Rooms == nil {
		s.Rooms = map[string]Room{}
	}
	if s.Zones == nil {
		s.Zones = []string{}
	}
	return &s, nil
}

// Save persists the store to ~/.config/bulb/groups.json with mode 0600.
func (s *Store) Save() error {
	p := groupsPath()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, data, 0o600)
}

// Validate checks structural consistency. An unknown zone reference in a room
// is a hard error. A dangling MAC (not in known) warns to stderr but is kept.
func (s *Store) Validate(known map[string]bool) error {
	zoneSet := map[string]bool{}
	for _, z := range s.Zones {
		zoneSet[z] = true
	}
	for name, room := range s.Rooms {
		if !zoneSet[room.Zone] {
			return fmt.Errorf("room %q references unknown zone %q", name, room.Zone)
		}
		for _, mac := range room.Members {
			if !known[mac] {
				fmt.Fprintf(os.Stderr, "warning: groups: room %q member %q not found in any daemon\n", name, mac)
			}
		}
	}
	return nil
}

// Resolve expands a group token into a MAC slice.
// Returns (macs, true, nil) for a recognised group token.
// Returns (nil, false, nil) for an unrecognised token (caller treats as single-bulb).
func (s *Store) Resolve(token string) ([]string, bool, error) {
	switch {
	case token == "home":
		var out []string
		for _, room := range s.Rooms {
			out = append(out, room.Members...)
		}
		return out, true, nil
	case len(token) > 5 && token[:5] == "zone:":
		zone := token[5:]
		var out []string
		for _, room := range s.Rooms {
			if room.Zone == zone {
				out = append(out, room.Members...)
			}
		}
		return out, true, nil
	case len(token) > 5 && token[:5] == "room:":
		name := token[5:]
		room, ok := s.Rooms[name]
		if !ok {
			return nil, true, fmt.Errorf("room %q not found", name)
		}
		return room.Members, true, nil
	}
	return nil, false, nil
}

// AddZone adds a zone name if it does not already exist.
func (s *Store) AddZone(name string) error {
	for _, z := range s.Zones {
		if z == name {
			return fmt.Errorf("zone %q already exists", name)
		}
	}
	s.Zones = append(s.Zones, name)
	return nil
}

// RemoveZone removes a zone. It errors if any room references the zone.
func (s *Store) RemoveZone(name string) error {
	for rname, room := range s.Rooms {
		if room.Zone == name {
			return fmt.Errorf("zone %q is still referenced by room %q", name, rname)
		}
	}
	zones := make([]string, 0, len(s.Zones))
	for _, z := range s.Zones {
		if z != name {
			zones = append(zones, z)
		}
	}
	s.Zones = zones
	return nil
}

// AddRoom adds a room in the given zone. Zone must already exist.
func (s *Store) AddRoom(name, zone string) error {
	zoneSet := map[string]bool{}
	for _, z := range s.Zones {
		zoneSet[z] = true
	}
	if !zoneSet[zone] {
		return fmt.Errorf("zone %q does not exist", zone)
	}
	if s.Rooms == nil {
		s.Rooms = map[string]Room{}
	}
	if _, ok := s.Rooms[name]; ok {
		return fmt.Errorf("room %q already exists", name)
	}
	s.Rooms[name] = Room{Zone: zone, Members: []string{}}
	return nil
}

// RemoveRoom removes a room by name.
func (s *Store) RemoveRoom(name string) error {
	if _, ok := s.Rooms[name]; !ok {
		return fmt.Errorf("room %q not found", name)
	}
	delete(s.Rooms, name)
	return nil
}

// Assign sets the members of room to macs (replacing existing members).
func (s *Store) Assign(room string, macs []string) error {
	r, ok := s.Rooms[room]
	if !ok {
		return fmt.Errorf("room %q not found", room)
	}
	r.Members = macs
	s.Rooms[room] = r
	return nil
}

// Unassign removes macs from every room they appear in.
func (s *Store) Unassign(macs []string) error {
	rm := map[string]bool{}
	for _, m := range macs {
		rm[m] = true
	}
	for name, room := range s.Rooms {
		kept := room.Members[:0]
		for _, m := range room.Members {
			if !rm[m] {
				kept = append(kept, m)
			}
		}
		room.Members = kept
		s.Rooms[name] = room
	}
	return nil
}
