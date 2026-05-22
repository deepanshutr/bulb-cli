// Command bulb is the unified multi-protocol smart-bulb CLI. It fronts the
// wiz-core / yeelight-core / tuya-core daemons via pkg/multiplex.
package main

import "os"

func main() {
	if err := newRoot().Execute(); err != nil {
		// cobra already printed the error to stderr.
		os.Exit(1)
	}
}
