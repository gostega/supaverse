# Spike: level 1, one traffic source per merchant against a stubbed edge

**Question.** Can the emulator's level 1 be built the way ADR 0006 proposes,
and does it agree with the level-0 generator? This spike tests the design on
the smallest real case. It emulates two toy-world merchants for the four
hours around `inc-0001` (auth down, a 0.65 per-attempt failure at the API
edge). Each is a level-1 traffic source sending real HTTP requests at a
loopback stub of the edge.

```bash
go run ./spike/level1                                   # m-0020 and m-0026, 64 workers, 2 ms stub, 3600x
go run ./spike/level1 -salt b                           # the same run on independent draws
go run ./spike/level1 -workers 4 -latency 20ms -policy late   # a saturated pool, sending late
go run ./spike/level1 -workers 4 -latency 20ms -policy drop   # the same, dropping
go run ./spike/level1 -units m-0022                     # a merchant with a failover (keeps 0.5)
go run ./spike/level1 -units m-0022 -no-fallback        # the same, failover ignored: the verdict must flag it
go run ./spike/level1 -log /tmp/l1.jsonl                # per-intent truth records (truth.Record, Count 1, Actor set)
```

## Where these numbers come from

The spike ran in a cloud sandbox container: 4 shared vCPUs, Go 1.24.7 on
linux/amd64, loopback HTTP only, and nothing else measured about the host.
It is not representative hardware, so read the results in two groups:

- **Design-level and expected to hold anywhere:**
  - emulated retries match level 0's `p^(r+1)` while the pool keeps up;
  - sending late under saturation hides an outage;
  - `drop` keeps the shares honest but loses volume;
  - outcomes are deterministic from per-attempt streams.
- **Measured here and not to be reused as constants:**
  - the lateness figures (under 30 virtual seconds at 3600x, 16 minutes at
    36000x);
  - where the compression ceiling sits;
  - how many workers and how much stub latency saturate the pool;
  - the wall times.

  These depend on CPU count, timer resolution, scheduler noise and network
  stack. Rerun the commands below on the machine level 1 is built on before
  choosing a lateness bound or a default compression.

## What it built

- **One virtual clock** (`Clock`), x times wall time. Nothing else reads
  the wall clock.
- **Intents are data.** A min-heap of planned intents, popped when due and
  handed to a bounded worker pool over an unbuffered channel. The scheduler
  never waits for a response (open loop). A send that finds every worker
  busy follows the policy, `late` or `drop`, and either way it is recorded.
- **Level 0 sets the plan.** Each hour gets exactly level 0's intent count
  and value. Arrival times are uniform inside the hour, drawn from a
  per-merchant, per-hour stream (a Poisson process conditioned on its
  count). The projection test is therefore exact by construction (diff 0
  in every run).
- **The stub decides each attempt from its own stream**:
  `NewStream(seed, "level1", salt, "stub", intent, attempt)`. Outcomes
  therefore do not depend on goroutine scheduling. The stub fails during the
  window by the virtual send time the request carries. The one exception is
  an attempt sent within jitter of a window edge, which can land on either
  side from run to run.
- Retries are immediate, with no backoff, as the level-0 model assumes.
- **A party's failover is modelled.** An intent that failed every attempt
  goes to the party's second gateway (a stub path that is never impaired)
  with probability `keeps`, drawn from the intent's own stream. This is the
  same contract level 0 applies as a share of the failing volume.
- **The verdict is level 1 against level 0's own per-unit truth** (`lost /
  intended` from `truth.Summary`). The closed form `p^(r+1)(1−keeps)` is
  shown beside it for reference, never as the verdict.

## What it found

**1. With the pool keeping up, level 1 agrees with level 0.** At 3600x
with 64 workers and a 2 ms stub, the six independent runs (`-salt a` to
`f`) give these lost shares of value intended inside the window:

| Merchant | Retries | Level 0 | Level 1, six runs | p^(r+1) | z per run |
| --- | ---: | ---: | --- | ---: | --- |
| m-0020 mid-retailer | 2 | 0.276 | 0.225, 0.314, 0.316, 0.264, 0.291, 0.267 | 0.275 | −2.2, +1.8, +1.8, −0.5, +0.7, −0.3 |
| m-0026 large-platform | 3 | 0.178 | 0.181, 0.163, 0.192, 0.156, 0.194, 0.187 | 0.179 | +0.2, −0.9, +0.8, −1.3, +0.9, +0.5 |

The scatter is binomial (mean z 0.2 and 0.0), so the generator's `p^(r+1)` is
what real retries against a failing endpoint produce. These six runs were
judged against the formula. That coincides with level 0 only because
neither merchant has a failover; finding 5 is what that missed. The per-merchant
retry residue in docs/design.md (*First findings*) also shows up under
emulation: the platform that retries three times loses a third less than
the retailer that retries twice. The first emulated result is a
confirmation, which is what the oracle is for before it can be trusted to
disagree.

**2. A saturated pool that sends late hides the outage.** With 4 workers
and a 20 ms stub, `late` falls 21 virtual hours behind. Every intent
planned inside the 45-minute window is sent long after it closes, so the
run records **zero loss** for a total auth outage (z −12 and −10). The
projection still holds, since every intent was sent, so a volume check
alone would pass this run. This is wrk2's coordinated omission reproduced
on our own design.

**3. Dropping keeps the shares honest and loses the volume.** The same
saturation under `drop` sends 648 of the 4,743 intents (14%). The lost
share of those it sent is right (0.200 and 0.176), but the volume that
reached the stub is 86% short of the plan. The spike's projection line
still counts dropped intents as intended, so the gap shows only in the
`dropped` count. A real build must check the projection against what was
sent.

**4. Compression has a ceiling set by I/O.** At 36000x the same 64 workers
fall up to 16 virtual minutes behind. The in-window counts then drift 10%
low and the lost share with them. At 3600x the lateness stays under 30
virtual seconds, from sleep jitter. A real request's latency is multiplied
by x in virtual time: a 20 ms request at 3600x takes 72 virtual seconds,
which is long against a 30-minute window.

**5. Judged against the formula, a real disagreement reads as agreement.**
The first version modelled no failover and scored itself against
`p^(r+1)`. m-0022, a large platform whose failover keeps half its failing
volume, then lost twice what level 0 says (0.179 against 0.089), and the
verdict read z +0.04. Judged against level 0's per-unit truth, the same
run reads z +9.1 (`-no-fallback` reproduces it). With the failover
modelled, m-0022 lands at 0.082 against 0.089 (z −0.7).

## What it decided

- **ADR 0006's architecture works as proposed** at this size: one clock, a
  scheduler over data, a bounded pool, open loop, and per-attempt streams
  for determinism. Level 1 should be built this way. A heap is enough for
  thousands of intents. The timing wheel stays the plan for millions, and
  this spike says nothing about it.
- **Lateness must gate the fixture, not just be logged.** A level-1 run
  whose worst lateness exceeds a bound is not a valid oracle, and the
  bundle writer must refuse it. The bound is a small fraction of the
  shortest incident window in the spec: 1% of 30 minutes is 18 s. Without
  the gate, finding 2 shows the emulator can confidently report that an
  outage cost nothing. The same goes for a `drop` run whose dropped share
  breaks the projection.
- **The run chooses its compression from the I/O.** Level 1 should derive x
  from the measured request latency and the bound above. It should not take
  x as a free parameter, and it should record the x it used in the bundle.
- **The oracle comparison is level 1 against level 0's truth, per unit.**
  Never compare with a closed form one of the two engines also uses;
  only the per-unit truth can catch the engines disagreeing, which is what
  docs/design.md says the comparison is for.
- **The per-intent log is the truth contract at level 1.** `t` is the
  planned time and attributes the intent to an incident, as level 0 does.
  `sent` is when the first attempt left, and outcomes are `ok`, `failed`,
  `recovered` or `dropped` (`docs/bundle.md`, `truth.OutcomeDropped`).
  In the saturated `late` run the log still tags every in-window intent
  with the incident, and their `sent` times show how late they were.
- **Retry timing is a persona field level 1 needs and level 0 does not
  have.** Immediate retries agree with level 0. Backoff would move retries
  out of short windows and lower the loss. That is a place where the
  emulator could legitimately disagree with the generator, and the next
  thing worth testing. Even without backoff, a 2 ms attempt at 3600x takes
  about 7 virtual seconds, so later retries for an intent planned just
  before the window ends can land outside it. Level 0 puts every retry at
  one instant. That is a small, systematic disagreement at window edges,
  separate from the backoff question.

## What is not covered

Only one product, three merchants, one stop fault and a stub with fixed
latency are exercised. There is no Toxiproxy-shaped proxy, no netlab
scenario and no HdrHistogram logs. The truth log is written but nothing
reads it yet. This is a spike: nothing outside `spike/` depends on it.
