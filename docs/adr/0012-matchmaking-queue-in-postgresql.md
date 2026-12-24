---
status: accepted
date: 2026-12-24
decision-makers: lisboon
---

# Matchmaking queue in PostgreSQL

## Context and Problem Statement

Matchmaking keeps the players who are waiting and joins them into matches. Where does this queue live, so that several instances of the service can share it?

## Decision Drivers

* A crash never loses a player or puts one in two matches
* Several instances work on the same queue
* Few pieces for a small studio to run

## Considered Options

* PostgreSQL
* Redis for the queue, PostgreSQL for the matches
* Memory of the service
* Open Match

## Decision Outcome

Chosen option: "PostgreSQL", because Lexy already needs it and one transaction moves players from the queue to a match.

Prototypes of the first two options ran with 3 instances and groups of 1 to 4 players. Average of 6 runs at 1,200 groups per second, on one laptop with simulated game servers:

| | PostgreSQL | With Redis |
| --- | --- | --- |
| Database CPU, in cores | 1.7 | 0.6 |
| Median time to get a server | 0.39 s | 0.28 s |
| 99th percentile | 0.68 s | 0.46 s |

With an instance and the databases killed during a run, neither lost a player or built a wrong match.

### Consequences

* Good, because there is nothing new to install, monitor or back up.
* Bad, because Redis does the same work with about a third of the CPU.
* Bad, because one PostgreSQL run stalled for seconds. It did not happen again in 13 runs and the cause is unknown.

## Pros and Cons of the Options

### Redis for the queue, PostgreSQL for the matches

* Good, because it is the fastest of the two measured.
* Bad, because two stores must agree after every crash.

### Memory of the service

* Good, because it needs no storage. [Nakama](https://github.com/heroiclabs/nakama/blob/master/server/matchmaker.go) does this.
* Bad, because a restart empties the queue and instances do not share it.

### Open Match

* Good, because any matching rule can be written.
* Bad, because version 1 has had no release since 2023, and [version 2](https://github.com/googleforgames/open-match2) is a preview that needs Redis in production and leaves matching and repeated players to the studio.

## More Information

The rules in `internal/matchmaking` do not know the database. Revisit when Lexy needs Redis for something else, such as limiting calls per player, or when a load test shows PostgreSQL is the limit.
