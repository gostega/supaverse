# ADR 0001 — The world spec is YAML, decoded strictly into Go types, validated in one pass

Status: accepted, 2026-10-08 (kickoff).

## Decision
A world is one YAML file (`spec/worlds/*.yaml`). It is decoded with unknown
fields rejected, normalised (defaults, fully qualified references), and
validated by `(*World).Validate`, which reports every problem it finds with
the path to it. `supaverse check` is the gate. A JSON Schema generated from
the Go types is the planned next step so editors validate too; CUE is not
adopted.

## Why
netlab's scenario file is YAML with `compile --check`, and the same person
edits both. Prior art (docs/prior-art.md) says the complaint about YAML is
not the format but the absence of validation until run time (Artillery), and
that a second source of configuration truth breeds precedence confusion (k6).
CUE would give defaults and constraints in one language but is judged
immature. Strict typed decoding gives a real schema from day one without a
new language.

## Consequences
- References are strings `"<party>/<system>"`; inside a party's own blocks the
  party may be omitted and `Normalize` fills it in.
- Ids obey blast-radius's pattern from the start, because they leave this
  repo in registers.
- The "nothing real" rule has a lint: URLs, hostnames, IPs and 13–19 digit
  runs anywhere in a spec are errors. Real organisation names stay a review
  rule; a lint cannot know them.
