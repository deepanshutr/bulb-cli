package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/deepanshutr/bulb-cli/pkg/multiplex"
	"github.com/spf13/cobra"
)

// scanOverride, when non-nil, replaces the nmcli Wi-Fi scan. Tests set it so
// onboarding never shells out.
var scanOverride func() ([]string, error)

// mcpRunner runs an external command for `bulb migrate`. A package var so the
// test can intercept the claude invocations.
var mcpRunner = func(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

// decodeJSON decodes an HTTP request body into v. Exposed for tests in this
// package that need to assert request bodies.
func decodeJSON(r *http.Request, v any) error {
	return json.NewDecoder(r.Body).Decode(v)
}

// newOnboardCmd builds `bulb onboard <ssid> <password> [flags]`.
func newOnboardCmd() *cobra.Command {
	var timeout int
	var forceProto, skipProto string

	cmd := &cobra.Command{
		Use:   "onboard <ssid> <password>",
		Short: "Onboard setup-mode bulbs of every protocol onto your Wi-Fi",
		Long: "Scans for setup-mode bulb SSIDs (wiz_*, yeelink-*, ESP_*), then " +
			"POSTs /onboard to each matching daemon so the bulbs join <ssid>.",
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			if forceProto != "" && skipProto != "" {
				return fmt.Errorf("--protocol and --skip-protocol are mutually exclusive")
			}
			mux := newMux()
			if scanOverride != nil {
				mux.SetScanFn(func(context.Context) ([]string, error) {
					return scanOverride()
				})
			}
			res, err := mux.Onboard(context.Background(), args[0], args[1], timeout,
				multiplex.OnboardOpts{ForceProtocol: forceProto, SkipProtocol: skipProto})
			if err != nil {
				return err
			}
			if e := printJSON(cmd, res); e != nil {
				return e
			}
			for _, de := range res.Errors {
				fmt.Fprintf(cmd.ErrOrStderr(), "daemon %s: %s\n", de.Daemon, de.Error)
			}
			return nil
		},
	}
	cmd.Flags().IntVar(&timeout, "timeout", 60, "per-protocol onboarding timeout in seconds")
	cmd.Flags().StringVar(&forceProto, "protocol", "",
		"force every detected setup SSID to this protocol")
	cmd.Flags().StringVar(&skipProto, "skip-protocol", "",
		"exclude this protocol from onboarding")
	return cmd
}

// newMigrateCmd builds `bulb migrate` (spec §6 Phase B): swap the old
// philips-wiz-bulb MCP registration for the unified `bulb` MCP server.
func newMigrateCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "migrate",
		Short: "Swap the philips-wiz-bulb MCP registration for the unified bulb MCP",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			out := cmd.OutOrStdout()
			fmt.Fprintln(out, "Removing old MCP registration: philips-wiz-bulb")
			if err := mcpRunner("claude", "mcp", "remove", "philips-wiz-bulb"); err != nil {
				// not fatal: it may already be gone
				fmt.Fprintf(cmd.ErrOrStderr(),
					"warning: `claude mcp remove philips-wiz-bulb` failed (%v); continuing\n", err)
			}
			binPath := mcpBinaryPath()
			fmt.Fprintf(out, "Adding new MCP registration: bulb -> %s\n", binPath)
			if err := mcpRunner("claude", "mcp", "add", "bulb", binPath, "-s", "user"); err != nil {
				return fmt.Errorf("`claude mcp add bulb` failed: %w", err)
			}
			fmt.Fprintln(out,
				"Done. Please restart any running Claude session — MCP tool schemas are read at session init.")
			return nil
		},
	}
}

// mcpBinaryPath returns the conventional install path of the bulb-mcp binary.
func mcpBinaryPath() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		home = os.Getenv("HOME")
	}
	return filepath.Join(home, ".local", "bin", "bulb-mcp")
}
