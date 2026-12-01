# The world bundle

The contract between supaverse and anything that consumes a world run.
blast-radius is the first consumer; it never imports supaverse code, only reads
bundles. A bundle is a directory:

```
<bundle>/
  world.yaml       supaverse version, seed, observer, depth, fidelity map, time mode,
                   and the full normalised spec
  registers/       blast-radius-shaped registers for the chosen observer and depth,
                   plus the harness inputs beside them: incidents.json (true windows,
                   the truth as `actual`) and backtest_tolerance.json
  observed/        the same registers, deliberately degraded, with every
                   degradation recorded in observed/degradations.json; the same
                   harness inputs with the windows as the organisation recorded
                   them; and observed/incidents/ with the per-incident records
                   as the organisation would have them
  incidents/       one file per incident: what was injected, UTC window, the
                   register id of the service to query, the impairment reached
  truth/           log.jsonl and one <incident>.summary.json per incident
  artifacts/       the organisation's own documents, written from the observed view:
                   severity.md, wiki/<team>.md, pirs/<incident>.md, chat/<incident>.md,
                   config/provisioning.csv, README.md (ADR 0008)
```

An incident appears in three places, with different jobs. **The consumer's
input is `<side>/incidents.json`**: one array in the harness's shape, with
the truth as `actual`, read beside that side's registers and nothing else.
`incidents/<id>.json` and `observed/incidents/<id>.json` are **provenance**:
what was injected (fault kind, target, `by`, the impairment reached) and
what the organisation recorded, kept so a reader can see why a row says what
it says. A consumer that derives its own harness rows from the provenance
files, as blast-radius's `core/bundle.py` does, should prefer the array when
it is present; the array's `mechanism` is the spec's declaration and is
authoritative.

A consumer's harness runs over one side: `python -m core.backtest_cli
<bundle>/observed --dry-run` in blast-radius scores the degraded registers
against the truth; the same over `registers/` scores the answer key. `make
backtest` runs both. `--dry-run` keeps the harness from writing its
`backtest_result.json` into the bundle: that file belongs to the consumer,
and a bundle is immutable.

## Rules

- **Immutable once written.** A bundle is identified by its world seed,
  supaverse version and fidelity map. Regenerating with the same three gives
  byte-identical `registers/`, `observed/` and `incidents/`; `truth/` is
  identical for level 0 and may differ for emulated runs (the infrastructure
  is real). `supaverse bundle` refuses a non-empty directory without
  `--force`.
- **Small bundles are committed** as fixtures (`bundles/`), and the test
  suite regenerates and compares them. Large ones are rebuilt in CI from the
  pinned supaverse version and seed, never committed. When a bundle is first
  too big: gzip `truth/log.jsonl` (`.jsonl.gz`) and shard it per party, in
  that order, and record the choice here.
- **`registers/` follows blast-radius's schemas** (`schema/*.schema.json` in
  that repo, vendored and pinned in `export/schema/blastradius/`) and both
  `registers/` and `observed/` are validated against them before the bundle
  is written. Register files are JSON arrays with one row per line.
- **`observed/` is the test input; `registers/` is the answer key.** The engine
  under test only ever sees `observed/`, including `observed/incidents/`.
  Degradations are things real organisations have: missing edges
  (`drop_edges`), edges whose impact factor was never measured
  (`impact_unknown`), usage rows that are provisioned-only
  (`provisioned_only`), skewed `last_verified_at` (`skew_last_verified`),
  volume buckets with the wrong scope (`wrong_scope`), a timezone-shifted
  incident window (`shift_incident`). Each is named and parameterised in the
  spec, and `degradations.json` records exactly what each one changed, so a
  score can be plotted against it.
- **`incidents.json` is the harness's shape** (blast-radius
  `incidents.schema.json`): `impaired_service` is the register id of the
  fault's target, or of the boundary node it is reached through; `severity`
  is a degrade's fraction and is omitted for a stop or a starve; `mechanism`
  is the spec's, else derived (a starve is `shared_infrastructure`, a fault
  beyond the boundary is `boundary`, a fault that reaches an entry system
  only partly is `partial`, a total failure of an entry system is
  `single_hop`, any other total failure is `total`); `actual.units` lists
  every party within the observer's depth with its lost value in the world's
  metric, zero included. A fault the observer's registers cannot name has no
  row; its truth is still in `truth/`.
- **`backtest_tolerance.json` is the world's declaration**, written from the
  spec's `backtest` block, so it exists before any run. The toy world
  declares a bar it does not yet meet; that is the point.
- **Volume buckets** are as long as the world's `horizon.bucket_hours` says
  (hourly by default, daily for `tenancy-saas`). Generation and truth are
  always hourly; only `exposure_unit_volume.json` is aggregated, the way an
  organisation whose warehouse keeps daily totals would see its volume.
- **Register ids** are the observer's own system ids, bare; a system beyond
  the observer's boundary is `<party>.<system>`, exported as an external
  boundary node with no outgoing edges.
- **The answer key is still an estimate's input, not its output.** The values
  in `registers/` are the world's measured outcomes (an edge's share of value
  lost after retries, a party's failover share); nothing in `registers/` is
  computed the way the consumer computes it (ADR 0003).
- **Every exported fraction is value lost after retries** (ADR 0007): an
  edge's `impact_factor` and a degrade's `severity` in `<side>/incidents.json`
  are the value-weighted share of value that did not complete, over the
  parties whose traffic crosses that edge or target. The spec's per-attempt
  `loss` and `severity` stay in `world.yaml` and in `incidents/<id>.json`.
- **All timestamps UTC**, with an explicit offset, in every file.
- **No real endpoints, BINs, or identifiers** anywhere in a bundle; the
  artifacts are linted for them before the bundle is written.
- **`artifacts/` is never ahead of `observed/`, with three deliberate
  exceptions.** A document carries exactly the degradations the observed
  registers do (a dropped edge is missing from the wiki, a shifted window is
  how the PIR records the time) and names no register id `observed/` lacks.
  The exceptions are what an organisation learns from an incident itself,
  and each PIR states them from the truth on purpose (ADR 0008): the share
  of requests monitoring saw failing (per attempt, on the world's real
  graph, so a review behind a dropped edge is where the edge shows up), the
  reconciled total, and the worst-hit customers. None of them is a register
  value: the share is per attempt where the register carries the outcome
  after retries (ADR 0007), and a test holds the two apart. The documents
  are what an adopter starts from; they are scored against `truth/` like
  everything else.

## Truth log

`truth/log.jsonl`, one record per line:

```json
{"t":"2026-09-07T22:00:00Z","party":"m-0000","kind":"card-payments",
 "metric":"attempted_value_minor_units","count":64,"value":217552,
 "outcome":"failed","attempts":192,"gave_up":true,"incident":"inc-0003"}
```

- `t` is the hour bucket (level 0) or the time the intent was planned
  (level 1+). From level 1 a record also carries `sent`, when its first
  attempt actually left. The two differ by the emulator's lateness, which
  is how a late run shows in the log (ADR 0006). `sent` is absent at level 0
  and for a dropped intent.
- `kind` is the product; `metric` names the unit of `value`.
- `count` is how many intents the record covers. At **level 0** one record
  aggregates one party's intents for one product in one hour, per outcome,
  and there is no `actor`. From **level 1** every record is one intent with
  `count` 1 and an `actor`.
- `outcome` is `ok`, `failed` (every attempt failed and the party gave up;
  `gave_up` true), `recovered` (failed here, completed through the party's
  fallback) or, from level 1, `dropped` (never sent, because the emulator's
  pool was saturated). `attempts` counts every attempt made for those
  intents, retries included. `incident` names the incident whose window `t`
  falls in, so the planned time attributes a record at every level, never
  the send time.

## Truth summary

`truth/<incident>.summary.json` is derived from the log by the exporter and
the two must agree. It carries the incident's window and time mode, the
`impairment` the fault reached (system reference → fraction of its requests
failing), a `by_depth` roll-up (parties, affected parties, lost value by
metric) and one entry per party and product with `intended_value` inside the
window, `lost_value`, `recovered_value`, `attempts` and `failed`. A consumer
scores itself against `lost_value` per party without replaying the log.
