---
status: accepted
date: 2026-12-24
decision-makers: lisboon
---

# Lease each matchmaking queue to one instance

## Context and Problem Statement

Several instances of the matchmaking service share a queue. If all of them form matches at the same time, they repeat the work and compete for the same tickets. Who forms the matches of a queue?

## Considered Options

* A lease of 3 seconds, saved in a row per queue
* An advisory lock of PostgreSQL
* Every instance

## Decision Outcome

Chosen option: "A lease of 3 seconds", because it ends by itself when an instance stops for any reason.

The lease only avoids repeated work. What keeps a ticket out of two matches is the transaction that saves them: it locks the tickets, and drops a match if any of its tickets was cancelled, expired or taken by another instance.

### Consequences

* Good, because matches are calculated with no transaction open.
* Good, because a round longer than the lease is safe: another instance may repeat it, never duplicate it.
* Bad, because a queue can stop for up to 3 seconds when its instance stops.

### Confirmation

A test ends database connections while 3 instances form matches from 400 tickets. No match is incomplete and no ticket is lost.

## Pros and Cons of the Options

### An advisory lock of PostgreSQL

* Good, because it needs no table.
* Bad, because the lock belongs to a connection. If the network of an instance fails, PostgreSQL can take hours to notice, and the queue stops.

### Every instance

* Good, because nothing is coordinated.
* Bad, because instances repeat the same work and drop matches that compete for a ticket.
