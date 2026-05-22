package multiplex_test

// This test compiles only if every pinned exported symbol exists with the
// documented name and signature. It is the machine guard behind doc.go.
// If a later task renames an exported identifier, this file fails to compile.

import (
	"context"
	"testing"

	"github.com/deepanshutr/bulb-cli/pkg/multiplex"
	"github.com/deepanshutr/bulb-cli/pkg/multiplex/groups"
)

func TestPublicAPIContract(t *testing.T) {
	// config.go
	var _ multiplex.DaemonURLs = multiplex.LoadDaemonURLs()
	_ = multiplex.DefaultProtocol()

	// types.go
	var _ multiplex.Bulb
	var _ multiplex.DaemonError
	var _ multiplex.ListResult
	var _ multiplex.DiscoverResult
	var _ multiplex.HealthResult
	var _ multiplex.DaemonHealth
	var _ multiplex.ScenesResult
	var _ multiplex.BulbResult
	var _ multiplex.ProtoRollup
	var _ multiplex.BroadcastResult
	var _ multiplex.Onboarded
	var _ multiplex.OnboardSkip
	var _ multiplex.OnboardResult

	// Op constructors
	var _ multiplex.Op = multiplex.OpOn()
	_ = multiplex.OpOff()
	_ = multiplex.OpBrightness(50)
	_ = multiplex.OpTemp(4000)
	_ = multiplex.OpColor(1, 2, 3)
	_ = multiplex.OpScene("cozy")
	var _ multiplex.OnboardOpts

	// Multiplexer methods (signature-checked via assignment to func vars)
	m := multiplex.New(multiplex.DaemonURLs{})
	var _ func(context.Context) (multiplex.ListResult, error) = m.List
	var _ func(context.Context) (multiplex.DiscoverResult, error) = m.Discover
	var _ func(context.Context) (multiplex.HealthResult, error) = m.Health
	var _ func(context.Context) (multiplex.ScenesResult, error) = m.Scenes
	var _ func(context.Context, string) (map[string]any, error) = m.State
	var _ func(context.Context, string, string) (multiplex.Bulb, error) = m.Rename
	var _ func(context.Context, string, multiplex.Op) (multiplex.BroadcastResult, error) = m.Op
	var _ func(context.Context, string, string, int, multiplex.OnboardOpts) (multiplex.OnboardResult, error) = m.Onboard
	var _ func() *groups.Store = m.Groups
	var _ func(func(context.Context) ([]string, error)) = m.SetScanFn

	// groups sub-package
	var _ groups.Store
	var _ groups.Room
	var _ func() (*groups.Store, error) = groups.Load
	s := &groups.Store{}
	var _ func() error = s.Save
	var _ func(map[string]bool) error = s.Validate
	var _ func(string) ([]string, bool, error) = s.Resolve
	var _ func(string) error = s.AddZone
	var _ func(string) error = s.RemoveZone
	var _ func(string, string) error = s.AddRoom
	var _ func(string) error = s.RemoveRoom
	var _ func(string, []string) error = s.Assign
	var _ func([]string) error = s.Unassign
}
