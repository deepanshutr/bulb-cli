// Package multiplex fronts the per-protocol bulb -core daemons (wiz-core,
// yeelight-core, tuya-core) behind a single dispatch/aggregation layer.
//
// # Stability contract
//
// This package's exported surface is PINNED. It is imported by:
//   - bulb-cli/cmd/bulb        (the user-facing CLI)
//   - bulb-mcp/cmd/bulb-mcp    (the MCP stdio server)
//   - orchctl-v2/internal/bulb (the Telegram /bulb command path)
//
// Do not rename or change the signature of any exported identifier without
// updating all three consumers in lockstep. api_contract_test.go enforces the
// surface at compile time.
//
// # Responsibilities
//
//   - config.go     daemons.json + env-override loading (LoadDaemonURLs).
//   - types.go      wire-shaped result envelopes (ListResult, BroadcastResult, ...).
//   - client.go     one HTTP client per -core daemon.
//   - cache.go      a 60s TTL MAC -> daemon ownership cache.
//   - multiplex.go  Multiplexer: target dispatch, parallel aggregation.
//   - broadcast.go  `all` fan-out across daemons with by_protocol rollup.
//   - onboard.go    unified Wi-Fi onboarding (nmcli scan + SSID routing).
//   - groups/       the home/zone/room hierarchy (amendment A5).
//
// # Target resolution (Multiplexer.Op / Multiplexer.State / Multiplexer.Rename)
//
//	""/"_default"   -> default-protocol daemon's default bulb
//	"all"           -> every discovered bulb, via each daemon's /bulb/all/{op}
//	"home"          -> every bulb assigned to any room (groups)
//	"zone:<name>"   -> every bulb in any room in that zone (groups)
//	"room:<name>"   -> every bulb in that room (groups)
//	MAC/IPv4/name   -> single-bulb dispatch (probe + 60s cache)
//
// `all` is every bulb the daemons see; `home` is every bulb the operator has
// filed into a room. A freshly-discovered, unfiled bulb is in `all` but not
// `home` — intentional.
//
// State and Rename are single-bulb operations: they take a MAC/IPv4/name (or
// ""/"_default") and resolve to exactly one owning daemon — they do not accept
// "all" or group tokens. Rename sets the daemon registry friendly-name via
// POST /bulb/{target}/name (amendment §A6.4).
package multiplex

// Op is a declarative bulb operation. It is a value type (not a closure) so
// callers — including bulb-mcp and orchctl-v2 — can build, log, and compare
// operations without holding a function. Construct via the Op* helpers.
type Op struct {
	Kind    string // "on" | "off" | "brightness" | "temp" | "color" | "scene"
	Level   int    // brightness 10..100
	Kelvin  int    // temp 2200..6500
	R, G, B int    // color components 0..255
	Scene   string // scene name or id
}

// OpOn returns an Op that turns a bulb on.
func OpOn() Op { return Op{Kind: "on"} }

// OpOff returns an Op that turns a bulb off.
func OpOff() Op { return Op{Kind: "off"} }

// OpBrightness returns an Op that sets brightness (10..100).
func OpBrightness(level int) Op { return Op{Kind: "brightness", Level: level} }

// OpTemp returns an Op that sets color temperature in Kelvin (2200..6500).
func OpTemp(kelvin int) Op { return Op{Kind: "temp", Kelvin: kelvin} }

// OpColor returns an Op that sets an RGB color (each 0..255).
func OpColor(r, g, b int) Op { return Op{Kind: "color", R: r, G: g, B: b} }

// OpScene returns an Op that activates a built-in scene by name or id.
func OpScene(name string) Op { return Op{Kind: "scene", Scene: name} }

// path returns the daemon route suffix for this op, e.g. "/on" or "/brightness".
func (o Op) path() string { return "/" + o.Kind }

// body returns the JSON request body for this op, or nil for parameterless ops.
func (o Op) body() any {
	switch o.Kind {
	case "brightness":
		return map[string]any{"level": o.Level}
	case "temp":
		return map[string]any{"kelvin": o.Kelvin}
	case "color":
		return map[string]any{"r": o.R, "g": o.G, "b": o.B}
	case "scene":
		return map[string]any{"scene": o.Scene}
	default:
		return nil
	}
}

// OnboardOpts tunes unified onboarding. ForceProtocol pins every detected
// setup SSID to one protocol; SkipProtocol excludes a protocol. They are
// mutually exclusive — set at most one.
type OnboardOpts struct {
	ForceProtocol string
	SkipProtocol  string
}
