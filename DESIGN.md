# supaverse — design notes

Status: proposal, nothing built. This is the handoff for the kickoff session.
It records the idea as discussed on 2026-10-08 and the decisions that seemed
right at the time; the kickoff should challenge each one before building.

## What this is

A seedable world generator and emulator. Given a seed and a world spec, it
produces a population of organisations and people, the systems they run, the
relationships between them, and their behaviour over time — and then either
*computes* what that population does (fast, no infrastructure) or *emulates*
it, sending real requests at real or emulated systems.

The first consumer is [blast-radius](https://github.com/gostega/blast-radius),
which needs worlds with known ground truth to test its exposure model against.
But the world is the product; blast-radius is one reader of it.

## Why two engines over one spec

The single most important structural decision: the **synthetic generator** and
the **emulator** are two ways of running the *same* world description.

- The generator computes outcomes analytically. No requests, no containers.
  Millions of customers in seconds. Runs in CI. Good for statistical questions:
  does tier saturation happen at scale, how does error grow as the observed
  graph degrades, how much does a missing edge cost.
- The emulator sends real traffic from emulated parties at infrastructure.
  Slow, realistic, exercises retries and timeouts and partial failures that no
  formula captures. Good for validating that the generator's model of behaviour
  is right, and for driving real systems (a netlab scenario, a staging
  environment, a toy gateway).

Because both read the same spec and seed, the same world can be run both ways
and the results compared. Disagreement means one of them has a bug, and that
check is valuable on its own. Keep them in this repo together so they cannot
drift apart.

## Vocabulary

| Term | Meaning |
| --- | --- |
| **world** | A seed plus a spec: everything needed to regenerate the population deterministically |
| **party** | An organisation or a person: gateway, merchant, bank, card scheme, consumer, downstream team |
| **relationship** | A directed edge between parties: *X is a customer of Y for product P*. Carries a contract (what Y provides, what X pays, what X does when Y fails) |
| **persona** | Parameterised behaviour for a party: rates, cycles (daily, weekly, payday), retry habits, tolerance for failure |
| **actor** | The runtime instance of a party in the emulator: a small struct with state and a next-wake time |
| **system** | A service a party runs, with its own dependencies. Only present at higher fidelity levels |
| **observer** | The party from whose viewpoint an export is made. Decides who "customers" are |
| **bundle** | A versioned export of a world run for a consumer: spec, registers, observed (degraded) registers, incidents, truth. See `docs/bundle.md` |

## "Customer" is relative to who is looking

For a payment gateway, customers are merchants. For a merchant, customers are
the people buying things. For an issuing bank, customers are cardholders. The
same person is a consumer to the merchant and a cardholder to the bank.

Model this as a **party graph** and make "customer" a query over it rather than
a field on a record:

- An **observer** is chosen at export time.
- **Depth 1** from the observer gives its direct customers (the gateway's
  merchants).
- **Depth 2** gives customers of customers (the shoppers behind those
  merchants), and so on.

Exposure to second-order customers is a real question blast-radius does not
currently model (it has one `exposure_unit` register, flat). This world is the
tool for finding out whether that matters; if it does, blast-radius gains an
optional relationships register. Do not pre-empt that decision here.

## Fidelity levels, per party, behind a fixed interface

The rule that makes mixing levels work: **a party's external interface is
identical at every level**. The gateway must not be able to tell whether the
merchant on the other end is a traffic generator or a full shop with its own
API and thousands of shoppers.

| Level | Upstream parties (merchants, users) | Downstream parties (acquirer, scheme, issuers) |
| --- | --- | --- |
| 0 statistical | Volume curves only; no requests (the generator) | Outcomes drawn from a distribution |
| 1 traffic source | One actor emits a merchant's aggregate traffic at the persona's rate | Stub: fixed latency and error rate |
| 2 actors | Individual consumers as state machines with personas, balances, cards | Mock with state: ledgers, card issuing, declines on insufficient funds |
| 3 systems | The merchant runs a real API; consumers shop through it | Issuer authorises via an emulated scheme |
| 4 internals | The merchant's own internal dependencies are emulated | Full chain: scheme → issuer → core banking |

The world spec carries a **fidelity map**: a default level plus per-party
overrides (everything at 1, merchant 17 at 4, issuer B at 2).

**Projection test.** Once a party can run at two levels, aggregate the higher
level's traffic and check it matches the lower level's. This is what keeps the
cheap levels honest, and it is the test that justifies adding a level at all.

## Emulator architecture

**Actors are data, not goroutines.** A goroutine per user is cheap but a million
sleeping goroutines are still gigabytes, and timing becomes hard to control. An
actor is a struct — persona reference, state, balance, next-wake time — a few
hundred bytes. Millions fit in one process.

**A scheduler** (timer wheel or priority queue keyed by next-wake) pops actors
when they are due; a bounded worker pool performs their I/O over shared
connection pools. Actors never block a worker waiting on time.

**Shard by party** across processes or machines when one process is not
enough. A shard owns whole parties so that intra-party state never crosses a
process boundary.

**Deterministic by construction.** Every actor's random stream is seeded from
`(world seed, party id, actor id)`. The same seed reproduces the same
population and the same *intentions*. Outcomes can still differ because the
infrastructure is real; that difference is the signal.

**Time.** Compression is only possible while nothing real reads the wall clock
(levels 0–2 against mocks). Once a real service is in the loop the emulator
runs in real time. All timestamps UTC everywhere; the same discipline as
blast-radius, for the same reason.

**Personas** are parameterised distributions, not prose. "Teenager who works at
McDonald's" is a persona template: fortnightly income, low balance, small
frequent purchases, high retry tolerance, specific hours. An LLM may help write
persona templates offline; it is never on the request path.

**Go** is the intended language: cheap concurrency, good HTTP client pooling,
and it matches netlab. Nothing in the design requires it.

## The emulator is the oracle

Every actor records intent and outcome: what it tried, when (UTC), value,
whether it succeeded, failed, retried or gave up. Fault injections are recorded
on the same timeline. Together these are exact ground truth from every
viewpoint at once: merchant revenue lost, consumer purchases failed, issuer
declines — per party, per incident.

This is what blast-radius backtests against. A world run with no truth log is
not a fixture.

## Fault injection

Reuse netlab's ideas where they fit: stop a system, cut a link, set a fault.
Add what a payments world needs and netlab does not have:

- a **proxy between parties** that injects latency, error rate and partial
  loss, so `impact_factor`-style partial failures are real rather than
  configured;
- **resource starvation**: a shared component limited or flooded so that it
  starves its other users, which is the failure mode blast-radius's
  `shared_infrastructure` edges exist for;
- **downstream outages**: the scheme or an issuer goes away, to exercise
  exposure that crosses the observer's boundary.

**netlab can host the infrastructure ring.** The observer's own services run as
a netlab scenario; supaverse supplies the population around it. Both projects
stay themselves.

## Hazards

**Card numbers and credentials.** Emulated issuers mint cards only from
reserved test ranges, Luhn-valid but unmistakably synthetic. No real BINs. No
real endpoints anywhere in a world spec; a spec that names a real host is
invalid.

**It will try to eat years.** Every fidelity level is a project. Add a level
only when a backtest shows the level below is missing something, never because
it would be nice. The MVP below is deliberately small.

**Compression lies.** A world run at compressed time against a mock that has
its own timers (keep-alives, retry backoff) produces timings that would not
happen in real time. Record the time mode in every bundle.

**The generator and emulator will drift** unless the projection and
generator-vs-emulator comparisons run in CI from the start.

## Repository shape (proposed)

```
spec/          world spec schema, persona templates, example worlds
gen/           the statistical generator (level 0)
emu/           the emulator: scheduler, actors, workers, sharding
parties/       party kinds and their fidelity-level implementations
faults/        injection: proxy, starvation, stop/cut
truth/         intent/outcome logging and the truth log format
export/        bundle writer: observer + depth → registers, observed, incidents, truth
docs/          bundle.md (the fixture contract), design, ADRs
```

## MVP (the smallest version that earns its keep)

1. World spec + seed + level-0 generator. blast-radius needs this regardless.
2. Level 1 only: ~50 merchant traffic sources against a toy gateway of ~6
   services, stubbed downstreams.
3. Truth logging, one or two faults, bundle export.
4. A blast-radius backtest run against that bundle, with its score.

Levels 2–4, personas with balances, banks and the scheme all come after the
loop world → bundle → backtest → score works end to end.

## Open questions for the kickoff

- Spec format: YAML like netlab's scenario, or something with a real schema
  from day one (CUE, JSON Schema over YAML)?
- Where does the toy gateway live — here, as a reference observer, or in its
  own repo as a netlab scenario?
- How much of a party's contract (what it does when its provider fails) is in
  the spec versus the persona?
- Truth log format: JSONL is simplest; Parquet if volumes get large. Decide
  when the first bundle is too big to commit.
- Should the generator be Go too, or Python next to blast-radius's engine?
  Same-repo-as-emulator argues Go; the projection test is easier if both
  engines share types.
