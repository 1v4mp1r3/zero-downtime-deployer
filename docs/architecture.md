# Architecture

Zero-downtime Deployer is split into four small components.

```text
CLI command
  |
  v
deployment manager -> health checker -> state store -> event log
  |
  v
reverse proxy reads active slot from state
  |
  v
blue or green sample app
```

## Deployment Manager

The manager owns the slot transition.

1. Load the current state from disk.
2. Probe the candidate slot with a pre-switch health gate.
3. Save the candidate and switch `active` to its color.
4. Probe the candidate again with post-switch checks.
5. Roll back to the previous active slot if the post-switch gate fails.
6. Append JSONL events for every important decision.

## Reverse Proxy

The proxy reads the state file for each request. This avoids an in-memory
control plane and makes the demo easy to inspect: changing `active` in the
state immediately changes where traffic routes.

The status endpoint is available at `/__zdd/status`.

## State Store

The state store is a single JSON file. It uses atomic replace writes:

1. Marshal the new state.
2. Write to `state.json.tmp`.
3. Rename the temporary file over `state.json`.

That is enough for a local lab and keeps failures easy to reason about.

## Production Extension Points

- Replace sample app URLs with Docker container lifecycle management.
- Render Nginx upstream templates instead of using the built-in Go proxy.
- Add canary percentages by choosing the target slot per request.
- Publish metrics for deploy duration, health failures, and rollbacks.
- Add signed release artifacts and SBOM generation.
