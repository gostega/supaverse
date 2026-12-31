# supaverse — design notes

Status: MVP step 1–3 built at the kickoff (2026-10-08): spec, level-0
generator, truth, bundle export, and a first blast-radius run over the toy
bundle (see *First findings*). Decisions taken at the kickoff are ADRs in
`docs/adr/`; the prior-art survey that shaped them is `docs/prior-art.md`.
Sections below marked *decided* point at the ADR.

## What this is

A seedable world generator and emulator. Given a seed and a world spec, it
produces a population of organisations and people, the systems they run, the
relationships between them, and their behaviour over time — and then either
*computes* what that population does (fast, no infrastructure) or *emulates*
it, sending real requests at real or emulated systems.

The first consumer is [blast-radius](https://github.com/TwinVigil/blast-radius),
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

- a **proxy between parties** that injects latency, jitter, bandwidth limits,
  resets and timeouts, with a probability per connection. This is
  Toxiproxy's scope and the prior art says to stop there: with HTTP
  keep-alive a TCP proxy cannot pick *requests*, so request-level partial
  failure (`impact_factor`-style) is a property of the **mock systems**, which
  fail a declared fraction of requests, not of the proxy (ADR 0006);
- **resource starvation**: a shared component limited or flooded so that it
  starves its other users, which is the failure mode blast-radius's
  `shared_infrastructure` edges exist for. It is a fault on the shared
  *target*, not on a link;
- **downstream outages**: the scheme or an issuer goes away, to exercise
  exposure that crosses the observer's boundary.

At level 0 the spec already carries all three as `stop`, `degrade` (a
fraction of the target's requests fail) and `starve` (the target fails for
everyone, naming who flooded it), and the generator propagates them through
the dependency graph (`gen/propagate.go`).

**netlab can host the infrastructure ring.** The observer's own services run as
a netlab scenario; supaverse supplies the population around it. Both projects
stay themselves.

## Hazards

**Card numbers and credentials.** There is no ISO-reserved test BIN range
(docs/prior-art.md); every gateway publishes its own sandbox PANs, and Adyen
requires self-generated ranges to use valid brand BINs. So: emulated issuers
mint Luhn-valid PANs from a small configurable set of *published sandbox*
BINs (Stripe's `424242`/`400000`, the `411111` convention, Mastercard's
sandbox prefixes), encode the intended outcome in the number the way Stripe
does, and the mock issuer is the only thing that ever authorises them, so a
real system rejects them by construction. No real endpoints anywhere in a
world spec; `supaverse check` rejects URLs, hostnames, IPs and card-shaped
digit runs.

**It will try to eat years.** Every fidelity level is a project. Add a level
only when a backtest shows the level below is missing something, never because
it would be nice. The MVP below is deliberately small.

**Compression lies.** A world run at compressed time against a mock that has
its own timers (keep-alives, retry backoff) produces timings that would not
happen in real time. Record the time mode in every bundle.

**The generator and emulator will drift** unless the projection and
generator-vs-emulator comparisons run in CI from the start.

**Determinism leaks through small doors.** Synthea reproduced different ids
for one seed by iterating a hash set; simulation frameworks leak through
transitive dependencies that read the wall clock. The rules that close those
doors are ADR 0004 and are checked by tests, not by memory.

## Repository shape

```
spec/            world spec types, strict loader, validator; spec/worlds/ the example worlds
                 (toy-gateway, tenancy-saas)
gen/             the statistical generator (level 0): streams, propagation, truth
truth/           intent/outcome records and the summary format
export/          bundle writer: observer + depth -> registers, observed, incidents, truth,
                 artifacts (the organisation's documents, ADR 0008);
                 export/schema/blastradius/ the consumer's schemas, vendored and pinned
cmd/supaverse/   the CLI: check, bundle
bundles/         committed fixture bundles, one per example world; regenerated and compared by tests
scripts/         backtest.sh and compare.py: run blast-radius over a bundle, print estimate vs truth
docs/            bundle.md (the fixture contract), prior-art.md, adr/
emu/ parties/ faults/   not yet: levels 1+ (ADR 0006 records the architecture)
```

## MVP (the smallest version that earns its keep)

1. World spec + seed + level-0 generator. **Done.**
2. Level 1 only: ~50 merchant traffic sources against a toy gateway of ~6
   services, stubbed downstreams. **Next.** The toy gateway exists as data
   (ADR 0005); the emulator does not. `spike/level1/` built its loop at the
   smallest size (two merchants, one stub) and agrees with level 0. It also
   showed that a saturated pool sending late records zero loss for a total
   outage, so lateness must gate whether a run may become a fixture. Its
   README has the numbers, which were measured in a cloud sandbox.
3. Truth logging, faults, bundle export. **Done at level 0**: four faults,
   log and summaries, a bundle that validates against blast-radius's schemas.
4. A blast-radius backtest run against that bundle, with its score. **Done.**
   The bundle carries the harness's inputs (`incidents.json`,
   `backtest_tolerance.json`) on both sides, and `make backtest` runs
   blast-radius's own harness over each. Results below.

Levels 2–4, personas with balances, banks and the scheme all come after the
loop world → bundle → backtest → score works end to end.

## First findings (toy world, seed 20261008, blast-radius 519fd88)

Estimate over the perfect registers against truth, by incident:

| Incident | Mechanism | Truth lost | Estimate | Ratio |
| --- | --- | ---: | ---: | ---: |
| inc-0001 auth stop | soft edge 0.65, retries | 6.7M | 20.4M | 3.1× |
| inc-0002 cache starved | shared_infrastructure | 32.9M | 64M | 2.0× |
| inc-0003 ledger stop | hard chain (control) | 22.6M | 22.6M | 1.00× |
| inc-0004 scheme degraded 30% | beyond boundary, partial | 0.8M | 62.9M | 76× |

- The control case reproduces exactly, which is the bar blast-radius's design
  sets before anything else it says is trusted.
- The estimator has no notion of **retries**: a 0.65 edge loses 0.65 of the
  volume in its model and 0.65^(r+1) in the world's. Settled on the bundle's
  side by ADR 0007: the registers carry the outcome after retries.
- The estimator's query is binary ("service X is impaired"); a **partial
  severity** has nowhere to go, so a 30 percent degradation scores as total
  loss. On the degraded registers the same incident scores **zero**, because
  the dropped edge was the one to the scheme, and the report names 47
  parties with loss it never saw. That is the cost of a missing edge,
  measured.
- Ranking of the worst-hit parties is right in every case where the edge
  exists (top-3 overlap 3/3), which is the other half of the declared bar.

**Against the declared tolerance** (3× on totals, each actual top-3 merchant
among the predicted worst-hit, no missed party, five mechanisms;
`spec/worlds/toy-gateway.yaml`), blast-radius's own harness at b418d80 says:

| Side | inc-0005 single_hop | inc-0001 partial | inc-0002 shared_infrastructure | inc-0003 total | inc-0004 boundary, degrade |
| --- | --- | --- | --- | --- | --- |
| registers (answer key) | pass, 1.00× | pass, 1.09× | pass, 1.09× | pass, 1.00× | fail on ranking, 1.11× |
| observed (degraded) | pass, 1.37× | fail, 6.08× | pass, 1.97× | fail on ranking, 1.30× | fail, predicted 0, 47 parties missed |

The first runs scored the auth incident at 3.06× and the degrade at 22.8×
on the answer key. Both were one definitional gap (issue 5): the bundle
wrote the spec's per-attempt `loss` where blast-radius's `impact_factor`
means value lost after retries. The registers now carry the measured
outcome (ADR 0007), and the answer key's totals land within 1.11×.

What the answer key still fails on is the honest residue:

- **Retry habits differ by party.** At a 30% per-attempt failure a
  mid-size retailer that retries twice loses 2.7% of its value, and a larger
  platform that retries three times loses 0.8%. An averaged severity ranks
  them by volume, so the third-worst-hit merchant is wrong. Whether the
  consumer's usage register needs a per-party notion of retry behaviour is
  now a question with a case attached.

Everything else in the table is data quality, which is what `observed/` is
for: a missing impact factor defaulting to total loss, a dropped edge
hiding an incident, a ten-hour window shift moving the ranking.

inc-0005, a half-hour stop of the API edge itself, is the one-hop control
blast-radius's own design asks for first: it reproduces exactly on the
answer key, and on the degraded side only the shifted window moves it.

## The second world: a multi-tenant SaaS platform

`spec/worlds/tenancy-saas.yaml` (issue 3) is deliberately not payments:
forty tenants rather than merchants, `request_count` rather than currency,
volume exported in **daily** buckets (`horizon.bucket_hours: 24`), an
identity provider as the external boundary, a job queue and a shared
database as shared infrastructure, a tier-1 billing run that depends on a
scheduler and a secret store the stated framework never ranks, and a degrade
inside the observer's boundary. Same declared bar as the toy world.

| Side | single_hop gateway | partial search degrade | shared_infrastructure queue | total database | boundary identity provider | total secret store |
| --- | --- | --- | --- | --- | --- | --- |
| registers, hourly control | pass, 1.00× | fail on ranking, 2.62× under | fail on ranking, 1.09× | pass, 1.00× | fail on ranking, 1.02× | pass, 1.00× |
| registers (daily) | pass, 1.50× under | fail, 3.98× under | fail on ranking, 1.58× under | fail on ranking, 1.47× under | fail on ranking, 1.38× under | pass, 1.42× under |
| observed (daily) | pass, 1.50× under | fail, 16× over | fail, 8.4× over | fail on ranking | fail, predicted 0 | fail, predicted 0 |

The hourly control is the same world and seed with `bucket_hours` removed,
so the only difference from the committed bundle is how volume is
bucketed. Reproduce it by deleting that line from a copy of the spec,
`supaverse bundle` into a scratch directory, and `scripts/backtest.sh` over
it. Comparing the first two rows separates what the daily buckets cost from
what the estimator's model costs regardless of them.

What it shows that the toy world could not:

- **Daily buckets cost the total outages 1.4× to 1.5×, and only that.**
  The estimator spreads a day's volume evenly across 24 hours; the incidents
  fall in the European working day, where tenants run at roughly 1.5× their
  daily average. With hourly volume the same outages land at 1.00× to
  1.02×. The buckets also break one ranking (the database outage, fixed by
  hourly volume), because daily totals hide when each tenant's traffic
  happens.
- **Averaged post-retry fractions do not chain, and retry habits differ.**
  The search degrade reaches tenants through a soft edge, so the estimator
  multiplies two measured fractions (the degrade's severity and the edge's
  factor), each averaged over tenants with one to four retries. Tenants who
  retry once lose far more than the product of averages says: 2.62× low
  with hourly volume, 3.98× with the bucket effect on top. The job-queue and
  identity-provider rankings fail the same way with perfect hourly data:
  each sits behind one soft edge (0.5 and 0.9) and one averaged factor. That
  is the toy world's retry residue (*First findings*) in a second world, so
  whether blast-radius's usage register needs a per-party notion of retry
  behaviour is now a two-world question.
- **A one-hour timezone slip is invisible on daily buckets.** The world's
  `shift_incident` moves every recorded window by an hour, and on totals the
  observed side predicts exactly what the answer key does (701,541 for the
  gateway stop): a pro-rata estimator over daily volume only notices a shift
  that moves a window across midnight, and none of these does. An
  organisation whose warehouse keeps daily totals cannot be hurt by a
  timezone mistake in its incident records, and cannot detect one either.
- **One dropped edge can hide two incidents.** The degradation that removed
  the gateway's dependency on the session service took both the identity
  provider outage and the secret-store outage off the estimator's graph:
  predicted zero for both, every tenant missed.
- **Derivation finds the unglamorous tier-1 services.** blast-radius's tier
  derivation puts the scheduler and the secret store at tier 1 (unlisted in
  the framework) and the job queue at tier 1 (stated 3).

## Open questions, as decided at the kickoff

- Spec format: YAML, strict typed decoding, validator; JSON Schema export
  later; not CUE. **ADR 0001.**
- Where the toy gateway lives: here, as data in the world spec; as a netlab
  scenario when a level needs it to run. **ADR 0005.**
- Contract versus persona: contract is structure (who, what, fallback),
  persona is rates. **ADR 0005.**
- Truth log format: JSONL, aggregated per party-product-hour at level 0;
  gzip and per-party sharding when a bundle is first too big. **ADR 0003.**
- Generator language: Go, same module as the emulator. **ADR 0002.**

Still open:

- Concurrent incidents: the generator does not yet attribute a loss between
  two overlapping windows; the spec forbids overlap until it does.
- Depth 2: consumers as parties (level 2) are what make "customers of
  customers" a real query; today every generated party is depth 1.
- Where the volume register comes from in a real organisation: *attempted*
  value (what this bundle writes) or *settled* (which an outage reduces, so a
  retrospective estimate built on it under-counts). The toy world's metric is
  named `attempted_value_minor_units` to keep the choice visible.
