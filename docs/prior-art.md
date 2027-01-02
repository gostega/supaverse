# Prior art

Surveyed 2026-10-08 at the kickoff, before anything was built, so that the
design borrows what is already solved and avoids what is already known to go
wrong. Each family: what it is, what to copy, what its issue history teaches.
The last section is what supaverse did about it. URLs are the evidence; where
a claim could not be verified it is marked.

## Load and traffic generators

**k6** (Grafana). One JS runtime per virtual user (VU). Memory per VU is the
ceiling: tracking issue [#1167](https://github.com/grafana/k6/issues/1167)
measured ~1.7 MB/VU without core-js and ~9.6 MB/VU with it bundled; a forum
estimate is ~5 MB/VU, ~80 GB for 16k VUs
([forum](https://community.grafana.com/t/resource-consumption-on-high-load-test/99379)).
k6 names the two workload models explicitly, closed (`constant-vus`) and open
(`constant-arrival-rate`)
([open-vs-closed](https://grafana.com/docs/k6/latest/using-k6/scenarios/concepts/open-vs-closed/)).
Its open executors pre-size a VU pool; when none is free the iteration is
*dropped* and counted in `dropped_iterations`, and growing the pool mid-run
"can overload the load generator and skew results"
([arrival-rate-vu-allocation](https://github.com/grafana/k6-docs/blob/main/docs/sources/k6/next/using-k6/scenarios/concepts/arrival-rate-vu-allocation.md)).
Its JSON Lines output writes every data point and hit "file too large" at
63k VUs; the advice was gzip, CSV or aggregate
([forum](https://community.grafana.com/t/manage-big-json-size-from-k6-output/98468)).
Config in JS plus a JSON file gives precedence confusion
([forum](https://community.grafana.com/t/scenario-config-file/99081)).
*Copy:* open and closed as explicit executors; dropped iterations as a
first-class saturation metric; pre-allocate rather than grow.

**Locust.** One gevent greenlet per user; "thousands or even tens of
thousands" per process while request rate is modest; ~4k req/s/core
([running-distributed](https://github.com/locustio/locust/blob/master/docs/running-distributed.rst),
[increase-performance](https://github.com/locustio/locust/blob/master/docs/increase-performance.rst)).
The model is closed: pacing "can only constrain the throughput, not launch
new Users to reach the target"
([wait-time docs](https://locust.readthedocs.io/en/2.19.0/writing-a-locustfile.html)).
Any blocking non-gevent call stalls the whole worker
([FAQ](https://github.com/locustio/locust/wiki/FAQ)).
*Lesson:* coroutines per user are cheap until the I/O library blocks; pacing
is not an arrival rate.

**Gatling.** `injectOpen` vs `injectClosed`
([injection](https://docs.gatling.io/concepts/injection/)). 3.12 dropped
Akka for plain singletons, an executor and an MPSC queue: "Gatling used only
a small part of it"
([3.12 notes](https://docs.gatling.io/release-notes/gatling/whats-new/3.12/)).
Open-model pitfall: it "creates upfront all the users it needs for the whole
test", so 150 users/s for two days is 25M user objects in heap
([forum](https://community.gatling.io/t/2-0-0-rc2-increasing-heap-size-issue/1304));
long throttled runs leak to OOM
([forum](https://community.gatling.io/t/throttle-dont-dispose-users-along-the-time-which-cause-issues-with-memory-along-the-time/6021)).
*Lesson:* never materialise future arrivals; generate them lazily from the
schedule.

**wrk2 and coordinated omission.** wrk2 measures latency from when a request
*should* have been sent, with HdrHistogram; in its README example a 1.4 s
stall gives p99 of 1.27 s corrected against 6 ms uncorrected
([README](https://raw.githubusercontent.com/giltene/wrk2/master/README.md);
[Tene](https://qconsf.com/sf2012/dl/qcon-sanfran-2012/slides/GilTene_HowNotToMeasureLatency.pdf)).
**Vegeta** (Go) is open-loop by rate with workers growing to `-max-workers`;
"actual request rate can vary slightly due to things like garbage collection"
([README](https://raw.githubusercontent.com/tsenart/vegeta/master/README.md)).
**Artillery** (YAML, `arrivalRate`) grows VUs without bound against a slow
target ([#721](https://github.com/artilleryio/artillery/issues/721)) and hit
2 GB RSS for 3 VUs through a pool misconfiguration
([#403](https://github.com/artilleryio/artillery/issues/403)); complex flows
outgrow its YAML into JS processors. **Tsung** (Erlang) claims thousands per
CPU, tens of thousands distributed, not millions
([features](https://tsung.readthedocs.io/en/latest/features.html)).

## Discrete-event and agent-based simulation; timer wheels

SimPy's event list was a Python list and the paired event objects per
resource interaction are its cost ([Matloff](https://www.cs.ucdavis.edu/~matloff/SimSym.pdf));
Mesa 3 removed its schedulers for `AgentSet.shuffle_do`
([v3.0.0a3](https://zenodo.org/records/13619765)); NetLogo studies run ~10k
agents ([scitepress](https://www.scitepress.org/PublishedPapers/2024/127688)).
None targets millions of actors; all confirm per-actor objects and a heap
operation per event are the bottleneck.

Timing wheels: Varghese & Lauck give O(1) start/stop; hashed wheels keep a
rounds counter; hierarchical wheels nest units
([Morning Paper](https://blog.acolyer.org/2015/11/23/hashed-and-hierarchical-timing-wheels/)).
Kafka's purgatory: O(1) insert/delete, doubly linked bucket lists, and a clock
driven by a DelayQueue so the thread wakes only when a non-empty bucket is due
([Confluent](https://www.confluent.io/blog/apache-kafka-purgatory-hierarchical-timing-wheels/)).
Netty's `HashedWheelTimer`: a 1 ms tick burns a core
([pulsar#6414](https://github.com/apache/pulsar/issues/6414)); many instances
leak threads ([ISPN-1611](https://issues.redhat.com/browse/ISPN-1611));
cancelled entries holding payloads caused OOM until Spark kept an id plus a
weak reference
([SPARK-4393](https://gitlab-beta.engr.illinois.edu/cs525-sp18-g07/spark/-/commit/7850e0c707affd5eafd570fb43716753396cf479)).
Go's runtime uses per-P 4-ary timer heaps and purges deleted timers lazily
at a quarter of the heap; 1.23 changed timer channel semantics
([time.go](https://go.googlesource.com/go/+/HEAD/src/runtime/time.go);
[Go123Timer](https://go.dev/wiki/Go123Timer)).

## Deterministic simulation testing

FoundationDB runs a whole cluster in one process on Flow with simulated time
stepped synchronously; `DeterministicRandom` is a seeded mt19937_64
([testing.rst](https://raw.githubusercontent.com/apple/foundationdb/main/documentation/sphinx/source/testing.rst)).
TigerBeetle's VOPR is deterministic from (seed, git commit) with clock,
network and disk stubbed, and hash-chains state transitions
([docs](https://docs.tigerbeetle.com/about/vopr)). Antithesis does it at the
hypervisor because retrofitting is "far too complex"
([FreeBSD Foundation](https://freebsdfoundation.org/antithesis-pioneering-deterministic-hypervisors-with-freebsd-and-bhyve/)).
turmoil and madsim show where determinism leaks: transitive dependencies
reading `Instant`, `getrandom`, `quanta`; every RNG, including the one inside
`select!`, must be seeded
([turmoil](https://tokio.rs/blog/2023-01-03-announcing-turmoil);
[madsim](https://github.com/madsim-rs/madsim)).

## Fault injection

**Toxiproxy** (Shopify) is a TCP proxy for test and CI: latency with jitter,
bandwidth, slow close, timeout (hold forever), reset, slicer, limit data;
`toxicity` is a probability applied *per connection*; "down" is disabling the
proxy; reconfiguring drops connections; ephemeral-range ports flake
([README](https://github.com/Shopify/toxiproxy/blob/master/README.md)). With
HTTP keep-alive a per-connection roll applies to every request on the
connection, so request-level partial loss is not expressible at TCP (our
inference). Netflix's FIT and ChAP inject only two fault types, *fail* and
*add latency*, on the grounds that most bad pushes look like errors and most
exhaustion looks like slowness ([ChAP](https://arxiv.org/pdf/1702.05849)).
Chaos Mesh warns that a controller lost mid-injection cannot restore the
network ([docs](https://chaos-mesh.org/docs/simulate-network-chaos-on-kubernetes/)).

## Synthetic populations and data generators

**Synthea**: reproducing a dataset needs the same seed, reference date, end
date, clinician seed, history length and commit; multithreading changes
export order; iterating Java `Set`s produced different ids for the same seed
([#1236](https://github.com/synthetichealth/synthea/issues/1236), fixed in
[#1237](https://github.com/synthetichealth/synthea/pull/1237);
[wiki](https://github.com/synthetichealth/synthea/wiki/Recreating-a-Dataset)).
**TPC-H dbgen**: a separate RNG stream per column with jump-ahead, and
variable-length columns track draws consumed, so chunked output byte-matches
a single run ([speed_seed.c](https://apache.googlesource.com/hawq/+/master/tools/tpch/speed_seed.c));
TPC-DS uses a table/column/row seed hierarchy so any row is regenerable
alone ([TPCTC](https://www.tpc.org/tpctc/tpctc2010/TPCTC2010-04.pdf)).
**PaySim** (MASON) is criticised for transactions not tied to persistent
agents ([arXiv](https://arxiv.org/pdf/2309.03470)); **AMLSim** seeds via
`conf.json` and ships CSV with a schema ([README](https://github.com/IBM/AMLSim)).
**Faker** maintainers: value-pinned seeded tests "are bound to fail when the
randomization engine changes" ([FakerPHP#125](https://github-redirect.dependabot.com/FakerPHP/Faker/issues/125)).

## Payments harnesses and toy targets

jPOS has a typed client simulator against a jCard issuer
([blog](https://jpos.org/blog/clientsim-demo)); isosim is a Go ISO 8583
server/client ([wiki](https://github.com/rkbalgi/isosim/wiki)). Google's
Online Boutique ships a Locust `FastHttpUser` with weighted tasks and
`between(1,10)` waits
([locustfile](https://raw.githubusercontent.com/GoogleCloudPlatform/microservices-demo/main/src/loadgenerator/locustfile.py));
DeathStarBench bundles wrk2 with Lua. **Test cards**: there is no ISO
reserved test BIN range. Stripe publishes sandbox PANs with outcome encoded
in the number (`4242…` success, `4000 0000 0000 0002` decline)
([Stripe](https://docs.stripe.com/testing)); Adyen's work only on its test
platform and self-generated ranges must use *valid* brand BINs and pass Luhn
([Adyen](https://docs.adyen.com/development-resources/testing/create-test-cards));
`4111 1111 1111 1111` is a convention with no documented owner.

## Spec languages and per-actor RNG

YAML with a published schema is what Artillery and Chaos Mesh chose; the
complaint when validation is missing is that a file's validity is unknown
until it runs. CUE unifies schema, defaults and values but is judged immature
([devclass](https://devclass.com/2022/01/12/cue-language/)).

Random123 (SC11) derives streams as `f(counter, key)`, giving 2^64
independent streams with no coordination
([paper](https://users.cs.utah.edu/~hari/teaching/bigdata/random123sc11.pdf));
NumPy's `SeedSequence` hashes (entropy, spawn key) so adjacent seeds do not
give similar streams ([numpy](https://numpy.org/doc/1.23/reference/random/parallel.html)).
Go's `math/rand/v2` PCG has 16 bytes of state; ChaCha8's output is golden-
tested "to make sure algorithm never changes", but the distribution helpers
are not under that promise ([randv2](https://raw.githubusercontent.com/golang/website/master/_content/blog/randv2.md)).

## What supaverse did about it

Done at the kickoff:

- **Streams are hash-derived per attribute** (`gen/rng.go`): SHA-256 of
  (seed, population, party, attribute) seeds a PCG; uniform and normal are
  our own code over `Uint64`, so the sequence depends on PCG alone. Adding an
  attribute or a party never reshuffles another (TPC-H, SeedSequence). A
  golden test pins the stream; `internal/version` is bumped when it changes
  (Faker's advice, Go's ChaCha8 practice). ADR 0004.
- **No unsorted map iteration** in anything that reaches a file (Synthea
  #1237); `go vet` plus review.
- **Truth log is JSONL, aggregated per party-product-hour at level 0**, and
  the committed bundle is the small toy world; large bundles are regenerated
  from seed and version, never committed (k6's file-too-large, Synthea's
  regenerate-don't-store). Gzip and per-party sharding are the agreed next
  steps when a bundle is first too big (docs/bundle.md).
- **YAML with strict typed decoding and a validator that reports every
  problem with its path** (Artillery's complaint, netlab's `compile --check`).
  A JSON Schema export is planned so editors can validate too. ADR 0001.
- **Test cards**: the design no longer speaks of a reserved range. Emulated
  issuers will mint Luhn-valid PANs from a configurable set of published
  sandbox BINs, with outcome encoded Stripe-style, and the mock issuer is the
  only thing that will ever authorise them (docs/design.md hazards).

Carried into the emulator design, not yet built (ADR 0006):

- Hierarchical timing wheel, bucket lists hold actor ids not payloads, lazy
  purge of cancelled entries, tick resolution set by the domain (seconds).
- Open-loop by construction: fire at the planned time, record planned and
  actual send time, and make the late-intent policy (send late, drop and
  count, or queue) an explicit persona field; a bounded worker pool is only
  honest if every unstarted intent is logged.
- A `Clock` interface everywhere and a lint for `time.Now`; log virtual and
  wall time per record once real I/O is in the loop.
- The inter-party proxy does what Toxiproxy does at TCP and no more;
  request-level partial failure lives in the mock systems; resource
  starvation is a target fault, not a link fault.
