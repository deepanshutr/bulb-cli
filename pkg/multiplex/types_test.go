package multiplex

import (
	"encoding/json"
	"testing"
)

func TestBroadcastResult_JSONShape(t *testing.T) {
	br := BroadcastResult{
		Op: "on", Total: 10, OK: 9, Failed: 1, DurationMS: 480,
		ByProtocol: map[string]ProtoRollup{
			"wiz": {Total: 7, OK: 7, Failed: 0},
		},
		Results: []BulbResult{
			{Mac: "d8a0118dc5c3", OK: true, DurationMS: 38, Protocol: "wiz"},
		},
		Errors: []DaemonError{{Daemon: "tuya", Status: 0, Error: "connection refused"}},
		Group:  "room:bedroom",
	}
	b, err := json.Marshal(br)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"op", "total", "ok", "failed", "duration_ms", "by_protocol", "results", "errors", "group"} {
		if _, present := m[k]; !present {
			t.Fatalf("missing JSON key %q in %s", k, b)
		}
	}
	bp := m["by_protocol"].(map[string]any)["wiz"].(map[string]any)
	if bp["total"].(float64) != 7 {
		t.Fatalf("by_protocol.wiz.total: %v", bp["total"])
	}
}

func TestBroadcastResult_GroupOmittedWhenEmpty(t *testing.T) {
	b, _ := json.Marshal(BroadcastResult{Op: "off"})
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	if _, present := m["group"]; present {
		t.Fatalf("group should be omitted when empty: %s", b)
	}
}

func TestListResult_JSONShape(t *testing.T) {
	lr := ListResult{
		Bulbs:  []Bulb{{Protocol: "wiz", MAC: "abc", Name: "bedroom", IP: "10.0.0.1"}},
		Errors: []DaemonError{{Daemon: "tuya", Status: 0, Error: "connection refused"}},
	}
	b, _ := json.Marshal(lr)
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	if _, ok := m["bulbs"]; !ok {
		t.Fatalf("missing bulbs key: %s", b)
	}
	if _, ok := m["errors"]; !ok {
		t.Fatalf("missing errors key: %s", b)
	}
	bulb := m["bulbs"].([]any)[0].(map[string]any)
	if bulb["protocol"] != "wiz" {
		t.Fatalf("bulb protocol: %v", bulb["protocol"])
	}
}

func TestBulb_UnmarshalKeepsExtra(t *testing.T) {
	raw := `{"protocol":"tuya","mac":"d8a011deadbeef","name":"lamp","ip":"10.0.0.9",
	         "key_missing":true,"music_mode":"on"}`
	var bulb Bulb
	if err := json.Unmarshal([]byte(raw), &bulb); err != nil {
		t.Fatal(err)
	}
	if !bulb.KeyMissing {
		t.Fatal("key_missing should decode to true")
	}
	if bulb.Extra["music_mode"] != "on" {
		t.Fatalf("protocol-specific extra lost: %+v", bulb.Extra)
	}
}
