# The estate export

`estate.json` is one organisation's systems as a monitoring tool sees them:
the nodes it would watch, the journeys its users take through them, the
state each node's own reporter would report over the horizon, and which
journeys really suffered. It is written by

```bash
supaverse estate spec/worlds/vet-clinic.yaml --out estate.json [--seed N]
```

and its consumers never import supaverse code: the file is the whole seam.
The decisions behind it are ADR 0009.

## Mapping

| world spec | estate.json |
|---|---|
| a system of the observer party | a node; a system used by several products is one node |
| a product | a path, seen from where its users enter: the product's `entry` system |
| the entry, and what it reaches through `service_call`, `auth` and `data` edges | the path's `spine`, in topological order: a system before what it calls, ties in spec order |
| what the spine reaches through `shared_infrastructure` edges, and everything that needs in turn | the path's `substrate`, in spec order, never repeating a spine node |
| an edge's `loss` | dropped: the estate has no partial edges. It still shapes `truth` |

An estate is one organisation's: a path that reaches a system of another
party is an error. Every system of the observer must declare `rule` and
`expect_every`; the exporter refuses to guess a threshold.

## Shape

```json
{
  "estate_version": 1,
  "world": "vet-clinic",
  "seed": 20261130,
  "supaverse_version": "0.5.0",
  "horizon": {"start": "2026-11-02T00:00:00Z", "hours": 168},
  "nodes": [
    {"id": "dns", "name": "Internal DNS and DHCP", "config_id": "FMV-SRV-01",
     "host": "dnsmasq.lab.test", "address": "172.28.0.11",
     "rule": {"down_at": 0.5, "degraded_at": null},
     "expect_every": 300}
  ],
  "paths": [
    {"id": "wifi-login", "name": "Wi-Fi login", "spine": ["radius"], "substrate": ["dns"]}
  ],
  "schedule": [
    {"t": "2026-11-04T09:10:00Z", "node": "dns", "state": "down"},
    {"t": "2026-11-04T10:05:00Z", "node": "dns", "state": "up"}
  ],
  "truth": [
    {"id": "inc-0003", "window_start": "2026-11-04T09:10:00Z", "window_end": "2026-11-04T10:05:00Z",
     "failed": ["dns"],
     "paths_impaired": ["wifi-login", "email-out", "email-in", "booking", "domain-login"]}
  ]
}
```

- **`nodes`**, in the party's spec order. `id` is the system id; `config_id`
  is the organisation's asset tag. `host` and `address` are optional and
  omitted when the spec has none: a fallback for matching a monitored host
  to a node. `expect_every` is the reporting interval in seconds.
- **`rule`** is the node's own reporter. With `f` the fraction of the
  node's own requests failing, it says `down` when `f >= down_at`,
  `degraded` when `degraded_at` is set and `f >= degraded_at`, and `up`
  otherwise. `degraded_at: null` means it never says `degraded`; a node is
  never `degraded` by default. A `stop` or `starve` fault is `f = 1`, a
  `degrade` fault its declared `severity`.
- **`paths`**, in the party's product order. `spine` and `substrate` are
  arrays of node ids; `substrate` is `[]` when there is none.
- **`schedule`** is every node-state transition, sorted by `t` then `node`.
  Every node is `up` at `horizon.start`, and only changes appear: two
  windows on one node that touch give one transition, not a return to `up`
  between them. A node's state is its **own** fault only, as a reporter
  checking that one thing would see it; what a failure does to other nodes
  and paths is in `truth`, not here.
- **`truth`** is one entry per incident, sorted by `window_start` then `id`;
  `id` is the spec's incident id. `failed` is the fault's target when its
  rule says anything but `up` (so a degrade below every threshold has
  `failed: []`). `paths_impaired` lists, in path order, every path whose
  entry system's measured failure fraction during the incident is at or
  above that system's `down_at`. The fraction is the world's own
  propagation (`gen.Impair`, the same truth a bundle carries), over every
  edge with its `loss`.
- **All timestamps UTC**, RFC 3339 with `Z`.

**`truth` is the answer key.** A tool being scored reads `nodes`, `paths`
and `schedule` (or reporters driven from it); it must never be handed
`truth`.

## Rules

- **Deterministic.** The same world, seed and supaverse version give a
  byte-identical file: fixed field order, lists in the orders above, no map
  iteration. Nothing in an estate draws from the seed today; it is recorded
  so an estate and a bundle of the same world can be matched.
- **Committed fixtures.** A world with no populations has no customers and
  no bundle; its directory under `bundles/` holds only `estate.json`. The
  test suite regenerates it and compares bytes, as it does bundles. `make
  bundles` writes a bundle for a world with populations and an
  `estate.json` for one without.
- **Nothing real.** A system's `host` must be under the reserved `.test`
  domain and its `address` private (RFC 1918) or documentation (RFC 5737)
  space. Those two fields are the only places the nothing-real lint allows
  a hostname or an address.

## The clinic world

`spec/worlds/vet-clinic.yaml` is a small veterinary clinic: six servers on
one private network and the five journeys its front desk asked to see.

| node | config_id | host | address |
|---|---|---|---|
| dns | FMV-SRV-01 | dnsmasq.lab.test | 172.28.0.11 |
| dc | FMV-SRV-02 | dc.lab.surfactor.test | 172.28.0.10 |
| radius | FMV-SRV-03 | radius.lab.test | 172.28.0.12 |
| mail-out | FMV-SRV-04 | mail.lab.test | 172.28.0.13 |
| mail-in | FMV-SRV-05 | imap.lab.test | 172.28.0.14 |
| booking | FMV-SRV-06 | nginx.lab.test | 172.28.0.15 |

| path | name | spine | substrate |
|---|---|---|---|
| wifi-login | Wi-Fi login | radius | dns |
| email-out | Email out | mail-out | dns |
| email-in | Email in | mail-in | dns |
| booking | Booking page | booking | dns |
| domain-login | Domain login | dc | dns |

RADIUS keeps its own user list and the two mail daemons authenticate
separately, so only domain login needs the domain controller. Every node
declares `down_at: 0.5` and no `degraded_at`. The eight incidents stop DNS
once (every path impaired), stop each other server once (its own path
only), degrade the booking page to 20% (below `down_at`: the node stays
`up` and nothing is impaired) and degrade incoming mail to 80% (`down`,
and email in impaired). The fixture is `bundles/vet-clinic/estate.json`.
