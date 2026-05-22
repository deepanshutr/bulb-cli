package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/deepanshutr/bulb-cli/pkg/multiplex"
	"github.com/spf13/cobra"
)

// newMux builds a Multiplexer from the ambient daemons.json + env config.
func newMux() *multiplex.Multiplexer {
	return multiplex.New(multiplex.LoadDaemonURLs())
}

// printJSON marshals v indented to the command's stdout.
func printJSON(cmd *cobra.Command, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	fmt.Fprintln(cmd.OutOrStdout(), string(b))
	return nil
}

// printBroadcast renders a BroadcastResult as JSON and reports any daemon-level
// errors to stderr. It returns an error (=> exit 1) when every bulb failed or
// every daemon was unreachable.
func printBroadcast(cmd *cobra.Command, res multiplex.BroadcastResult) error {
	if err := printJSON(cmd, res); err != nil {
		return err
	}
	for _, e := range res.Errors {
		fmt.Fprintf(cmd.ErrOrStderr(), "daemon %s unreachable: %s\n", e.Daemon, e.Error)
	}
	if res.Total == 0 && len(res.Errors) > 0 {
		return fmt.Errorf("every daemon was unreachable")
	}
	if res.Total > 0 && res.OK == 0 {
		return fmt.Errorf("every bulb operation failed")
	}
	return nil
}

// pickTarget returns args[idx] or "_default" when the arg is absent.
func pickTarget(args []string, idx int) string {
	if len(args) > idx {
		return args[idx]
	}
	return "_default"
}

// opCmd builds a cobra command that runs one Op against an optional target.
// nParams is how many leading positional args are operation parameters; the
// target, if present, follows them.
func opCmd(use, short string, nParams int, build func(args []string) (multiplex.Op, error)) *cobra.Command {
	return &cobra.Command{
		Use:   use,
		Short: short,
		Args:  cobra.RangeArgs(nParams, nParams+1),
		RunE: func(cmd *cobra.Command, args []string) error {
			op, err := build(args)
			if err != nil {
				return err
			}
			res, err := newMux().Op(context.Background(), pickTarget(args, nParams), op)
			if err != nil {
				return err
			}
			return printBroadcast(cmd, res)
		},
	}
}

// newRoot assembles the full `bulb` command tree.
func newRoot() *cobra.Command {
	root := &cobra.Command{
		Use:           "bulb",
		Short:         "Unified multi-protocol smart-bulb control (wiz/yeelight/tuya)",
		SilenceUsage:  true,
		SilenceErrors: false,
	}

	root.AddCommand(
		&cobra.Command{
			Use:   "list",
			Short: "List every bulb across all daemons",
			Args:  cobra.NoArgs,
			RunE: func(cmd *cobra.Command, _ []string) error {
				res, err := newMux().List(context.Background())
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
		},
		&cobra.Command{
			Use:   "state [target]",
			Short: "Show a bulb's live state",
			Args:  cobra.RangeArgs(0, 1),
			RunE: func(cmd *cobra.Command, args []string) error {
				out, err := newMux().State(context.Background(), pickTarget(args, 0))
				if err != nil {
					return err
				}
				return printJSON(cmd, out)
			},
		},
		&cobra.Command{
			Use:   "name <target> <newName>",
			Short: "Set a bulb's registry friendly-name",
			Args:  cobra.ExactArgs(2),
			RunE: func(cmd *cobra.Command, args []string) error {
				bulb, err := newMux().Rename(context.Background(), args[0], args[1])
				if err != nil {
					return err
				}
				return printJSON(cmd, bulb)
			},
		},
		opCmd("on [target]", "Turn a bulb (or 'all'/group) on", 0,
			func([]string) (multiplex.Op, error) { return multiplex.OpOn(), nil }),
		opCmd("off [target]", "Turn a bulb (or 'all'/group) off", 0,
			func([]string) (multiplex.Op, error) { return multiplex.OpOff(), nil }),
		opCmd("bri <level> [target]", "Set brightness 10..100", 1,
			func(args []string) (multiplex.Op, error) {
				v, err := strconv.Atoi(args[0])
				if err != nil {
					return multiplex.Op{}, fmt.Errorf("brightness must be an integer: %w", err)
				}
				return multiplex.OpBrightness(v), nil
			}),
		opCmd("temp <kelvin> [target]", "Set color temp 2200..6500 K", 1,
			func(args []string) (multiplex.Op, error) {
				v, err := strconv.Atoi(args[0])
				if err != nil {
					return multiplex.Op{}, fmt.Errorf("kelvin must be an integer: %w", err)
				}
				return multiplex.OpTemp(v), nil
			}),
		opCmd("color <r> <g> <b> [target]", "Set RGB color (each 0..255)", 3,
			func(args []string) (multiplex.Op, error) {
				r, e1 := strconv.Atoi(args[0])
				g, e2 := strconv.Atoi(args[1])
				b, e3 := strconv.Atoi(args[2])
				if e1 != nil || e2 != nil || e3 != nil {
					return multiplex.Op{}, fmt.Errorf("r, g, b must all be integers 0..255")
				}
				return multiplex.OpColor(r, g, b), nil
			}),
		opCmd("scene <name|id> [target]", "Activate a built-in scene", 1,
			func(args []string) (multiplex.Op, error) {
				return multiplex.OpScene(args[0]), nil
			}),
		&cobra.Command{
			Use:   "discover",
			Short: "Force a LAN rescan on every daemon",
			Args:  cobra.NoArgs,
			RunE: func(cmd *cobra.Command, _ []string) error {
				res, err := newMux().Discover(context.Background())
				if err != nil {
					return err
				}
				return printJSON(cmd, res)
			},
		},
		&cobra.Command{
			Use:   "health",
			Short: "Report which -core daemons are reachable",
			Args:  cobra.NoArgs,
			RunE: func(cmd *cobra.Command, _ []string) error {
				res, err := newMux().Health(context.Background())
				if err != nil {
					return err
				}
				return printJSON(cmd, res)
			},
		},
		&cobra.Command{
			Use:   "scenes",
			Short: "List each protocol's scene catalog",
			Args:  cobra.NoArgs,
			RunE: func(cmd *cobra.Command, _ []string) error {
				res, err := newMux().Scenes(context.Background())
				if err != nil {
					return err
				}
				return printJSON(cmd, res)
			},
		},
		newGroupCmd(),
		newZoneCmd(),
		newRoomCmd(),
		newOnboardCmd(),
		newMigrateCmd(),
	)
	return root
}
