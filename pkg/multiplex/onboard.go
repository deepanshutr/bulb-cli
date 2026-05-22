package multiplex

import (
	"context"
	"os/exec"
	"sort"
	"strings"
)

// protocolForSSID classifies a setup-mode Wi-Fi SSID into a protocol per spec
// §3. An SSID matching no pattern returns "" (not a bulb in setup mode).
func protocolForSSID(ssid string) string {
	low := strings.ToLower(ssid)
	switch {
	case strings.HasPrefix(low, "wiz_"):
		return "wiz"
	case strings.HasPrefix(low, "yeelink-"):
		return "yeelight"
	case strings.HasPrefix(low, "esp_"):
		return "tuya"
	default:
		return ""
	}
}

// scanWiFiSSIDs lists visible Wi-Fi SSIDs via nmcli. It is the production
// implementation behind Multiplexer.scanFn.
func scanWiFiSSIDs(ctx context.Context) ([]string, error) {
	cmd := exec.CommandContext(ctx, "nmcli", "-t", "-f", "SSID",
		"dev", "wifi", "list", "--rescan", "yes")
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	var ssids []string
	seen := map[string]bool{}
	for _, line := range strings.Split(string(out), "\n") {
		s := strings.TrimSpace(line)
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		ssids = append(ssids, s)
	}
	return ssids, nil
}

// onboardTarget pairs a detected setup SSID with the protocol to onboard it as.
type onboardTarget struct {
	ssid     string
	protocol string
}

// Onboard scans for setup-mode bulbs, routes each to the right -core daemon's
// POST /onboard, and aggregates per spec §3. ssid/password are the HOME
// network credentials the bulbs should join. opts.ForceProtocol pins every
// detected SSID to one protocol; opts.SkipProtocol excludes one.
func (m *Multiplexer) Onboard(ctx context.Context, ssid, password string,
	timeoutS int, opts OnboardOpts) (OnboardResult, error) {

	out := OnboardResult{ByProtocol: map[string]int{}}

	ssids, err := m.scanFn(ctx)
	if err != nil {
		return out, err
	}

	var targets []onboardTarget
	for _, s := range ssids {
		proto := protocolForSSID(s)
		if opts.ForceProtocol != "" {
			// Force mode: any non-home SSID is treated as the forced protocol.
			if s == ssid {
				continue
			}
			proto = opts.ForceProtocol
		}
		if proto == "" {
			continue // not a setup-mode bulb SSID
		}
		if opts.SkipProtocol != "" && proto == opts.SkipProtocol {
			out.Skipped = append(out.Skipped,
				OnboardSkip{SSID: s, Reason: "skipped by --skip-protocol " + proto})
			continue
		}
		if _, ok := m.clients[proto]; !ok {
			out.Skipped = append(out.Skipped,
				OnboardSkip{SSID: s, Reason: proto + "-core not configured"})
			continue
		}
		targets = append(targets, onboardTarget{ssid: s, protocol: proto})
	}

	type res struct {
		proto string
		ssid  string
		body  map[string]any
		err   error
	}
	ch := make(chan res, len(targets))
	for _, t := range targets {
		go func(t onboardTarget) {
			c := m.clients[t.protocol]
			// Forward the matched setup-mode AP SSID as setup_ssid
			// (amendment §A6.1): yeelight-core joins that exact AP, so
			// without it onboarding is non-deterministic when 2+
			// Yeelights are in setup mode at once. WiZ/Tuya ignore it.
			body, err := c.onboard(ctx, ssid, password, t.ssid, timeoutS)
			ch <- res{proto: t.protocol, ssid: t.ssid, body: body, err: err}
		}(t)
	}

	errByProto := map[string]DaemonError{}
	onboardedByProto := map[string][]Onboarded{}
	for range targets {
		r := <-ch
		if r.err != nil {
			errByProto[r.proto] = classifyErr(r.proto, r.err)
			continue
		}
		for _, o := range parseOnboarded(r.body, r.proto) {
			onboardedByProto[r.proto] = append(onboardedByProto[r.proto], o)
		}
	}

	for _, proto := range m.protocolsSorted() {
		for _, o := range onboardedByProto[proto] {
			out.Onboarded = append(out.Onboarded, o)
			out.ByProtocol[proto]++
		}
	}
	var errProtos []string
	for p := range errByProto {
		errProtos = append(errProtos, p)
	}
	sort.Strings(errProtos)
	for _, p := range errProtos {
		out.Errors = append(out.Errors, errByProto[p])
	}
	return out, nil
}

// parseOnboarded extracts the onboarded-bulb list from a daemon's /onboard
// response body, tagging each entry with the routed protocol.
func parseOnboarded(body map[string]any, proto string) []Onboarded {
	var out []Onboarded
	raw, ok := body["onboarded"].([]any)
	if !ok {
		return out
	}
	for _, e := range raw {
		entry, ok := e.(map[string]any)
		if !ok {
			continue
		}
		o := Onboarded{Protocol: proto}
		if v, ok := entry["mac"].(string); ok {
			o.MAC = v
		}
		if v, ok := entry["name"].(string); ok {
			o.Name = v
		}
		out = append(out, o)
	}
	return out
}
