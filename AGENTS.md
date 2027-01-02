# AGENTS.md — supaverse

supaverse is **a seedable world generator and emulator**: from a seed and a
spec it produces organisations, people, the systems they run, the
relationships between them and their behaviour over time, then either
computes what that population does (the generator) or emulates it with real
requests against real or emulated systems (the emulator). Its first consumer
is blast-radius, which needs worlds with known ground truth; the world is the
product.

`CLAUDE.md` is a symlink to this file.

## Status

Kickoff done (2026-10-08). The level-0 generator, the bundle exporter and the
toy world exist and are tested; a bundle has been read and scored by
blast-radius (`docs/design.md` → *First findings*). The emulator (levels 1+) does
not exist; ADR 0006 records how it should be built.

## Read in this order

1. `docs/design.md` — the idea, the decisions, the fidelity levels, the MVP and
   where it stands, the first findings, what is still open.
2. `docs/adr/` — the decisions a fresh agent would otherwise relitigate.
3. `docs/prior-art.md` — what k6, Locust, Gatling, wrk2, Toxiproxy, Synthea,
   TPC-H, FoundationDB and others already learned, with their issue numbers,
   and what this repo did about each.
4. `docs/bundle.md` — the fixture contract with consumers. blast-radius reads
   bundles and nothing else from here. `docs/estate.md` is the second
   contract: `estate.json`, nodes, paths and reported states for monitoring
   tools (ADR 0009).
5. Siblings: [blast-radius](https://github.com/TwinVigil/blast-radius)
   (`docs/DESIGN.md`, `schema/`, pinned in `export/schema/blastradius/PIN`) is
   what bundles must satisfy; [netlab](https://github.com/gostega/netlab) is
   the pattern for faults (stop, cut, set) and may host the infrastructure
   ring.

## Rules that should not drift

- **One spec, two engines.** The generator and the emulator read the same
  world spec and seed. They live in this repo together and are compared in CI.
- **A party's interface is identical at every fidelity level.** A consumer of
  a party cannot tell what level it runs at.
- **Deterministic intentions** (ADR 0004). Every random stream is
  `gen.NewStream(seed, labels...)`, one per party per attribute. No unsorted
  map iteration reaches a draw or a file. The golden stream test and the
  committed bundle are the proof; a change to generation bumps
  `internal/version` and regenerates `bundles/`.
- **Truth comes from the world's mechanics**, never from the estimator's
  formula (ADR 0003). The bundle hands that truth to the consumer's harness
  as `incidents.json`; the tolerance it is scored against is declared in the
  world spec before any run. `registers/` is the answer key and still yields a wrong
  estimate where the estimator's model is weaker than the world's; that gap
  is the product. Every fraction in it is the world's measured outcome after
  retries, never the spec's per-attempt parameter (ADR 0007).
- **Actors are data, not goroutines.** A scheduler pops due actors; a bounded
  worker pool does their I/O; late intents are logged, never silently
  delayed (ADR 0006).
- **The emulator is the oracle.** No truth log, no fixture.
- **All timestamps UTC** with an explicit offset. The spec rejects local
  offsets; curves are aligned by `utc_offset_hours`, never by shifting a
  timestamp.
- **Nothing real.** No real endpoints, BINs, card numbers, names of real
  organisations in any spec or bundle. `supaverse check` lints hosts, URLs,
  IPs and card-shaped digit runs; real names are a review rule. The one
  allowlist is by field: a system's `host` (under `.test`) and `address`
  (private or documentation space), checked by the validator (ADR 0009).
- **Add a fidelity level only when a backtest shows the one below is missing
  something.**

## Layout

```
spec/        types, strict loader, validator; spec/worlds/{toy-gateway,tenancy-saas,vet-clinic}.yaml
gen/         level 0: streams (rng.go), fault propagation (propagate.go), generation and truth (gen.go)
truth/       the record and summary formats
export/      registers in blast-radius's shape, degradations, schema validation, artifacts, bundle writer, estate.json (estate.go)
cmd/supaverse/   check | bundle | estate
bundles/     one committed fixture per example world (a bundle, or estate.json for an estate-only world); tests regenerate and compare bytes
scripts/     backtest.sh: blast-radius's harness over a bundle, both sides
spike/       bounded experiments, each with a README of what it decided (level1: the emulator's first loop; worldview: a map of every organisation in every world, and a replay of a world's incidents, truth beside records)
docs/        design.md, bundle.md, estate.md, prior-art.md, adr/
```

## Commands

```bash
make test                  # go vet, go test ./... (includes the committed-bundle byte check)
make check                 # supaverse check on every example world
make bundles               # regenerate bundles/ (bundles and estate.json) after a deliberate generation change + version bump
make backtest              # blast-radius's harness over every committed bundle, both sides (needs ../blast-radius at the PIN commit)
make worldview             # the World View on http://127.0.0.1:8441, computed from spec/worlds
go run ./cmd/supaverse bundle spec/worlds/toy-gateway.yaml --out /tmp/w --seed 42
go run ./cmd/supaverse estate spec/worlds/vet-clinic.yaml --out /tmp/estate.json
```

## Conventions

- Go, module `github.com/gostega/supaverse`; errors over panics; the only
  dependencies are `gopkg.in/yaml.v3` and `santhosh-tekuri/jsonschema/v6`.
- Scoped commit subjects: `spec: …`, `gen: …`, `export: …`, `truth: …`,
  `docs: …`, `ci: …`.
- Commits and pushes follow the suite Working Conventions. Stage explicit paths.
- A decision worth relitigating gets an ADR; a product worth learning from
  gets a paragraph in `docs/prior-art.md` with the issue number.
