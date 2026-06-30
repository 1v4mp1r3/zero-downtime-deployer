# Demo Walkthrough

Run:

```bash
go build -o zdd ./cmd/zdd
./zdd demo
```

The demo performs the complete Definition of Done:

1. Start `blue` sample app version `v1`.
2. Route proxy traffic to `blue`.
3. Start `green` sample app version `v2`.
4. Deploy `green`; health checks pass and traffic switches to `v2`.
5. Start broken `blue` version `v3-broken`.
6. Deploy `blue`; the pre-switch check passes, but the post-switch check fails.
7. Roll back traffic to `green` version `v2`.

Use `./zdd demo --keep` to keep the temporary `state.json` and
`events.ndjson` files printed by the demo.
