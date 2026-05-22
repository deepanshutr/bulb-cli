# CLAUDE.md — bulb-cli

Unified multi-protocol bulb CLI + the reusable `pkg/multiplex` package.

## Conventions

- Go 1.23
- `unset GOROOT; export GOPROXY=https://proxy.golang.org,direct` before any `go` command
  (the system `~/.profile` exports a stale GOROOT)
- Per-repo: `git config user.email 52166434+deepanshutr@users.noreply.github.com`
- Run `go vet ./...`, `go test ./... -count=1`, `staticcheck ./...` before commit

## Layout

```
cmd/bulb/                   cobra CLI (main, root, groups, onboard)
pkg/multiplex/              PUBLIC PINNED package — dispatch/aggregate/broadcast
  groups/                   home/zone/room hierarchy
  doc.go                    the API stability contract
  api_contract_test.go      compile-time guard on the exported surface
```

## pkg/multiplex is pinned

`pkg/multiplex` is imported by `bulb-mcp` and `orchctl-v2`. Do NOT rename or
change the signature of any exported identifier without updating both
consumers. `api_contract_test.go` fails the build if the surface drifts.

## Install

```bash
go build -o ~/.local/bin/bulb ./cmd/bulb
```
