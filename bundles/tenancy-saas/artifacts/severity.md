# Toy Workspace incident severity framework

How we rank incidents. The tier of an incident is the tier of the most
critical process it affects. Tier 1 is the most critical.

## Processes

| Process | Tier | Depends on | Reference |
| --- | ---: | --- | --- |
| Tenant sign-in | 1 | API gateway | Severity policy, tier 1 |
| Nightly billing run | 1 | Scheduler | Severity policy, tier 1 |
| Workspace search | 2 | Search | Severity policy, tier 2 |
| Data export | 3 | Bulk export worker | Severity policy, tier 3 |

## Services we rank directly

| Service | Tier |
| --- | ---: |
| API gateway | 1 |
| Workspace app | 1 |
| Bulk export worker | 3 |
| Job queue | 3 |
| Shared database | 1 |
| Search | 2 |

Services not listed here take the tier of the processes above.
