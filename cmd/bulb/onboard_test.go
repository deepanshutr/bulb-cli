package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCLI_Onboard_AggregatesOutput(t *testing.T) {
	wiz := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"onboarded":[{"mac":"d8a011aaaa","name":"bulb-8"}]}`))
	}))
	defer wiz.Close()
	t.Setenv("BULB_DAEMONS_JSON", `{"wiz":"`+wiz.URL+`"}`)

	// stub the Wi-Fi scan so no nmcli is invoked
	origScan := scanOverride
	scanOverride = func() ([]string, error) { return []string{"wiz_d8a011aa"}, nil }
	defer func() { scanOverride = origScan }()

	out, err := runCLI(t, "onboard", "HomeWiFi", "secretpw")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "bulb-8") || !strings.Contains(out, `"wiz": 1`) {
		t.Fatalf("onboard output: %s", out)
	}
}

func TestCLI_Onboard_TimeoutFlag(t *testing.T) {
	var gotTimeout float64
	wiz := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = decodeJSON(r, &body)
		if v, ok := body["timeout_s"].(float64); ok {
			gotTimeout = v
		}
		_, _ = w.Write([]byte(`{"onboarded":[]}`))
	}))
	defer wiz.Close()
	t.Setenv("BULB_DAEMONS_JSON", `{"wiz":"`+wiz.URL+`"}`)
	origScan := scanOverride
	scanOverride = func() ([]string, error) { return []string{"wiz_aa"}, nil }
	defer func() { scanOverride = origScan }()

	if _, err := runCLI(t, "onboard", "Home", "pw", "--timeout", "90"); err != nil {
		t.Fatal(err)
	}
	if gotTimeout != 90 {
		t.Fatalf("timeout flag not propagated: %v", gotTimeout)
	}
}

func TestCLI_Migrate_RunsClaudeMCPCommands(t *testing.T) {
	var ran []string
	origRun := mcpRunner
	mcpRunner = func(name string, args ...string) error {
		ran = append(ran, name+" "+strings.Join(args, " "))
		return nil
	}
	defer func() { mcpRunner = origRun }()

	out, err := runCLI(t, "migrate")
	if err != nil {
		t.Fatal(err)
	}
	if len(ran) != 2 {
		t.Fatalf("expected 2 claude invocations, got %v", ran)
	}
	if !strings.Contains(ran[0], "mcp remove philips-wiz-bulb") {
		t.Fatalf("first command wrong: %s", ran[0])
	}
	if !strings.Contains(ran[1], "mcp add bulb") || !strings.Contains(ran[1], "-s user") {
		t.Fatalf("second command wrong: %s", ran[1])
	}
	if !strings.Contains(out, "restart") {
		t.Fatalf("migrate should remind about session restart: %s", out)
	}
}
