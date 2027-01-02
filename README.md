# supaverse

A dynamic, seedable world generator for massive emulation of complex systems.

Given a seed and a world spec, supaverse produces organisations, people, the
systems they run, the relationships between them and their behaviour over time.
It can then **compute** what that population does (fast, no infrastructure) or
**emulate** it, with real requests from emulated parties — one process standing
in for thousands of merchants, users, banks — against real or emulated systems.
Every run records intent and outcome, so the world is also its own oracle.

The first consumer is [blast-radius](https://github.com/TwinVigil/blast-radius),
which needs worlds with known ground truth to test its exposure model against.
The contract between them is the [world bundle](docs/bundle.md). For
monitoring tools a world also exports an [estate](docs/estate.md): one
organisation's nodes, paths, reported states and the answer key.

## Try it

```bash
make test
go run ./cmd/supaverse check  spec/worlds/toy-gateway.yaml
go run ./cmd/supaverse bundle spec/worlds/toy-gateway.yaml --out /tmp/toy --seed 42
go run ./cmd/supaverse estate spec/worlds/vet-clinic.yaml --out /tmp/estate.json
ls /tmp/toy            # world.yaml registers/ observed/ incidents/ truth/ artifacts/
make backtest          # with ../blast-radius checked out: its harness over the bundle, both sides
```

## What exists

- `spec/` — the world spec: parties, systems, dependencies with a true loss
  fraction, products, a severity framework, generated populations with
  persona mixes and failover contracts, incidents, degradations. Strict
  decoding, a validator that reports every problem, a lint for anything real.
- `gen/` — the level-0 engine. Hash-derived per-attribute random streams,
  fault propagation through the dependency graph with compounding paths,
  retries and failover, hourly volume per party, and the truth per incident.
- `truth/` — the JSONL record and the per-incident summary.
- `export/` — registers in blast-radius's shape, validated against its
  vendored schemas; the harness inputs beside them (`incidents.json` with the
  truth as `actual`, the tolerance the world declared); a degraded
  `observed/` copy with every degradation recorded; incidents; truth; and
  `artifacts/`, the organisation's own documents (wiki, post-incident
  reviews, incident chat, provisioning export, severity framework) written
  from the observed view so they carry the same gaps. Byte-stable by
  construction.
- `bundles/toy-gateway/` — the committed fixture: fifty merchants, a six-
  service gateway, five incidents. Regenerated and compared by the tests.
- `bundles/tenancy-saas/` — the second fixture, deliberately not payments:
  forty tenants of a SaaS platform, a request count as the metric, daily
  volume buckets, an identity provider at the boundary, six incidents.
- `export/estate.go` and `bundles/vet-clinic/estate.json` — the estate
  export and its fixture: a veterinary clinic's six servers, the five
  journeys its staff use, each node's own state over a week of incidents,
  and which journeys really suffered.
- `scripts/backtest.sh` — runs blast-radius's backtest harness over a
  bundle, on the answer key and on the degraded registers, and reports its
  verdict against the tolerance the world declared.

## What does not exist yet

The emulator (fidelity levels 1–4), the proxy and the mock systems. ADR 0006
records how prior art says to build them.

Start with `docs/design.md`, then `docs/adr/`, `docs/prior-art.md` and
`docs/bundle.md`. `AGENTS.md` is the agent handoff.
