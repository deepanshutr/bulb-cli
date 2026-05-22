package multiplex

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadDaemonURLs_Defaults(t *testing.T) {
	t.Setenv("BULB_DAEMONS_JSON", "")
	t.Setenv("WIZ_URL", "")
	t.Setenv("YEELIGHT_URL", "")
	t.Setenv("TUYA_URL", "")
	t.Setenv("HOME", t.TempDir()) // no daemons.json present
	u := LoadDaemonURLs()
	if u["wiz"] != "http://127.0.0.1:8766" {
		t.Fatalf("wiz default: %q", u["wiz"])
	}
	if u["yeelight"] != "http://127.0.0.1:8767" {
		t.Fatalf("yeelight default: %q", u["yeelight"])
	}
	if u["tuya"] != "http://127.0.0.1:8768" {
		t.Fatalf("tuya default: %q", u["tuya"])
	}
}

func TestLoadDaemonURLs_FileOverride(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("BULB_DAEMONS_JSON", "")
	t.Setenv("WIZ_URL", "")
	t.Setenv("YEELIGHT_URL", "")
	t.Setenv("TUYA_URL", "")
	dir := filepath.Join(home, ".config", "bulb")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := `{"wiz":"http://10.0.0.1:9000","yeelight":"http://10.0.0.2:9001","tuya":"http://10.0.0.3:9002"}`
	if err := os.WriteFile(filepath.Join(dir, "daemons.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	u := LoadDaemonURLs()
	if u["wiz"] != "http://10.0.0.1:9000" {
		t.Fatalf("file override wiz: %q", u["wiz"])
	}
}

func TestLoadDaemonURLs_EnvJSONBeatsFile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := filepath.Join(home, ".config", "bulb")
	_ = os.MkdirAll(dir, 0o755)
	_ = os.WriteFile(filepath.Join(dir, "daemons.json"),
		[]byte(`{"wiz":"http://file:1"}`), 0o644)
	t.Setenv("BULB_DAEMONS_JSON", `{"wiz":"http://env:2","tuya":"http://env:3"}`)
	t.Setenv("WIZ_URL", "")
	t.Setenv("YEELIGHT_URL", "")
	t.Setenv("TUYA_URL", "")
	u := LoadDaemonURLs()
	if u["wiz"] != "http://env:2" {
		t.Fatalf("env JSON should beat file: %q", u["wiz"])
	}
	// yeelight not in env JSON or file -> falls back to default
	if u["yeelight"] != "http://127.0.0.1:8767" {
		t.Fatalf("yeelight default after env JSON: %q", u["yeelight"])
	}
}

func TestLoadDaemonURLs_PerProtocolEnvWins(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("BULB_DAEMONS_JSON", `{"wiz":"http://envjson:1"}`)
	t.Setenv("WIZ_URL", "http://perproto:9")
	t.Setenv("YEELIGHT_URL", "")
	t.Setenv("TUYA_URL", "")
	u := LoadDaemonURLs()
	if u["wiz"] != "http://perproto:9" {
		t.Fatalf("per-protocol env should win: %q", u["wiz"])
	}
}

func TestDefaultProtocol(t *testing.T) {
	t.Setenv("BULB_DEFAULT_PROTOCOL", "")
	if DefaultProtocol() != "wiz" {
		t.Fatalf("default protocol: %q", DefaultProtocol())
	}
	t.Setenv("BULB_DEFAULT_PROTOCOL", "yeelight")
	if DefaultProtocol() != "yeelight" {
		t.Fatalf("override default protocol: %q", DefaultProtocol())
	}
}
