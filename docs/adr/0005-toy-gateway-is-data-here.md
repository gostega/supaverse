# ADR 0005 — The toy gateway lives in this repo as data; contracts are structure, personas are rates

Status: accepted, 2026-10-08 (kickoff).

## Decision
The reference observer is `spec/worlds/toy-gateway.yaml`: a party with six
systems, a dependency graph, products, a severity framework and stated tiers,
plus a card scheme beyond its boundary. At level 0 it is data only. When a
level needs it to run, it becomes a netlab scenario in netlab's repo and this
spec references it; the world spec stays the single description of who is who.

The open question "how much of a party's contract is in the spec versus the
persona" is settled as: the **relationship/contract carries structure** (who
provides what to whom, what happens when the provider fails: the `fallback`
rules on a population), the **persona carries rates** (volume, ticket, curve,
retries, noise).

## Why
A gateway that lives only in another repo cannot be checked by `supaverse
check`, and the bundle's registers are derived from it. Splitting structure
from rates keeps personas reusable across worlds and keeps the failover
arrangement, which is a fact about a relationship, out of a behaviour
template.

## Consequences
- `registers/` for the toy world is derived, not hand-written; changing the
  gateway means editing the spec and regenerating.
- The toy world's five incidents are chosen to match the mechanisms
  blast-radius's own tests name (a one-hop control, a soft edge, shared
  infrastructure, a hard chain) plus one beyond the boundary.
