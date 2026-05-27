package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// runCLI executes the command tree with args, capturing stdout+stderr.
func runCLI(t *testing.T, args ...string) (string, error) {
	t.Helper()
	root := newRoot()
	var buf bytes.Buffer
	root.SetOut(&buf)
	root.SetErr(&buf)
	root.SetArgs(args)
	err := root.Execute()
	return buf.String(), err
}

func TestCLI_List(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"bulbs":[{"mac":"w1","name":"bedroom","ip":"10.0.0.1"}]}`))
	}))
	defer srv.Close()
	t.Setenv("BULB_DAEMONS_JSON", `{"wiz":"`+srv.URL+`"}`)
	out, err := runCLI(t, "list")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "bedroom") || !strings.Contains(out, `"protocol": "wiz"`) {
		t.Fatalf("list output: %s", out)
	}
}

func TestCLI_On_SingleTarget(t *testing.T) {
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/bulbs" && r.Method == "GET" {
			_, _ = w.Write([]byte(`{"bulbs":[{"mac":"d8a0118dc5c3"}]}`))
			return
		}
		path = r.URL.Path
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	t.Setenv("BULB_DAEMONS_JSON", `{"wiz":"`+srv.URL+`"}`)
	t.Setenv("BULB_DEFAULT_PROTOCOL", "wiz")
	if _, err := runCLI(t, "on", "d8a0118dc5c3"); err != nil {
		t.Fatal(err)
	}
	if path != "/bulb/d8a0118dc5c3/on" {
		t.Fatalf("on path: %s", path)
	}
}

func TestCLI_Temp_ParsesArg(t *testing.T) {
	var body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/bulbs" && r.Method == "GET" {
			_, _ = w.Write([]byte(`{"bulbs":[{"mac":"d8a0118dc5c3"}]}`))
			return
		}
		b := make([]byte, r.ContentLength)
		_, _ = r.Body.Read(b)
		body = string(b)
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	t.Setenv("BULB_DAEMONS_JSON", `{"wiz":"`+srv.URL+`"}`)
	t.Setenv("BULB_DEFAULT_PROTOCOL", "wiz")
	if _, err := runCLI(t, "temp", "4000", "d8a0118dc5c3"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body, "4000") {
		t.Fatalf("temp body: %s", body)
	}
}

func TestCLI_Name_RenamesAndPrints(t *testing.T) {
	var path, method string
	var body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/bulbs" && r.Method == "GET" {
			_, _ = w.Write([]byte(`{"bulbs":[{"mac":"d8a0118dc5c3","name":"old","ip":"10.0.0.1"}]}`))
			return
		}
		if r.Method == "POST" {
			method, path = r.Method, r.URL.Path
			b := make([]byte, r.ContentLength)
			_, _ = r.Body.Read(b)
			body = string(b)
		}
		// answer the POST rename with the updated bulb entry
		_, _ = w.Write([]byte(`{"mac":"d8a0118dc5c3","name":"bedroom","ip":"10.0.0.1"}`))
	}))
	defer srv.Close()
	t.Setenv("BULB_DAEMONS_JSON", `{"wiz":"`+srv.URL+`"}`)
	t.Setenv("BULB_DEFAULT_PROTOCOL", "wiz")
	out, err := runCLI(t, "name", "d8a0118dc5c3", "bedroom")
	if err != nil {
		t.Fatal(err)
	}
	if method != "POST" || path != "/bulb/d8a0118dc5c3/name" {
		t.Fatalf("rename dispatch: %s %s", method, path)
	}
	if !strings.Contains(body, `"name":"bedroom"`) {
		t.Fatalf("rename body: %s", body)
	}
	// the CLI prints the updated bulb entry
	if !strings.Contains(out, "bedroom") || !strings.Contains(out, `"protocol": "wiz"`) {
		t.Fatalf("name output: %s", out)
	}
}

func TestCLI_On_AllBroadcast(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/bulb/all/") {
			_, _ = w.Write([]byte(`{"op":"on","total":3,"ok":3,"failed":0,"duration_ms":20,
			  "results":[{"mac":"a","ok":true,"duration_ms":5},
			             {"mac":"b","ok":true,"duration_ms":6},
			             {"mac":"c","ok":true,"duration_ms":7}]}`))
			return
		}
		w.WriteHeader(404)
	}))
	defer srv.Close()
	t.Setenv("BULB_DAEMONS_JSON", `{"wiz":"`+srv.URL+`"}`)
	out, err := runCLI(t, "on", "all")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `"ok": 3`) {
		t.Fatalf("broadcast output: %s", out)
	}
}

func TestCLI_List_AllDaemonsDown_Exit1(t *testing.T) {
	t.Setenv("BULB_DAEMONS_JSON", `{"wiz":"http://127.0.0.1:1"}`)
	_, err := runCLI(t, "list")
	if err == nil {
		t.Fatal("all-daemons-down list must return a non-nil error (exit 1)")
	}
}

func TestCLI_Health(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}))
	defer srv.Close()
	t.Setenv("BULB_DAEMONS_JSON", `{"wiz":"`+srv.URL+`"}`)
	out, err := runCLI(t, "health")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "wiz") || !strings.Contains(out, "true") {
		t.Fatalf("health output: %s", out)
	}
}
