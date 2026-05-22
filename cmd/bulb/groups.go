package main

import (
	"context"
	"fmt"
	"sort"

	"github.com/deepanshutr/bulb-cli/pkg/multiplex"
	"github.com/deepanshutr/bulb-cli/pkg/multiplex/groups"
	"github.com/spf13/cobra"
)

// loadGroups reads groups.json into a Store.
func loadGroups() (*groups.Store, error) {
	return groups.Load()
}

// resolveSelectors turns a list of MAC-or-friendly-name selectors into MACs.
// Anything that is not already a 12-hex MAC is looked up in `bulb list`.
func resolveSelectors(sels []string) ([]string, error) {
	needLookup := false
	for _, s := range sels {
		if !looksLikeMAC(s) {
			needLookup = true
		}
	}
	var byName map[string]string
	if needLookup {
		res, err := newMux().List(context.Background())
		if err != nil {
			return nil, fmt.Errorf("cannot resolve friendly names: %w", err)
		}
		byName = map[string]string{}
		for _, b := range res.Bulbs {
			byName[b.Name] = b.MAC
		}
	}
	out := make([]string, 0, len(sels))
	for _, s := range sels {
		if looksLikeMAC(s) {
			out = append(out, s)
			continue
		}
		mac, ok := byName[s]
		if !ok {
			return nil, fmt.Errorf("no bulb named %q found in any daemon", s)
		}
		out = append(out, mac)
	}
	return out, nil
}

// looksLikeMAC reports whether s is 12 hex digits ignoring ':' and '-'.
func looksLikeMAC(s string) bool {
	n := 0
	for _, c := range s {
		if c == ':' || c == '-' {
			continue
		}
		isHex := (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
		if !isHex {
			return false
		}
		n++
	}
	return n == 12
}

// printTree renders the home -> zone -> room -> bulb hierarchy.
func printTree(cmd *cobra.Command, s *groups.Store) {
	out := cmd.OutOrStdout()
	fmt.Fprintf(out, "%s\n", s.Home)
	zones := append([]string{}, s.Zones...)
	sort.Strings(zones)
	for _, z := range zones {
		fmt.Fprintf(out, "  zone: %s\n", z)
		var rooms []string
		for rn, r := range s.Rooms {
			if r.Zone == z {
				rooms = append(rooms, rn)
			}
		}
		sort.Strings(rooms)
		for _, rn := range rooms {
			members := s.Rooms[rn].Members
			fmt.Fprintf(out, "    room: %s (%d bulbs)\n", rn, len(members))
			ms := append([]string{}, members...)
			sort.Strings(ms)
			for _, mac := range ms {
				fmt.Fprintf(out, "      - %s\n", mac)
			}
		}
	}
}

// newGroupCmd builds `bulb group ...`.
func newGroupCmd() *cobra.Command {
	g := &cobra.Command{Use: "group", Short: "Inspect the bulb group hierarchy"}
	g.AddCommand(&cobra.Command{
		Use:   "list",
		Short: "Print the home -> zone -> room -> bulb tree",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			s, err := loadGroups()
			if err != nil {
				return err
			}
			printTree(cmd, s)
			return nil
		},
	})
	return g
}

// newZoneCmd builds `bulb zone add|rm`.
func newZoneCmd() *cobra.Command {
	z := &cobra.Command{Use: "zone", Short: "Manage zones"}
	z.AddCommand(&cobra.Command{
		Use:   "add <name>",
		Short: "Create a zone",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			s, err := loadGroups()
			if err != nil {
				return err
			}
			if err := s.AddZone(args[0]); err != nil {
				return err
			}
			return s.Save()
		},
	})
	z.AddCommand(&cobra.Command{
		Use:   "rm <name>",
		Short: "Remove a zone (refuses if rooms still reference it)",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			s, err := loadGroups()
			if err != nil {
				return err
			}
			if err := s.RemoveZone(args[0]); err != nil {
				return err
			}
			return s.Save()
		},
	})
	return z
}

// newRoomCmd builds `bulb room add|rm|assign|unassign`.
func newRoomCmd() *cobra.Command {
	r := &cobra.Command{Use: "room", Short: "Manage rooms and bulb membership"}

	var zone string
	addCmd := &cobra.Command{
		Use:   "add <name> --zone <zone>",
		Short: "Create an empty room in a zone",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			if zone == "" {
				return fmt.Errorf("--zone is required")
			}
			s, err := loadGroups()
			if err != nil {
				return err
			}
			if err := s.AddRoom(args[0], zone); err != nil {
				return err
			}
			return s.Save()
		},
	}
	addCmd.Flags().StringVar(&zone, "zone", "", "zone the room belongs to (required)")
	r.AddCommand(addCmd)

	r.AddCommand(&cobra.Command{
		Use:   "rm <name>",
		Short: "Delete a room (its bulbs become unassigned)",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			s, err := loadGroups()
			if err != nil {
				return err
			}
			if err := s.RemoveRoom(args[0]); err != nil {
				return err
			}
			return s.Save()
		},
	})

	r.AddCommand(&cobra.Command{
		Use:   "assign <room> <mac|name>...",
		Short: "Assign bulbs to a room (removes them from any prior room)",
		Args:  cobra.MinimumNArgs(2),
		RunE: func(_ *cobra.Command, args []string) error {
			macs, err := resolveSelectors(args[1:])
			if err != nil {
				return err
			}
			s, err := loadGroups()
			if err != nil {
				return err
			}
			if err := s.Assign(args[0], macs); err != nil {
				return err
			}
			return s.Save()
		},
	})

	r.AddCommand(&cobra.Command{
		Use:   "unassign <mac|name>...",
		Short: "Remove bulbs from whatever room they are in",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			macs, err := resolveSelectors(args)
			if err != nil {
				return err
			}
			s, err := loadGroups()
			if err != nil {
				return err
			}
			if err := s.Unassign(macs); err != nil {
				return err
			}
			return s.Save()
		},
	})
	return r
}

// ensure multiplex import is used even if a future edit drops the only ref.
var _ = multiplex.OpOn
