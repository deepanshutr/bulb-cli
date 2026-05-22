# bulb-cli

Unified multi-protocol smart-bulb CLI for the homelab. Fronts the
`wiz-core`, `yeelight-core`, and `tuya-core` daemons behind one command
surface and a reusable Go package.

## Two artifacts

- **`bulb`** — the cobra CLI (`cmd/bulb`).
- **`pkg/multiplex`** — a public, pinned Go package: daemon dispatch, a 60s
  MAC->daemon cache, partial-success aggregation, `all` broadcast fan-out, and
  the home/zone/room group hierarchy. Imported by `bulb-mcp` and `orchctl-v2`.

## Install

```bash
unset GOROOT; export GOPROXY=https://proxy.golang.org,direct
go build -o ~/.local/bin/bulb ./cmd/bulb
```

## Configuration

`~/.config/bulb/daemons.json` (optional; built-in defaults shown):

```json
{
  "wiz":      "http://127.0.0.1:8766",
  "yeelight": "http://127.0.0.1:8767",
  "tuya":     "http://127.0.0.1:8768"
}
```

Env overrides: `BULB_DAEMONS_JSON` (full inline JSON), or per-protocol
`WIZ_URL` / `YEELIGHT_URL` / `TUYA_URL`. `BULB_DEFAULT_PROTOCOL` (default
`wiz`) selects the daemon for a target-less command.

## Usage

```bash
bulb list                         # every bulb, all protocols
bulb on <mac|ip|name>             # one bulb
bulb on all                       # broadcast across all daemons
bulb temp 4000 <mac>              # set color temp
bulb name <mac|ip|name> bedroom   # set a bulb's friendly-name
bulb on room:bedroom              # group op
bulb off zone:upstairs            # zone op
bulb off home                     # every filed bulb
bulb discover                     # LAN rescan, all protocols
bulb health                       # daemon reachability
bulb scenes                       # per-protocol scene catalogs

bulb group list                   # home -> zone -> room -> bulb tree
bulb zone add upstairs
bulb room add bedroom --zone upstairs
bulb room assign bedroom <mac|name>...
bulb room unassign <mac|name>...

bulb onboard <ssid> <password> [--timeout 60] [--protocol P] [--skip-protocol P]
bulb migrate                      # swap philips-wiz-bulb MCP -> bulb MCP
```

## Targets

`all` = every bulb the daemons can see. `home` = every bulb assigned to a
room. A freshly-discovered, unfiled bulb is in `all` but not `home`.

## License

MIT.
