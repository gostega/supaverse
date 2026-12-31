# ADR 0002 — One Go module; the generator and the emulator share the spec, the run and the truth types

Status: accepted, 2026-10-08 (kickoff).

## Decision
Both engines are Go, in `github.com/gostega/supaverse`. `gen` (level 0) is
built; `emu` (levels 1+) is not. Both produce a `gen.Run`-shaped result
(population, per-bucket volume, truth summaries, truth records) that `export`
turns into a bundle, so the projection test and the generator-vs-emulator
comparison are a `DeepEqual`, not a format conversion.

## Why
docs/design.md's open question was Go for both or Python for the generator beside
blast-radius's engine. blast-radius reads bundles and nothing else, so the
generator's language is invisible to it. Shared types make the comparison in
CI cheap, and one module cannot drift from itself.

## Consequences
- `go.mod` floor is the toolchain available where it is built (1.24 today).
- Dependencies: `gopkg.in/yaml.v3` and `santhosh-tekuri/jsonschema/v6` only.
- `gen.Generate` refuses a world whose fidelity map asks for a level that does
  not exist, by name, rather than silently running it at 0.
