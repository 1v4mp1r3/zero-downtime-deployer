# Zero-downtime Deployer

Zero-downtime Deployer is a small Go CLI that demonstrates safe blue-green
deployment mechanics: health gates, active-slot switching, reverse proxy
routing, event logs, and rollback when a candidate fails after traffic moves.

It is intentionally local-first. The tool manages sample services and a JSON
state file, so the deployment flow can be tested without cloud credentials,
Docker daemons, or production infrastructure.

## Features

- Blue-green slot model with `blue` and `green` candidates.
- Pre-switch and post-switch health checks.
- Automatic rollback when a post-switch health gate fails.
- Reverse proxy that reloads the active slot from state on every request.
- JSON state and JSONL deployment event logs for auditability.
- Built-in sample app and one-command demo.

## Quick Start

```bash
go build -o zdd ./cmd/zdd
./zdd demo
```

The demo starts three in-memory sample apps:

1. `blue` version `v1`, initially active.
2. `green` version `v2`, healthy candidate.
3. `blue` version `v3-broken`, which passes the first health check and fails
   the post-switch gate.

Expected result: traffic moves from `v1` to `v2`, then the broken `v3` deploy
is rolled back to `v2`.

## Manual Flow

Terminal 1:

```bash
./zdd sample --listen 127.0.0.1:9001 --name blue --version v1
```

Terminal 2:

```bash
./zdd sample --listen 127.0.0.1:9002 --name green --version v2
```

Terminal 3:

```bash
./zdd deploy \
  --state state.json \
  --events events.ndjson \
  --color blue \
  --version v1 \
  --url http://127.0.0.1:9001

./zdd proxy --state state.json --listen 127.0.0.1:8080
```

Then switch to green:

```bash
./zdd deploy \
  --state state.json \
  --events events.ndjson \
  --color green \
  --version v2 \
  --url http://127.0.0.1:9002 \
  --attempts 5 \
  --post-checks 1
```

Check the routed response:

```bash
curl http://127.0.0.1:8080/
curl http://127.0.0.1:8080/__zdd/status
```

## Commands

```text
zdd deploy   --state state.json --color green --version v2 --url http://127.0.0.1:9002
zdd rollback --state state.json
zdd status   --state state.json
zdd proxy    --state state.json --listen 127.0.0.1:8080
zdd sample   --listen 127.0.0.1:9001 --version v1
zdd demo
zdd version
```

## State Model

```json
{
  "active": "green",
  "previous": "blue",
  "slots": {
    "blue": {
      "color": "blue",
      "version": "v1",
      "url": "http://127.0.0.1:9001",
      "healthy": true
    },
    "green": {
      "color": "green",
      "version": "v2",
      "url": "http://127.0.0.1:9002",
      "healthy": true
    }
  }
}
```

## Safety Scope

This project is a deployment lab for services you own. It does not attempt to
control third-party systems, bypass controls, hide traffic, or modify remote
infrastructure. Production integrations such as Docker API, Nginx templates,
and canary percentages are natural next steps, but the MVP keeps the risky
parts explicit and testable.

## Development

```bash
go test ./...
go build -o zdd ./cmd/zdd
./zdd demo
```

## Project Status

MVP complete:

- Local blue-green deploy flow.
- Health gates before and after switching.
- Rollback on failing post-switch health check.
- Reverse proxy and status endpoint.
- Documentation, tests, and CI.
