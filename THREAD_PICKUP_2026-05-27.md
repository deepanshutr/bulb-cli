# THREAD_PICKUP — 2026-05-27 — bulb-cli

## What was attempted

Fix two follow-ups in the unified-bulb-stack:
1. The `pkg/multiplex` owner-probe (`resolveOwner`) was using a live
   `GET /bulb/{mac}` daemon call. That endpoint does a UDP round-trip
   to the bulb and hangs ~9s for offline bulbs. Single-bulb ops paid
   the cost twice (resolve + op). Memory note flagged this as a known
   gap.
2. The `yeelight-core` systemd user unit had never actually been
   installed despite the project memory claiming "unit written, not
   started" — turned out the binary symlink at `~/.local/bin/yeelight-
   core` was also missing.

## What shipped

- **Commit `8473d7f` (this repo, main):** `perf(multiplex): resolve
  owner via /bulbs listing, not live state probe`. `resolveOwner` now
  fans `GET /bulbs` instead of `GET /bulb/{mac}` — registry lookup,
  no UDP hang. MAC match unchanged; IP/name match against the bulb
  registry. Cached MAC→daemon ownership behavior preserved.
  4 files / +151 / -16. `staticcheck`/`vet` clean.
- **2 new tests** in `pkg/multiplex/multiplex_test.go`:
  - `TestMultiplexer_ResolveOwner_UsesListNotLiveProbe` — pins that
    `GET /bulb/{mac}` is NEVER called from resolve.
  - `TestMultiplexer_ResolveOwner_ByIPAndName` — covers the
    documented IP/friendly-name target forms.
- **Updated `fakeDaemon` + `broadcastDaemon`** test helpers + the
  inline test handlers in `TestMultiplexer_Rename_ResolvesAndPosts`
  and the 3 cmd/bulb tests to also serve `GET /bulbs` — necessary
  because resolveOwner now hits that path.
- Downstream consumers picked up via go.mod bumps:
  - `bulb-mcp@6d3df80` — `go get bulb-cli@main`, test stub fix.
  - `orchctl-v2@6753049` — same. Service restarted PID 1491 → 163334.
- **yeelight-core** systemd user unit copied from
  `~/github.com/deepanshutr/yeelight-core/systemd/yeelight-core.service`
  to `~/.config/systemd/user/` + `~/.local/bin/yeelight-core` symlinked
  to the venv binary + `daemon-reload` + `enable --now`. Active on
  :8767, empty registry (no Yeelight bulbs onboarded yet — expected).

## What's blocked

- `TestCLI_List_AllDaemonsDown_Exit1` in `cmd/bulb/root_test.go`
  fails on `main` (and failed before my changes — not a regression).
  `runCLI` swallows the `List()` error when every daemon is down.
  Worth its own commit to fix. Pre-existing.
- Real-bulb `/onboard` validation, Amendment §A3 acceptance
  (≥10 bulbs across 3 protocols), and the dark WiZ bulbs need
  physical operator action — see `project_philips_wiz_bulb_stack`
  memory note.

## Resume incantation

```bash
cd ~/github.com/deepanshutr/bulb-cli
unset GOROOT; export GOPROXY=https://proxy.golang.org,direct
git log --oneline -5     # 8473d7f at HEAD as of this thread
go test ./... -count=1   # cmd/bulb has 1 pre-existing latent failure
~/.local/bin/bulb health # all 3 daemons should report wiz/yeelight/tuya
```

The new sticky-retry behavior on top of this stack is documented
separately — see THREAD_PICKUP files in `bulb-mcp` and `orchctl-v2`.
