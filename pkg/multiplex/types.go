package multiplex

import "encoding/json"

// Bulb is one bulb entry merged from any -core daemon's /bulbs response.
// Protocol-specific fields the multiplexer does not model land in Extra.
type Bulb struct {
	Protocol   string         `json:"protocol"`
	MAC        string         `json:"mac"`
	Name       string         `json:"name"`
	IP         string         `json:"ip"`
	RSSI       *int           `json:"rssi,omitempty"`
	Module     string         `json:"module,omitempty"`
	FwVer      string         `json:"fw_version,omitempty"`
	State      *bool          `json:"state,omitempty"`
	Dimming    *int           `json:"dimming,omitempty"`
	Temp       *int           `json:"temp,omitempty"`
	KeyMissing bool           `json:"key_missing,omitempty"`
	Extra      map[string]any `json:"-"`
}

// knownBulbFields are the JSON keys Bulb models explicitly; everything else in
// a /bulbs entry is preserved in Extra.
var knownBulbFields = map[string]bool{
	"protocol": true, "mac": true, "name": true, "ip": true, "rssi": true,
	"module": true, "fw_version": true, "state": true, "dimming": true,
	"temp": true, "key_missing": true,
}

// UnmarshalJSON decodes the modeled fields and stashes the rest in Extra so
// protocol-specific extras survive a list round-trip.
func (b *Bulb) UnmarshalJSON(data []byte) error {
	type alias Bulb
	var a alias
	if err := json.Unmarshal(data, &a); err != nil {
		return err
	}
	*b = Bulb(a)
	var all map[string]json.RawMessage
	if err := json.Unmarshal(data, &all); err != nil {
		return err
	}
	for k, v := range all {
		if knownBulbFields[k] {
			continue
		}
		if b.Extra == nil {
			b.Extra = map[string]any{}
		}
		var val any
		_ = json.Unmarshal(v, &val)
		b.Extra[k] = val
	}
	return nil
}

// DaemonError is a daemon-level failure surfaced in a partial-success envelope.
type DaemonError struct {
	Daemon string `json:"daemon"`
	Status int    `json:"status"`
	Error  string `json:"error"`
}

// ListResult is the merged output of parallel GET /bulbs.
type ListResult struct {
	Bulbs  []Bulb        `json:"bulbs"`
	Errors []DaemonError `json:"errors"`
}

// DiscoverResult is the merged output of parallel POST /discover.
type DiscoverResult struct {
	Discovered int            `json:"discovered"`
	Total      int            `json:"total"`
	ByProtocol map[string]int `json:"by_protocol"`
	Errors     []DaemonError  `json:"errors"`
}

// DaemonHealth is one daemon's liveness result.
type DaemonHealth struct {
	OK     bool   `json:"ok"`
	Status int    `json:"status"`
	Error  string `json:"error,omitempty"`
}

// HealthResult reports per-daemon reachability.
type HealthResult struct {
	Daemons map[string]DaemonHealth `json:"daemons"`
}

// ScenesResult holds each protocol's distinct scene catalog.
type ScenesResult struct {
	ByProtocol map[string][]string `json:"by_protocol"`
	Errors     []DaemonError       `json:"errors"`
}

// BulbResult is one bulb's outcome inside a broadcast/group operation.
type BulbResult struct {
	Mac        string `json:"mac"`
	OK         bool   `json:"ok"`
	Error      string `json:"error,omitempty"`
	DurationMS int64  `json:"duration_ms"`
	Protocol   string `json:"protocol,omitempty"`
}

// ProtoRollup is the per-protocol tally inside a broadcast result.
type ProtoRollup struct {
	Total  int `json:"total"`
	OK     int `json:"ok"`
	Failed int `json:"failed"`
}

// BroadcastResult is the unified envelope for `all` and group operations
// (amendment A2 + A5). Group is the echoed token for group ops, omitted for `all`.
type BroadcastResult struct {
	Op         string                 `json:"op"`
	Total      int                    `json:"total"`
	OK         int                    `json:"ok"`
	Failed     int                    `json:"failed"`
	DurationMS int64                  `json:"duration_ms"`
	ByProtocol map[string]ProtoRollup `json:"by_protocol"`
	Results    []BulbResult           `json:"results"`
	Errors     []DaemonError          `json:"errors"`
	Group      string                 `json:"group,omitempty"`
}

// Onboarded is one bulb that joined Wi-Fi during onboarding.
type Onboarded struct {
	MAC      string `json:"mac"`
	Protocol string `json:"protocol"`
	Name     string `json:"name"`
}

// OnboardSkip records an SSID that was detected but not attempted.
type OnboardSkip struct {
	SSID   string `json:"ssid"`
	Reason string `json:"reason"`
}

// OnboardResult is the merged output of unified `bulb onboard` (spec §3).
type OnboardResult struct {
	Onboarded  []Onboarded    `json:"onboarded"`
	ByProtocol map[string]int `json:"by_protocol"`
	Skipped    []OnboardSkip  `json:"skipped"`
	Errors     []DaemonError  `json:"errors"`
}
