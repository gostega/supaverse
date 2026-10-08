# supaverse

A dynamic, seedable world generator for massive emulation of complex systems.

Given a seed and a world spec, supaverse produces organisations, people, the
systems they run, the relationships between them and their behaviour over time.
It can then **compute** what that population does (fast, no infrastructure) or
**emulate** it, with real requests from emulated parties — one process standing
in for thousands of merchants, users, banks — against real or emulated systems.
Every run records intent and outcome, so the world is also its own oracle.

The first consumer is [blast-radius](https://github.com/gostega/blast-radius),
which needs worlds with known ground truth to test its exposure model against.
The contract between them is the [world bundle](docs/bundle.md).

Status: design proposal, nothing built. Start with `DESIGN.md`, then
`docs/bundle.md`. `AGENTS.md` is the agent handoff.
