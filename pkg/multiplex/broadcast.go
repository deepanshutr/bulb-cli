package multiplex

import (
	"context"
	"fmt"
	"time"
)

// allConcurrency returns the per-group dispatch concurrency cap. Amendment A2:
// min(len(macs), 16); the 16 cap is tunable via BULB_ALL_CONCURRENCY.
func allConcurrency(n int) int {
	cap := 16
	if env := envInt("BULB_ALL_CONCURRENCY"); env > 0 {
		cap = env
	}
	if n < cap {
		return n
	}
	return cap
}

// Op dispatches an operation against any target form: "", "_default", a MAC,
// an IPv4, a friendly name, "all", or a group token (home/zone:/room:). It
// always returns a BroadcastResult so callers handle one shape. Group ops echo
// the token in Group; "all" and single targets leave Group empty.
func (m *Multiplexer) Op(ctx context.Context, target string, o Op) (BroadcastResult, error) {
	switch {
	case target == "all":
		return m.opAll(ctx, o)
	case target == "home" || hasGroupPrefix(target):
		return m.opGroup(ctx, target, o)
	default:
		return m.opSingle(ctx, target, o)
	}
}

// hasGroupPrefix reports whether target begins with "zone:" or "room:".
func hasGroupPrefix(target string) bool {
	return len(target) > 5 && (target[:5] == "zone:" || target[:5] == "room:")
}

// opSingle dispatches one op against a single bulb (or the default bulb) and
// wraps the outcome in a 1-entry BroadcastResult.
func (m *Multiplexer) opSingle(ctx context.Context, target string, o Op) (BroadcastResult, error) {
	start := time.Now()
	var c *daemonClient
	var err error
	resolved := target
	if target == "" || target == "_default" {
		c, err = m.defaultClient()
		resolved = "_default"
	} else {
		c, err = m.resolveOwner(ctx, target)
	}
	if err != nil {
		return BroadcastResult{}, err
	}
	bs := time.Now()
	opErr := c.op(ctx, resolved, o)
	br := BulbResult{
		Mac:        target,
		OK:         opErr == nil,
		DurationMS: time.Since(bs).Milliseconds(),
		Protocol:   c.protocol,
	}
	res := BroadcastResult{
		Op: o.Kind, Total: 1, DurationMS: time.Since(start).Milliseconds(),
		ByProtocol: map[string]ProtoRollup{}, Results: []BulbResult{br},
	}
	if opErr != nil {
		br.Error = opErr.Error()
		res.Results[0] = br
		res.Failed = 1
		res.ByProtocol[c.protocol] = ProtoRollup{Total: 1, Failed: 1}
	} else {
		res.OK = 1
		res.ByProtocol[c.protocol] = ProtoRollup{Total: 1, OK: 1}
	}
	return res, nil
}

// opAll runs POST /bulb/all/{op} across every daemon and merges into one
// envelope with a per-protocol rollup. A down daemon lands in Errors.
func (m *Multiplexer) opAll(ctx context.Context, o Op) (BroadcastResult, error) {
	start := time.Now()
	vals, errs := fanout(m, func(_ string, c *daemonClient) (BroadcastResult, error) {
		return c.broadcast(ctx, o)
	})
	return m.mergeBroadcast(o.Kind, "", start, vals, errs), nil
}

// mergeBroadcast folds per-daemon BroadcastResults into one. group, if
// non-empty, is echoed in the merged envelope.
func (m *Multiplexer) mergeBroadcast(op, group string, start time.Time,
	vals map[string]BroadcastResult, errs []DaemonError) BroadcastResult {

	out := BroadcastResult{
		Op: op, ByProtocol: map[string]ProtoRollup{},
		Results: []BulbResult{}, Errors: errs, Group: group,
	}
	for _, proto := range m.protocolsSorted() {
		v, ok := vals[proto]
		if !ok {
			continue
		}
		out.Total += v.Total
		out.OK += v.OK
		out.Failed += v.Failed
		out.ByProtocol[proto] = ProtoRollup{Total: v.Total, OK: v.OK, Failed: v.Failed}
		for _, r := range v.Results {
			r.Protocol = proto
			out.Results = append(out.Results, r)
		}
	}
	out.DurationMS = time.Since(start).Milliseconds()
	return out
}

// opGroup resolves a group token to a MAC set, buckets each MAC to its owning
// daemon, and dispatches POST /bulb/{mac}/{op} concurrently (cap per A2). The
// result envelope echoes the group token.
func (m *Multiplexer) opGroup(ctx context.Context, token string, o Op) (BroadcastResult, error) {
	start := time.Now()
	macs, isGroup, err := m.Groups().Resolve(token)
	if err != nil {
		return BroadcastResult{}, err
	}
	if !isGroup {
		return BroadcastResult{}, fmt.Errorf("unknown target %q", token)
	}
	res := BroadcastResult{
		Op: o.Kind, ByProtocol: map[string]ProtoRollup{},
		Results: []BulbResult{}, Group: token,
	}
	if len(macs) == 0 {
		res.DurationMS = time.Since(start).Milliseconds()
		return res, nil
	}

	type outcome struct {
		br BulbResult
	}
	sem := make(chan struct{}, allConcurrency(len(macs)))
	ch := make(chan outcome, len(macs))
	for _, mac := range macs {
		go func(mac string) {
			sem <- struct{}{}
			defer func() { <-sem }()
			bs := time.Now()
			c, rerr := m.resolveOwner(ctx, mac)
			br := BulbResult{Mac: mac}
			if rerr != nil {
				br.Error = rerr.Error()
				br.DurationMS = time.Since(bs).Milliseconds()
				ch <- outcome{br}
				return
			}
			br.Protocol = c.protocol
			if opErr := c.op(ctx, mac, o); opErr != nil {
				br.Error = opErr.Error()
			} else {
				br.OK = true
			}
			br.DurationMS = time.Since(bs).Milliseconds()
			ch <- outcome{br}
		}(mac)
	}
	rollup := map[string]ProtoRollup{}
	for range macs {
		oc := <-ch
		res.Results = append(res.Results, oc.br)
		res.Total++
		pr := rollup[oc.br.Protocol]
		pr.Total++
		if oc.br.OK {
			res.OK++
			pr.OK++
		} else {
			res.Failed++
			pr.Failed++
		}
		rollup[oc.br.Protocol] = pr
	}
	for p, r := range rollup {
		if p != "" {
			res.ByProtocol[p] = r
		}
	}
	res.DurationMS = time.Since(start).Milliseconds()
	return res, nil
}

// envInt reads an integer env var, returning 0 if unset or unparseable.
func envInt(name string) int {
	v := osGetenv(name)
	n := 0
	for _, c := range v {
		if c < '0' || c > '9' {
			return 0
		}
		n = n*10 + int(c-'0')
	}
	if v == "" {
		return 0
	}
	return n
}
