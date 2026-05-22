package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLI_Zone_Add_And_GroupList(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("BULB_DAEMONS_JSON", `{"wiz":"http://127.0.0.1:1"}`)
	if _, err := runCLI(t, "zone", "add", "upstairs"); err != nil {
		t.Fatal(err)
	}
	out, err := runCLI(t, "group", "list")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "upstairs") {
		t.Fatalf("group list missing zone: %s", out)
	}
	// groups.json must exist with mode 0600
	fi, err := os.Stat(filepath.Join(home, ".config", "bulb", "groups.json"))
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Fatalf("groups.json mode = %o", fi.Mode().Perm())
	}
}

func TestCLI_Room_Add_RequiresZone(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("BULB_DAEMONS_JSON", `{"wiz":"http://127.0.0.1:1"}`)
	// room add before the zone exists must fail
	if _, err := runCLI(t, "room", "add", "bedroom", "--zone", "upstairs"); err == nil {
		t.Fatal("room add with unknown zone should error")
	}
	if _, err := runCLI(t, "zone", "add", "upstairs"); err != nil {
		t.Fatal(err)
	}
	if _, err := runCLI(t, "room", "add", "bedroom", "--zone", "upstairs"); err != nil {
		t.Fatal(err)
	}
}

func TestCLI_Room_Assign_ByMAC(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("BULB_DAEMONS_JSON", `{"wiz":"http://127.0.0.1:1"}`)
	_, _ = runCLI(t, "zone", "add", "upstairs")
	_, _ = runCLI(t, "room", "add", "bedroom", "--zone", "upstairs")
	if _, err := runCLI(t, "room", "assign", "bedroom", "d8a0118dc5c3"); err != nil {
		t.Fatal(err)
	}
	out, _ := runCLI(t, "group", "list")
	if !strings.Contains(out, "d8a0118dc5c3") {
		t.Fatalf("assigned MAC not in tree: %s", out)
	}
}

func TestCLI_Room_Assign_ByName_ResolvesViaList(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	// a live daemon so the friendly name "bedroom-lamp" resolves to a MAC
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"bulbs":[{"protocol":"wiz","mac":"d8a011c0a795",
		  "name":"bedroom-lamp","ip":"10.0.0.5"}]}`))
	}))
	defer srv.Close()
	t.Setenv("BULB_DAEMONS_JSON", `{"wiz":"`+srv.URL+`"}`)
	_, _ = runCLI(t, "zone", "add", "z")
	_, _ = runCLI(t, "room", "add", "r", "--zone", "z")
	if _, err := runCLI(t, "room", "assign", "r", "bedroom-lamp"); err != nil {
		t.Fatal(err)
	}
	out, _ := runCLI(t, "group", "list")
	if !strings.Contains(out, "d8a011c0a795") {
		t.Fatalf("friendly name not resolved to MAC: %s", out)
	}
}

func TestCLI_Zone_Rm_GuardsRooms(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("BULB_DAEMONS_JSON", `{"wiz":"http://127.0.0.1:1"}`)
	_, _ = runCLI(t, "zone", "add", "upstairs")
	_, _ = runCLI(t, "room", "add", "bedroom", "--zone", "upstairs")
	if _, err := runCLI(t, "zone", "rm", "upstairs"); err == nil {
		t.Fatal("zone rm with a room still in it must error")
	}
}

func TestCLI_Room_Unassign(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("BULB_DAEMONS_JSON", `{"wiz":"http://127.0.0.1:1"}`)
	_, _ = runCLI(t, "zone", "add", "z")
	_, _ = runCLI(t, "room", "add", "r", "--zone", "z")
	_, _ = runCLI(t, "room", "assign", "r", "d8a0118dc5c3")
	if _, err := runCLI(t, "room", "unassign", "d8a0118dc5c3"); err != nil {
		t.Fatal(err)
	}
	out, _ := runCLI(t, "group", "list")
	if strings.Contains(out, "d8a0118dc5c3") {
		t.Fatalf("MAC still assigned after unassign: %s", out)
	}
}
