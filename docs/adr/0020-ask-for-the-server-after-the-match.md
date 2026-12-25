---
status: accepted
date: 2026-12-25
decision-makers: lisboon
---

# Ask for the server after the match

## Context and Problem Statement

A match needs a dedicated server from [Agones](https://agones.dev) in its region. A cluster can be full, slow or offline, an answer can be lost, and a game can forget to close its server. Who asks for the server, and what happens when something fails?

## Decision Drivers

* No player is lost, and no server is taken twice or left running.
* A full region does not stop the others.
* Little to install, and little permission in the clusters.

## Considered Options

* Matchmaking asks after it forms the match
* A session service, with its own database, asks
* The studio asks, as in Open Match

## Decision Outcome

Chosen option: "Matchmaking asks after it forms the match". A session service had the same results in a prototype and adds a program, a database and a contract. The code is in `internal/session`, which does not know matchmaking, so it can become a service when something else needs servers.

| Situation | What Lexy does |
| --- | --- |
| The match waits for its server | The ticket stays `WAITING`, and its players cannot enter another one |
| No server is free | The players return to the queue with their place, and the region receives no match for 5 seconds |
| No answer | Asks again after 5 seconds with the same match id, which finds the server it already has. After 15 seconds, the players return to the queue |
| The match was undone | 10 seconds later, closes the server if there is one |
| The match lasts longer than `maxDuration` | Closes the server |

Requests go to the Kubernetes API over plain HTTP. The role of Lexy can only create allocations and delete game servers, in one namespace.

### Consequences

* Good, because the address arrives in the same `GetTicket`.
* Good, because the official client would add 290 modules and 31 MB.
* Bad, because a server that nobody joins runs until `maxDuration`, unless the game closes it.
* Bad, because Lexy does not know when a match ends or its server crashes. Events come next.
* Bad, because Lexy must reach the Kubernetes API of every cluster.

### Confirmation

Tests lose a third of the answers while 4 instances share 60 matches: 60 servers. With two local clusters, a region was filled, a cluster was offline for 24 seconds, and every instance was killed after 20 servers were taken. Every match got one server, and none was left without a match.

## Pros and Cons of the Options

### Asking the `agones-allocator` service

* Good, because the Agones documentation suggests it for callers outside the cluster.
* Bad, because it needs certificates on both sides, and its client certificate is not limited to a namespace. It took the same 0.5 seconds.

### Keeping the match until a server is free

* Good, because the same players stay together.
* Bad, because the average wait was 194 seconds against 55, in a simulated day with 70% of the servers needed at the peak.
