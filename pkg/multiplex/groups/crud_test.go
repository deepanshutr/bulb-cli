package groups

import "testing"

func newStore() *Store {
	return &Store{Home: "Home", Zones: []string{}, Rooms: map[string]Room{}}
}

func TestAddZone(t *testing.T) {
	s := newStore()
	if err := s.AddZone("upstairs"); err != nil {
		t.Fatal(err)
	}
	if len(s.Zones) != 1 || s.Zones[0] != "upstairs" {
		t.Fatalf("zones: %+v", s.Zones)
	}
	if err := s.AddZone("upstairs"); err == nil {
		t.Fatal("duplicate zone should error")
	}
}

func TestRemoveZone_GuardsReferencingRooms(t *testing.T) {
	s := newStore()
	_ = s.AddZone("upstairs")
	_ = s.AddRoom("bedroom", "upstairs")
	if err := s.RemoveZone("upstairs"); err == nil {
		t.Fatal("rm zone with a room still in it must error")
	}
	_ = s.RemoveRoom("bedroom")
	if err := s.RemoveZone("upstairs"); err != nil {
		t.Fatalf("rm now-empty zone should succeed: %v", err)
	}
}

func TestAddRoom_RequiresKnownZone(t *testing.T) {
	s := newStore()
	if err := s.AddRoom("den", "basement"); err == nil {
		t.Fatal("room in unknown zone must error")
	}
	_ = s.AddZone("basement")
	if err := s.AddRoom("den", "basement"); err != nil {
		t.Fatal(err)
	}
	if err := s.AddRoom("den", "basement"); err == nil {
		t.Fatal("duplicate room should error")
	}
}

func TestRemoveRoom(t *testing.T) {
	s := newStore()
	_ = s.AddZone("z")
	_ = s.AddRoom("r", "z")
	if err := s.RemoveRoom("r"); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Rooms["r"]; ok {
		t.Fatal("room not removed")
	}
	if err := s.RemoveRoom("ghost"); err == nil {
		t.Fatal("removing a missing room should error")
	}
}

func TestAssign_MovesBetweenRooms(t *testing.T) {
	s := newStore()
	_ = s.AddZone("z")
	_ = s.AddRoom("bedroom", "z")
	_ = s.AddRoom("study", "z")
	if err := s.Assign("bedroom", []string{"d8a0118dc5c3"}); err != nil {
		t.Fatal(err)
	}
	// re-assigning the same MAC to study must remove it from bedroom.
	if err := s.Assign("study", []string{"D8:A0:11:8D:C5:C3"}); err != nil {
		t.Fatal(err)
	}
	if len(s.Rooms["bedroom"].Members) != 0 {
		t.Fatalf("MAC should have left bedroom: %+v", s.Rooms["bedroom"])
	}
	if len(s.Rooms["study"].Members) != 1 {
		t.Fatalf("MAC should be in study: %+v", s.Rooms["study"])
	}
}

func TestAssign_UnknownRoomErrors(t *testing.T) {
	s := newStore()
	if err := s.Assign("nowhere", []string{"abc"}); err == nil {
		t.Fatal("assign to unknown room must error")
	}
}

func TestAssign_NoDuplicateWithinRoom(t *testing.T) {
	s := newStore()
	_ = s.AddZone("z")
	_ = s.AddRoom("r", "z")
	_ = s.Assign("r", []string{"d8a0118dc5c3"})
	_ = s.Assign("r", []string{"d8a0118dc5c3"})
	if len(s.Rooms["r"].Members) != 1 {
		t.Fatalf("MAC duplicated within room: %+v", s.Rooms["r"])
	}
}

func TestUnassign(t *testing.T) {
	s := newStore()
	_ = s.AddZone("z")
	_ = s.AddRoom("r", "z")
	_ = s.Assign("r", []string{"d8a0118dc5c3", "aabbccddeeff"})
	if err := s.Unassign([]string{"d8a0118dc5c3"}); err != nil {
		t.Fatal(err)
	}
	if len(s.Rooms["r"].Members) != 1 || s.Rooms["r"].Members[0] != "aabbccddeeff" {
		t.Fatalf("unassign wrong: %+v", s.Rooms["r"])
	}
	// unassigning a MAC that is in no room is a no-op, not an error.
	if err := s.Unassign([]string{"never"}); err != nil {
		t.Fatalf("unassign of unfiled MAC should be a no-op: %v", err)
	}
}
