# ADR 0008 — artifacts/ holds the organisation's own documents, written from the observed view

Status: accepted, 2026-11-27. Settles issue 4 (first cut).

## Decision
A bundle gains `artifacts/`: the documents an adopter at a real company is
handed in place of registers. The exporter writes them from the same world
and seed, from the **observed** view, never the answer key, with the
three exceptions under *Why*:

| Path | What it is | What it inherits from observed/ |
| --- | --- | --- |
| `severity.md` | the severity framework as stated: processes with tiers, the services it ranks directly | `critical_processes`, `stated_service_tiers`; nothing about shared infrastructure, because the framework says nothing |
| `wiki/<team>.md` | one page per owning team: its services, what each depends on, a measured impact where there is one | dropped edges are missing; an edge whose impact factor was lost says "impact not measured"; "last reviewed" is the skewed verification date |
| `pirs/<incident>.md` | one post-incident review per incident: window, the per-attempt failure share monitoring saw, the reconciled total, the three worst-hit customers | the window is written as the organisation recorded it, so a `shift_incident` mistake is in the document, under a local-time label |
| `chat/<incident>.md` | the incident channel: an "about 3am", a declared time, a recovery call | the same recorded window; one incident's channel calls recovery ten minutes after its review does |
| `config/provisioning.csv` | which customers are enabled for which products | the evidence a provisioned-only usage row rests on |
| `README.md` | where things are | |

Rules: every artifact is a function of the spec, the seed and the observed
view (byte-stable, ADR 0004); no artifact names a register id `observed/`
does not contain; every artifact passes the nothing-real lint
(`spec.LintText`) before the bundle is written. A party's
`utc_offset_hours` sets how its people write times; data stays UTC. With
a `shift_incident` in play the documents carry the mistake: a shift of
minus the party's offset is UTC clock times written under the local label,
any other shift is local clock times labelled UTC. Either way, a reader who
converts a document's times by its own label gets the observed window.
Wording comes from the spec (the observer's main product and its entry
system, the customer population's kind, the metric id), never from one
domain's vocabulary.

## Why
blast-radius's bootstrap stages 3–7 (services, dependencies, usage, volume,
incidents) are meant to be written against an organisation's documents, and
an adopter field test that starts from `observed/` skips discovery entirely.
Generating the documents is world generation, so it belongs here, and
deriving them from the observed view keeps the truth known: every gap in a
document is a named degradation.

The PIR quotes two figures on purpose: the share of requests failing (per
attempt, what monitoring shows) and the reconciled value lost (after
retries, what the register wants, ADR 0007). Telling them apart is the step
adopters most often get wrong.

Those two figures and the worst-hit names are the deliberate exceptions to
"never the answer key": an organisation knows them after an incident
whether or not its registers are right. The monitoring share is computed on
the world's true graph, so the review of an incident behind a dropped edge
quotes failures the wiki cannot explain, which is how an adopter should find
the edge. None of the three is a register value: the share is per attempt
and the register's factor is after retries, and
`TestReviewShareIsNotTheRegisterFactor` keeps a later change from turning a
review into a copy of the answer key.

## Consequences
- First cut: one PIR shape, one chat shape, no prose variation, no stale
  pages beyond what the degradations already imply. Variety is a later,
  seeded choice per document, not a template change.
- The provisioning export lists exactly the products each party takes; it
  carries no stale rows yet, because no degradation asks for them.
- A consumer that reads artifacts must still be scored against `truth/`;
  the reconciled total in a PIR is rounded to two significant figures, as a
  reconciled figure would be.
