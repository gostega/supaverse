# ADR 0007 — Registers carry the world's measured outcomes, after retries

Status: accepted, 2026-11-27. Settles issue 5; amends ADR 0003.

## Decision
Every fraction the bundle hands a consumer is what a post-incident review
would measure, not the mechanism parameter that produced it:

- An edge's `impact_factor` in `registers/service_dependencies.json` is the
  share of value lost when the dependency fails completely, after parties
  have retried: the value-weighted mean of `loss^(retries+1)` over the
  parties whose traffic crosses the edge, weighted by the value they intend
  over the horizon in the world's metric (`export/effective.go`). An edge
  only a product in another metric crosses (the toy world's `reporting`,
  counted in requests) is weighted by that product's own traffic, which is
  what a review of it would measure. A soft edge (`0 < loss < 1`) that no
  traffic crosses, or that only products in two different non-world metrics
  cross, has no measurement, and `supaverse bundle` fails on it rather than
  write the per-attempt share beside post-retry ones.
- A partial degrade's `severity` in `<side>/incidents.json` is measured the
  same way at the fault's target.
- A party's failover stays on its own usage row as before; it is not folded
  into the edge.

The spec keeps per-attempt values (`dependencies[].loss`, `fault.severity`)
because those are the world's mechanics, and `world.yaml` and the
provenance files under `incidents/` carry them unchanged. A total failure
(`loss` 1) is unaffected: retries cannot beat it.

## Why
blast-radius defines `impact_factor` as "value that did not complete divided
by value attempted through this edge during a past incident" (its
`service_dependencies.schema.json` from 438c866), and its calibration tool
treats `severity` the same way. That is the number organisations have: a
PIR records what traffic fell by, never a per-attempt probability. Writing
the per-attempt value into the register made the answer key mean something
the consumer's schema says it does not mean, and every ratio under about 3x
on the toy world measured that mismatch rather than the estimator.

The alternative, giving the estimator a retry notion, needs a per-unit retry
count real registers do not have. The register is the wrong place to model
retries and the right place to report their effect.

## Consequences
- On the answer key the toy world's totals land within 1.11x of the truth
  on every incident. `registers/` now measures how good the estimator's
  model is with perfect data, and `observed/` how much real data quality
  costs on top. That separation is what the two views were for.
- What remains on the answer key is what an averaged factor cannot express:
  parties with different retry habits lose different shares of value at the
  same per-attempt failure, most visibly when that share is low. In the toy
  world a 30% degrade ranks a mid-size retailer that retries twice above a
  larger platform that retries three times; the registers rank them by
  volume. That is a finding for the consumer, not a bug here.
- The effective fraction is an expectation over the whole horizon's value,
  not the incident window's, as a measured figure from an earlier incident
  would be. Small differences from the per-incident truth are expected.
- ADR 0003's rule still holds: nothing in `registers/` is computed with the
  consumer's formula. A measured outcome is the world's own result.
