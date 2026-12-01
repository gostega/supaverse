# ADR 0009 — The estate export: one organisation's nodes, paths and reported states

Status: accepted, 2026-11-30.

## Decision
`supaverse estate` writes `estate.json` (docs/estate.md) for the observer
party of a world: its systems as nodes, each product as a path from its
entry, each node's own state schedule, and the truth per incident. The
choices a later change would otherwise reopen:

- **The world decides the state, not the consumer.** Every system the
  estate exports declares `rule: {down_at, degraded_at}` and
  `expect_every` in the spec. A monitoring tool scored against an estate
  only receives reported states; the threshold that produced them belongs
  to the world. The exporter refuses a system with no rule rather than
  default one, and `degraded_at` is null unless declared, so no node is
  ever `degraded` by default.
- **A path is a product.** Its `spine` is the entry and what it reaches
  through `service_call`, `auth` and `data` edges, in topological order
  with spec-order ties; its `substrate` is what the spine reaches through
  `shared_infrastructure` edges, plus what that needs. A system on several
  paths is one node.
- **`loss` is dropped from the file and kept in the truth.** The consumer
  has no partial edge; the world still does, so `paths_impaired` is the
  run's own impairment at the entry (`gen.Impair`, carried in the run's
  truth summaries) judged against the entry's `down_at`. Nothing re-derives
  propagation.
- **The schedule is each node's own fault only.** A reporter checks one
  thing; propagation is the answer key, in `truth`.
- **Per-request, not after retries.** ADR 0007 makes every fraction a
  bundle exports a measured outcome after retries. The estate exports no
  fraction: its states and its truth are thresholds on the share of a
  node's own requests failing, which is what a reporter probing that node
  sees. Staff are not a generated population and have no retry habit.
- **An estate-only world has no bundle.** A world with no populations has
  no customers for blast-radius; `export.Write` refuses it and its
  `bundles/<world>/` holds only `estate.json`, regenerated and
  byte-compared by the committed-fixture test like a bundle.
- **Endpoints are allowlisted by field.** A system's `host` and `address`
  are the only strings the nothing-real lint lets through, and only a name
  under the reserved `.test` domain and a private or documentation IPv4
  address. The alternative, a table of endpoints inside the exporter,
  would have put the clinic's facts outside its world spec.
- **No version bump for a new exporter.** `internal/version` identifies
  generation (ADR 0004). Adding the estate changed no draw and no bundle
  byte, so it stayed 0.5.0; a later change to what an estate contains
  bumps it like any other export change.

## Why
The first consumers are a lab that drives real reporters for a clinic's
servers and a scorer that checks what a monitoring setup says against what
really broke. Both need the same three things a bundle does not carry: a
small graph in path form, a state timeline per node, and an answer key in
path terms. Building them from the world spec keeps truth coming from the
world's mechanics (ADR 0003) rather than from a hand-written fixture.

## Consequences
- An estate covers one party; a path that reaches another party's system is
  an error until a consumer needs boundary nodes.
- Overlapping incident windows are still refused by the spec, so `truth`
  never has to attribute one impairment to two faults.
- A world can carry both: with populations and rules it would write a
  bundle and an estate. No committed world does yet.
