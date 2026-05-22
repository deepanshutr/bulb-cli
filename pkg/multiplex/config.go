package multiplex

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// DaemonURLs maps a protocol name ("wiz"/"yeelight"/"tuya") to its -core
// daemon base URL.
type DaemonURLs map[string]string

// defaultURLs are used when daemons.json is absent and no env overrides apply.
func defaultURLs() DaemonURLs {
	return DaemonURLs{
		"wiz":      "http://127.0.0.1:8766",
		"yeelight": "http://127.0.0.1:8767",
		"tuya":     "http://127.0.0.1:8768",
	}
}

// configPath returns ~/.config/bulb/<name>.
func configPath(name string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		home = os.Getenv("HOME")
	}
	return filepath.Join(home, ".config", "bulb", name)
}

// LoadDaemonURLs resolves daemon URLs with this precedence (highest last):
// built-in defaults < ~/.config/bulb/daemons.json < BULB_DAEMONS_JSON env <
// per-protocol WIZ_URL / YEELIGHT_URL / TUYA_URL env.
func LoadDaemonURLs() DaemonURLs {
	urls := defaultURLs()

	if data, err := os.ReadFile(configPath("daemons.json")); err == nil {
		var fileURLs DaemonURLs
		if json.Unmarshal(data, &fileURLs) == nil {
			for k, v := range fileURLs {
				if v != "" {
					urls[k] = v
				}
			}
		}
	}

	if env := os.Getenv("BULB_DAEMONS_JSON"); env != "" {
		var envURLs DaemonURLs
		if json.Unmarshal([]byte(env), &envURLs) == nil {
			for k, v := range envURLs {
				if v != "" {
					urls[k] = v
				}
			}
		}
	}

	for proto, envName := range map[string]string{
		"wiz":      "WIZ_URL",
		"yeelight": "YEELIGHT_URL",
		"tuya":     "TUYA_URL",
	} {
		if v := os.Getenv(envName); v != "" {
			urls[proto] = v
		}
	}
	return urls
}

// DefaultProtocol returns the protocol whose default bulb answers an empty or
// "_default" target. Configurable via BULB_DEFAULT_PROTOCOL; defaults to "wiz".
func DefaultProtocol() string {
	if p := os.Getenv("BULB_DEFAULT_PROTOCOL"); p != "" {
		return p
	}
	return "wiz"
}

// osGetenv is os.Getenv behind a var so tests can stub env reads if needed.
var osGetenv = os.Getenv
