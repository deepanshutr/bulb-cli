package groups

import (
	"sort"
	"testing"
)

func sampleStore() *Store {
	return &Store{
		Home:  "deePC Home",
		Zones: []string{"upstairs", "downstairs"},
		Rooms: map[string]Room{
			"bedroom":     {Zone: "upstairs", Members: []string{"d8a0118dc5c3", "d8a011c07ad6"}},
			"study":       {Zone: "upstairs", Members: []string{"d8a011c09c4f"}},
			"living-room": {Zone: "downstairs", Members: []string{"d8a0118dc45a"}},
			"kitchen":     {Zone: "downstairs", Members: []string{}},
		},
	}
}

func TestResolve_Room(t *testing.T) {
	s := sampleStore()
	macs, isGroup, err := s.Resolve("room:bedroom")
	if err != nil {
		t.Fatal(err)
	}
	if !isGroup {
		t.Fatal("room: token must be a group")
	}
	if len(macs) != 2 {
		t.Fatalf("bedroom members: %+v", macs)
	}
}

func TestResolve_Zone(t *testing.T) {
	s := sampleStore()
	macs, _, err := s.Resolve("zone:upstairs")
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(macs)
	// bedroom (2) + study (1) = 3
	if len(macs) != 3 {
		t.Fatalf("upstairs members: %+v", macs)
	}
}

func TestResolve_Home(t *testing.T) {
	s := sampleStore()
	macs, _, err := s.Resolve("home")
	if err != nil {
		t.Fatal(err)
	}
	// bedroom 2 + study 1 + living-room 1 + kitchen 0 = 4
	if len(macs) != 4 {
		t.Fatalf("home members: %+v", macs)
	}
}

func TestResolve_EmptyRoom(t *testing.T) {
	s := sampleStore()
	macs, isGroup, err := s.Resolve("room:kitchen")
	if err != nil || !isGroup {
		t.Fatalf("empty room: err=%v isGroup=%v", err, isGroup)
	}
	if len(macs) != 0 {
		t.Fatalf("empty room must resolve to 0 MACs: %+v", macs)
	}
}

func TestResolve_UnknownRoom(t *testing.T) {
	s := sampleStore()
	if _, _, err := s.Resolve("room:ghost"); err == nil {
		t.Fatal("unknown room must error")
	}
}

func TestResolve_UnknownZone(t *testing.T) {
	s := sampleStore()
	if _, _, err := s.Resolve("zone:attic"); err == nil {
		t.Fatal("unknown zone must error")
	}
}

func TestResolve_NonGroupToken(t *testing.T) {
	s := sampleStore()
	// a bare MAC is not a group token: isGroup=false, no error, no MACs.
	macs, isGroup, err := s.Resolve("d8a0118dc5c3")
	if err != nil {
		t.Fatal(err)
	}
	if isGroup {
		t.Fatal("a bare MAC must not be treated as a group")
	}
	if macs != nil {
		t.Fatalf("non-group resolve should return nil MACs: %+v", macs)
	}
}
