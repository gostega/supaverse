# The world bundle

The contract between supaverse and anything that consumes a world run.
blast-radius is the first consumer; it never imports supaverse code, only reads
bundles. A bundle is a directory:

```
<bundle>/
  world.yaml       spec + seed + supaverse version + fidelity map + time mode
  registers/       blast-radius-shaped registers for the chosen observer and depth
  observed/        the same registers, deliberately degraded, with every
                   degradation recorded in observed/degradations.json
  incidents/       one file per incident: what was injected, UTC window, scope
  truth/           per-party actual outcomes per incident (JSONL to start)
```

## Rules

- **Immutable once written.** A bundle is identified by its world seed,
  supaverse version and fidelity map. Regenerating with the same three gives
  byte-identical `registers/` and `incidents/`; `truth/` is identical for
  level 0 and may differ for emulated runs (the infrastructure is real).
- **Small bundles are committed** as fixtures. Large ones are rebuilt in CI
  from the pinned supaverse version and seed.
- **`registers/` follows blast-radius's schemas** (`schema/*.schema.json` in
  that repo) and the export is validated against them before the bundle is
  written. The observer and depth are recorded in `world.yaml`.
- **`observed/` is the test input; `registers/` is the answer key.** The engine
  under test only ever sees `observed/`. Degradations are things real
  organisations have: missing edges, usage rows that are provisioned-only,
  skewed `last_verified_at`, volume buckets with the wrong scope, a
  timezone-shifted incident window. Each is named and parameterised so a
  score can be plotted against it.
- **All timestamps UTC**, with an explicit offset, in every file.
- **No real endpoints, BINs, or identifiers** anywhere in a bundle.

## Truth log (first cut)

One JSONL line per intent:

```json
{"t":"2026-09-08T03:21:07Z","party":"m-0017","actor":"u-48213","kind":"purchase",
 "value":2499,"metric":"settled_value_minor_units","outcome":"failed",
 "attempts":3,"gave_up":true,"incident":"inc-0003"}
```

Per-incident truth is derived from this log by the exporter and also written
as a summary (`truth/<incident>.summary.json`: per-party lost value, failed
count, by depth from the observer) so a consumer does not have to replay the
log to score itself.
