---
status: accepted
date: 2026-12-27
decision-makers: lisboon
---

# Find lost matches by listing the servers

## Context and Problem Statement

A game server that crashes never calls `FinishMatch` ([ADR 0024](0024-the-game-server-tells-the-result.md)). How does Lexy learn that its match will have no result?

## Decision Drivers

* A match that is still running is never called lost.
* Little code, little memory and little permission in the clusters.
* It works after Lexy or the cluster was away.

## Considered Options

* List the servers every 10 seconds
* Watch the servers
* The game server sends a sign of life to Lexy

## Decision Outcome

Chosen option: "List the servers every 10 seconds". A match without a result whose server is not in the list is lost.

| Rule | Why |
| --- | --- |
| The open matches are read before the list | A server opened in between cannot look gone |
| A list that failed, or that is empty, concludes nothing | A wrong namespace answers with an empty list, not with an error |
| A result that arrives later is still saved | The game server knows more than the list |
| A match that reaches `maxDuration` without a result is lost | Its server was running, but never told the end |

The list asks only for the names, in the table format of Kubernetes, and only when a match is open.

### Consequences

* Good, because each round starts from zero: nothing to recover after a failure.
* Good, because several instances can do it at the same time. The database counts each match once.
* Bad, because a loss is known up to 10 seconds later.
* Bad, because Lexy now needs the permission to `list` the game servers.
* Bad, because the servers of a machine that stopped stay in the list until the machine leaves the cluster.

### Confirmation

A list of 1,000 servers took 40 ms and 169 KB, or 5 KB compressed. On every pull request, the CI deletes the server of a match in a cluster with Agones and waits for the match to be lost.

## Pros and Cons of the Options

### Watch the servers

* Good, because a loss is known in 1 or 2 seconds.
* Bad, because the connection has to be resumed, and what happened in between needs a list anyway.
* Bad, because each instance keeps every server in memory, or one instance has to be chosen.

### The game server sends a sign of life to Lexy

* Good, because it works without Agones.
* Bad, because Agones already does it, and every game would do it twice.
* Bad, because every match would write to the database all the time.
