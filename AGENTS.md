# AGENTS.md — supaverse

supaverse is **a seedable world generator and emulator**: from a seed and a
spec it produces organisations, people, the systems they run, the
relationships between them and their behaviour over time, then either
computes what that population does (the generator) or emulates it with real
requests against real or emulated systems (the emulator). Its first consumer
is blast-radius, which needs worlds with known ground truth; the world is the
product.

`CLAUDE.md` is a symlink to this file.

## Status

Proposal only. Nothing is built. The kickoff session should read the design,
challenge it, decide the open questions, and start the MVP.

## Read in this order

1. `DESIGN.md` — the idea, the decisions and their reasoning, the fidelity
   levels, the MVP, the open questions.
2. `docs/bundle.md` — the fixture contract with consumers. blast-radius reads
   bundles and nothing else from here.
3. Siblings: [blast-radius](https://github.com/gostega/blast-radius)
   (`docs/DESIGN.md`, `schema/`) is what bundles must satisfy;
   [netlab](https://github.com/gostega/netlab) is the pattern for faults
   (stop, cut, set) and may host the infrastructure ring.

## Rules that should not drift

- **One spec, two engines.** The generator and the emulator read the same
  world spec and seed. They live in this repo together and are compared in CI.
- **A party's interface is identical at every fidelity level.** A consumer of
  a party cannot tell what level it runs at.
- **Deterministic intentions.** Every random stream is seeded from
  `(world seed, party id, actor id)`. Outcomes may differ; intentions never do.
- **Actors are data, not goroutines.** A scheduler pops due actors; a bounded
  worker pool does their I/O.
- **The emulator is the oracle.** No truth log, no fixture.
- **All timestamps UTC** with an explicit offset.
- **Nothing real.** No real endpoints, BINs, card numbers, names of real
  organisations in any spec or bundle. Cards come from reserved test ranges.
- **Add a fidelity level only when a backtest shows the one below is missing
  something.**

## Conventions (proposed, confirm at kickoff)

- Go, module `github.com/gostega/supaverse`; errors over panics; scoped commit
  subjects (`gen: …`, `emu: …`, `spec: …`, `export: …`, `docs: …`).
- Commit locally; never push unasked. Stage explicit paths.
