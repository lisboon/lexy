---
status: accepted
date: 2026-12-22
decision-makers: lisboon
---

# Apache License 2.0

## Context and Problem Statement

Lexy should be usable by studios, including commercial ones, and open to contributions. Which license?

## Decision Drivers

* Use in closed-source games without legal friction
* Protection for users and contributors

## Considered Options

* Apache License 2.0
* MIT
* GNU AGPL 3.0

## Decision Outcome

Chosen option: "Apache License 2.0", the license of Agones and Nakama, because it allows commercial use and includes an explicit patent grant.

### Consequences

* Good, because studios can self-host and modify Lexy.
* Bad, because changes by others do not have to be shared back.

## More Information

The Unreal client plugin may get its own license, decided in its own ADR.
