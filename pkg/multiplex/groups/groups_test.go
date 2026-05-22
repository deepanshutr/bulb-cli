package groups

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoad_MissingFileDefaults(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	s, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if s.Home != "Home" || len(s.Zones) != 0 || len(s.Rooms) != 0 {
		t.Fatalf("missing-file default wrong: %+v", s)
	}
}

func TestSaveLoad_RoundTrip(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	s := &Store{
		Home:  "deePC Home",
		Zones: []string{"upstairs", "downstairs"},
		Rooms: map[string]Room{
			"bedroom": {Zone: "upstairs", Members: []string{"d8a0118dc5c3"}},
			"kitchen": {Zone: "downstairs", Members: []string{}},
		},
	}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	// mode must be 0600
	fi, err := os.Stat(filepath.Join(home, ".config", "bulb", "groups.json"))
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Fatalf("groups.json mode = %o, want 600", fi.Mode().Perm())
	}
	got, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if got.Home != "deePC Home" || len(got.Zones) != 2 {
		t.Fatalf("round-trip lost data: %+v", got)
	}
	if got.Rooms["bedroom"].Members[0] != "d8a0118dc5c3" {
		t.Fatalf("members lost: %+v", got.Rooms)
	}
}

func TestValidate_UnknownZoneIsError(t *testing.T) {
	s := &Store{
		Zones: []string{"upstairs"},
		Rooms: map[string]Room{
			"den": {Zone: "basement", Members: nil}, // basement not in zones
		},
	}
	if err := s.Validate(map[string]bool{}); err == nil {
		t.Fatal("unknown zone must be a hard error")
	}
}

func TestValidate_DanglingMACWarnsKeeps(t *testing.T) {
	s := &Store{
		Zones: []string{"upstairs"},
		Rooms: map[string]Room{
			"bedroom": {Zone: "upstairs", Members: []string{"deadbeef0000"}},
		},
	}
	// "deadbeef0000" is NOT in the known set -> warn, but no error, entry kept.
	err := s.Validate(map[string]bool{"d8a0118dc5c3": true})
	if err != nil {
		t.Fatalf("dangling MAC must not error (lenient default): %v", err)
	}
	if len(s.Rooms["bedroom"].Members) != 1 {
		t.Fatal("dangling MAC must be kept, not dropped")
	}
}

func TestValidate_KnownMACOK(t *testing.T) {
	s := &Store{
		Zones: []string{"z"},
		Rooms: map[string]Room{"r": {Zone: "z", Members: []string{"d8a0118dc5c3"}}},
	}
	if err := s.Validate(map[string]bool{"d8a0118dc5c3": true}); err != nil {
		t.Fatalf("known MAC should validate clean: %v", err)
	}
}
