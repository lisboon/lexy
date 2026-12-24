---
status: accepted
date: 2026-12-24
decision-makers: lisboon
---

# Wait for a match in the request

## Context and Problem Statement

A ticket can wait from a second to several minutes. How does the caller learn that there is a match, without asking all the time?

## Considered Options

* `GetTicket` waits up to 30 seconds for a change
* A stream of updates
* The caller asks every second

## Decision Outcome

Chosen option: "`GetTicket` waits up to 30 seconds for a change", because it is one ordinary request, over HTTP or gRPC, and a lost connection is solved by sending it again.

Every 250 ms, each instance asks PostgreSQL, in one query, which of the tickets it follows left the queue. It asks for the state of each ticket and not for recent events, so a slow round or a restart misses nothing.

### Consequences

* Good, because any instance can answer, and callers need no fixed instance.
* Good, because following 5,000 tickets costs a query of 17 ms, measured with 1 million tickets.
* Bad, because the answer can come up to 250 ms late.
* Bad, because each waiting caller holds a request open. Proxies must accept requests of 30 seconds.

### Confirmation

24,000 players in 24 seconds, on a laptop with two instances and one of them killed: every player got one correct match. Half waited up to 0.9 s, and 99% up to 3.6 s.

## Pros and Cons of the Options

### A stream of updates

* Good, because the answer is immediate.
* Bad, because plain HTTP clients, such as a studio backend with `curl` or JSON, need special code.

### The caller asks every second

* Good, because it is the simplest.
* Bad, because 10,000 waiting tickets are 10,000 requests per second.
