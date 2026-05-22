package multiplex

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// daemonClient is an HTTP client for one -core daemon. Unexported: the public
// surface is Multiplexer.
type daemonClient struct {
	protocol string
	baseURL  string
	http     *http.Client
}

// newDaemonClient builds a client for one protocol's daemon. The 20s timeout
// matches the deprecated single-protocol client.
func newDaemonClient(protocol, baseURL string) *daemonClient {
	return &daemonClient{
		protocol: protocol,
		baseURL:  baseURL,
		http:     &http.Client{Timeout: 20 * time.Second},
	}
}

// do issues one request and decodes a JSON body into out (if non-nil).
func (c *daemonClient) do(ctx context.Context, method, path string, body, out any) error {
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, rdr)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("%s-core %s %s: %w", c.protocol, method, path, err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return fmt.Errorf("%s-core %s %s: %d: %s",
			c.protocol, method, path, resp.StatusCode, string(data))
	}
	if out != nil {
		return json.Unmarshal(data, out)
	}
	return nil
}

// list fetches GET /bulbs and backfills protocol where the daemon omitted it.
func (c *daemonClient) list(ctx context.Context) ([]Bulb, error) {
	var r struct {
		Bulbs []Bulb `json:"bulbs"`
	}
	if err := c.do(ctx, "GET", "/bulbs", nil, &r); err != nil {
		return nil, err
	}
	for i := range r.Bulbs {
		if r.Bulbs[i].Protocol == "" {
			r.Bulbs[i].Protocol = c.protocol
		}
	}
	return r.Bulbs, nil
}

// state fetches GET /bulb/{target} (resolve + live state).
func (c *daemonClient) state(ctx context.Context, target string) (map[string]any, error) {
	var out map[string]any
	return out, c.do(ctx, "GET", "/bulb/"+target, nil, &out)
}

// op issues a single-bulb POST /bulb/{target}/{op}.
func (c *daemonClient) op(ctx context.Context, target string, o Op) error {
	return c.do(ctx, "POST", "/bulb/"+target+o.path(), o.body(), nil)
}

// rename issues POST /bulb/{target}/name with {"name": newName} and decodes the
// updated bulb entry the daemon returns. Protocol is backfilled where the
// daemon omits it (mirrors list).
func (c *daemonClient) rename(ctx context.Context, target, newName string) (Bulb, error) {
	var b Bulb
	err := c.do(ctx, "POST", "/bulb/"+target+"/name",
		map[string]any{"name": newName}, &b)
	if err != nil {
		return Bulb{}, err
	}
	if b.Protocol == "" {
		b.Protocol = c.protocol
	}
	return b, nil
}

// broadcast issues POST /bulb/all/{op} and decodes the A2 results envelope.
func (c *daemonClient) broadcast(ctx context.Context, o Op) (BroadcastResult, error) {
	var res BroadcastResult
	err := c.do(ctx, "POST", "/bulb/all"+o.path(), o.body(), &res)
	return res, err
}

// discover issues POST /discover and returns the raw daemon body.
func (c *daemonClient) discover(ctx context.Context) (map[string]any, error) {
	var out map[string]any
	return out, c.do(ctx, "POST", "/discover", map[string]any{"passive": false}, &out)
}

// health issues GET /health; a non-nil error means the daemon is unreachable
// or unhealthy.
func (c *daemonClient) health(ctx context.Context) error {
	return c.do(ctx, "GET", "/health", nil, nil)
}

// scenes fetches GET /scenes and returns this protocol's scene names.
func (c *daemonClient) scenes(ctx context.Context) ([]string, error) {
	var raw any
	if err := c.do(ctx, "GET", "/scenes", nil, &raw); err != nil {
		return nil, err
	}
	return coerceScenes(raw), nil
}

// onboardRequest is the POST /onboard request body (spec §1 + amendment
// §A6.1). SetupSSID is the bulb's own setup-mode AP SSID; yeelight-core
// requires it to pick which AP to join, WiZ/Tuya ignore it. It is optional in
// the schema, so it is omitted when empty.
type onboardRequest struct {
	SSID      string `json:"ssid"`
	Password  string `json:"password"`
	TimeoutS  int    `json:"timeout_s"`
	SetupSSID string `json:"setup_ssid,omitempty"`
}

// onboard issues POST /onboard for protocol-specific Wi-Fi onboarding.
// setupSSID is the matched setup-mode AP SSID; it is forwarded as setup_ssid so
// yeelight-core can deterministically target one bulb when several are in setup
// mode at once (amendment §A6.1). Pass "" when there is no setup AP to select.
func (c *daemonClient) onboard(ctx context.Context, ssid, password, setupSSID string, timeoutS int) (map[string]any, error) {
	var out map[string]any
	body := onboardRequest{
		SSID:      ssid,
		Password:  password,
		TimeoutS:  timeoutS,
		SetupSSID: setupSSID,
	}
	return out, c.do(ctx, "POST", "/onboard", body, &out)
}

// coerceScenes flattens a /scenes body — which a daemon may return as a bare
// array or as {"scenes":[...]} — into a flat []string.
func coerceScenes(raw any) []string {
	var arr []any
	switch v := raw.(type) {
	case []any:
		arr = v
	case map[string]any:
		if s, ok := v["scenes"].([]any); ok {
			arr = s
		}
	}
	out := make([]string, 0, len(arr))
	for _, e := range arr {
		switch s := e.(type) {
		case string:
			out = append(out, s)
		case map[string]any:
			if name, ok := s["name"].(string); ok {
				out = append(out, name)
			}
		}
	}
	return out
}
