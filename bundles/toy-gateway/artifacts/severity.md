# Toy Gateway incident severity framework

How we rank incidents. The tier of an incident is the tier of the most
critical process it affects. Tier 1 is the most critical.

## Processes

| Process | Tier | Depends on | Reference |
| --- | ---: | --- | --- |
| Merchant checkout | 1 | Payments API edge | Severity framework, tier 1 table |
| End-of-day settlement | 2 | Ledger | Severity framework, tier 2 table |
| Merchant reporting | 3 | Merchant reporting | Severity framework, all other features |

## Services we rank directly

| Service | Tier |
| --- | ---: |
| Payments API edge | 1 |
| Ledger | 2 |
| Merchant reporting | 3 |
| Payment router | 1 |

Services not listed here take the tier of the processes above.
