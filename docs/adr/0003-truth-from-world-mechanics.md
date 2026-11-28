# ADR 0003 — Truth comes from the world's own mechanics, never from the estimator's formula

Status: accepted, 2026-10-08 (kickoff). Amended by ADR 0007: the registers
carry measured outcomes after retries, not the per-attempt parameters.

## Decision
The generator computes what happens from the world's mechanics: a fault fixes
a failure fraction on its target; each system fails a request when any
dependency it needs has failed, with independent edges compounding
(`f(s) = 1 − Π(1 − loss·f(on))`, `gen/propagate.go`); a party retries
according to its persona and a failover contract recovers a share. Loss is
then volume × that share, hour by hour inside the window. The exporter writes
the mechanics' parameters into `registers/` as the answer key (`loss` becomes
`impact_factor`; a failover becomes a usage-row `impact_factor`) and never
writes a figure that was computed the way blast-radius computes it.

The truth log is JSONL. At level 0 one record aggregates a party's intents for
one product in one hour, with a `count`; from level 1 a record is one intent.
The summary per incident is derived from the log and the two must agree
(`TestLogAndSummaryAgree`).

## Why
If the truth were produced by the estimator's own formula the backtest would
be circular and could only ever pass. The world's model differs from the
estimator's in ways we know (retries, compounding paths, partial severity) and
the first run already showed it: on the perfect registers the estimate is
about 3× the truth for the auth incident because the estimator has no notion
of retries, and 76× for a 30 percent degradation because its query has no
severity. Those are the findings the world exists to produce.

## Consequences
- `registers/` is a perfect register set and still produces a wrong answer.
  That is correct and must stay so.
- Where blast-radius grows an input (severity, retries) the world already has
  the truth to test it against.
- Concurrent incidents are not attributed yet; the spec forbids overlapping
  windows until they are.
