---
status: superseded by 0010
date: 2026-12-22
decision-makers: lisboon
---

# Grant items in batches with one result per player

Superseded by [0010](0010-apply-signed-item-changes-in-transactions.md).

## Context and Problem Statement

When a match ends, the game server rewards every player and may be shut down right after. How should it grant several items to several players?

## Decision Drivers

* A rejected player does not affect the others
* The rewards survive the game server going away
* Many matches can end at the same time

## Considered Options

* Many players per call, one transaction, one result per player
* One player per call
* Many players per call, all or nothing

## Decision Outcome

Chosen option: "Many players per call, one transaction, one result per player". The domain rejects invalid grants before any grant is written, so the accepted ones share a single commit.

* A call holds 1 to 100 grants. A grant holds 1 to 100 items for one player and is applied whole or not at all.
* `reason` is required and `metadata` is optional: an origin that is not recorded cannot be recovered later.
* A batch that was received is finished within 5 seconds, even if the caller disconnects.
* Ids have 1 to 128 visible ASCII characters: one id that PostgreSQL refuses would fail the whole batch.
* Players are locked and grants are inserted in a fixed order, which avoids deadlocks.

### Consequences

* Good, because it handled about 4 times more matches per second than one player per call (20 players, 5 items, 10 matches at once, local PostgreSQL).
* Good, because sending the whole batch again is safe.
* Bad, because the caller must read every result: a successful call can contain rejected grants.
* Bad, because one locked player delays the whole batch.
* Bad, because a database failure rejects the whole batch, which must be sent again.

### Confirmation

Repository tests cover a rejected grant inside a batch, replays, and concurrent batches that share players or grant ids.

## Pros and Cons of the Options

### One player per call

* Good, because the code is simpler.
* Bad, because a match needs one call and one commit per player.

### All or nothing

* Good, because there is no partial result to read.
* Bad, because one rejected player blocks the rewards of everyone.
