package groups

import (
	"fmt"
	"strings"
)

// Resolve expands a group token into its member MAC set.
//
//	"home"          -> every MAC in any room
//	"zone:<name>"   -> every MAC in any room whose zone is <name>
//	"room:<name>"   -> every MAC in rooms[<name>].members
//
// isGroup is true only for the three group forms above. For any other token
// (MAC, IPv4, friendly name, "all", "_default") isGroup is false, macs is nil,
// and err is nil — the caller routes those itself. An unknown room or zone name
// in a group token is an error.
func (s *Store) Resolve(token string) (macs []string, isGroup bool, err error) {
	switch {
	case token == "home":
		seen := map[string]bool{}
		for _, name := range sortedRoomNames(s) {
			for _, mac := range s.Rooms[name].Members {
				if !seen[normalizeMAC(mac)] {
					seen[normalizeMAC(mac)] = true
					macs = append(macs, mac)
				}
			}
		}
		return macs, true, nil

	case strings.HasPrefix(token, "zone:"):
		zone := strings.TrimPrefix(token, "zone:")
		if !s.zoneSet()[zone] {
			return nil, true, fmt.Errorf("unknown zone %q", zone)
		}
		seen := map[string]bool{}
		for _, name := range sortedRoomNames(s) {
			room := s.Rooms[name]
			if room.Zone != zone {
				continue
			}
			for _, mac := range room.Members {
				if !seen[normalizeMAC(mac)] {
					seen[normalizeMAC(mac)] = true
					macs = append(macs, mac)
				}
			}
		}
		return macs, true, nil

	case strings.HasPrefix(token, "room:"):
		name := strings.TrimPrefix(token, "room:")
		room, ok := s.Rooms[name]
		if !ok {
			return nil, true, fmt.Errorf("unknown room %q", name)
		}
		return append([]string{}, room.Members...), true, nil

	default:
		return nil, false, nil
	}
}
