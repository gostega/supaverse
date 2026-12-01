# ADR 0006 — Emulator architecture, as prior art constrains it

Status: proposed, 2026-10-08. To be accepted when level 1 is built; recorded
now so the kickoff's reading is not lost.

## Decision (proposed)
- **Actors are structs in a hierarchical timing wheel.** Buckets hold actor
  ids (not payloads) in intrusive lists; the clock advances to the next
  non-empty bucket; cancelled entries are purged lazily past a threshold;
  tick resolution is set by the domain (seconds, since cycles are daily and
  fortnightly), never milliseconds.
- **Open loop by construction.** An intent fires at its planned time whatever
  is in flight. Each record carries the planned time and the actual send
  time. The persona declares what happens when the worker pool is saturated:
  `send late`, `drop` (logged as a dropped intent, k6's `dropped_iterations`),
  or `queue` (a closed model, declared as such). A bounded pool without that
  field would reintroduce coordinated omission.
- **One virtual clock** owned by the scheduler, behind a `Clock` interface,
  with a lint that fails the build on `time.Now` outside it. Compression is
  allowed only while every participant is on that clock; with real I/O, each
  record logs virtual and wall time so drift is visible.
- **Per-actor streams** are `NewStream(seed, party, actor, attribute)` (ADR
  0004).
- **The inter-party proxy is Toxiproxy-shaped**: latency and jitter,
  bandwidth, reset, timeout, slice, per-connection toxicity, fixed ports
  outside the ephemeral range. Request-level partial failure is a property of
  the mock systems, not the proxy, because with keep-alive a TCP proxy cannot
  pick requests. Resource starvation is a fault on the shared target.
- **Latency is recorded in HdrHistogram interval logs** beside the truth log,
  so the per-intent JSONL can be aggregated or gzipped without losing the
  distribution.

## Why
Every item is a documented failure or limit of a shipped tool: k6's memory
per VU and dropped iterations, Gatling's 25M pre-built users and OOM under
throttle, Netty's 1 ms tick and payload-holding timers, Kafka's purgatory
redesign, wrk2's coordinated omission, turmoil's and madsim's leaking clocks,
Toxiproxy's per-connection toxics, Netflix's two fault types. Citations in
docs/prior-art.md.

## Consequences
- The projection test (aggregate level-1 traffic equals level-0 volume) is
  only meaningful in open-loop mode with late intents logged.
- `spec.Persona` gains the late-intent policy when level 1 lands, not before.

## Spike evidence (2026-11-28)
`spike/level1/` built the loop at its smallest: one clock, a heap of
intents, a bounded pool and open loop, against a stub. With the pool
keeping up, emulated retries reproduce level 0's `p^(r+1)` within binomial
scatter. With the pool saturated, `send late` recorded zero loss for a
total outage, because every in-window intent was sent after the window
closed. The late-intent policy alone is therefore not enough: worst
lateness, and the dropped share under `drop`, must gate whether a run may
become a fixture. Its README has the numbers and the remaining decisions.

