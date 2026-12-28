---
status: accepted
date: 2026-12-27
decision-makers: lisboon
---

# The game server tells the result

## Context and Problem Statement

Lexy opens the server of a match and then knows nothing about it. How does it learn that the match ended, and with which result?

## Decision Drivers

* A result is never lost, counted twice or replaced.
* A player cannot choose the result.
* Games have different results, and Lexy does not know their rules.

## Considered Options

* The game server calls Lexy
* Lexy watches the server in the cluster
* The game clients call Lexy

## Decision Outcome

Chosen option: "The game server calls Lexy", with `FinishMatch(match_id, result)`, before it calls `Shutdown`.

| Situation | What Lexy does |
| --- | --- |
| The same result again, such as after a lost answer | Answers that it is saved |
| Another result for the same match | Refuses it. The first one stays |
| A match that it does not know, or that still waits for its server | Answers with an error, so the game server sends the result again instead of closing |
| The server was already closed at `maxDuration` | Accepts the result |

`result` is a JSON object that Lexy saves without reading. It is encoded with its keys in order, so two calls with the same values are the same text. The column is `json`, because `jsonb` refuses the character `\u0000`, and a game server would send that result forever.

### Consequences

* Good, because the call is one `UPDATE`, and the database decides which result came first.
* Good, because it works without Agones.
* Bad, because every game has to make the call.
* Bad, because a server that crashes tells nothing. Finding it comes next.
* Bad, because any service token can finish any match, as [ADR 0009](0009-service-tokens-for-game-servers.md) already accepts for items.

### Confirmation

In a prototype, 10,000 matches received the same result twice, another result and a notice of a lost server, all at once: each one kept exactly one result. On a cluster with Agones, matches ended while Lexy was offline for 15 seconds, and no result was lost.

## Pros and Cons of the Options

### Lexy watches the server in the cluster

* Good, because the game changes nothing.
* Bad, because the cluster does not know the result.
* Bad, because a server that ended and one that crashed both disappear in 1 or 2 seconds. The state that tells them apart is easy to miss.

### The game clients call Lexy

* Good, because no server is needed.
* Bad, because a player can lie, and two players can disagree.
