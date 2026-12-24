---
status: accepted
date: 2026-12-24
decision-makers: lisboon
---

# Try the largest groups first when the oldest form no match

## Context and Problem Statement

The oldest groups enter the teams first. Sometimes that spends the solo players too early: with teams of 3 and groups of 1, 1, 1, 2, 1, 2 and 2, the three solos become a team, the pairs have no partner and no match is formed, although 1+2, 1+2 and 1+2 was possible. How does the queue find that match?

## Considered Options

* A second try, with the largest groups first
* A search of every combination
* Wait for more players

## Decision Outcome

Chosen option: "A second try, with the largest groups first", because it found almost every missed match and changes little when the queue is full.

The order of arrival is still tried first. This complements [0014](0014-declare-matchmaking-goals.md).

### Consequences

* Good, because in random queues of 2 to 12 groups without goals no possible match was missed, against 312 in 764,000 before.
* Good, because a normal round with 20,000 tickets costs only about 5% more.
* Bad, because it is still a fast search: with several goals it can miss a possible match, and the next round tries again.
* Bad, because a goal that is impossible to meet costs up to 20% more. In matches of 100 players such a round takes from seconds to tens of seconds, the slowest with two teams of 50.

### Confirmation

`TestFormMatches` and `TestFormMatchesWithGoals` have a queue that only the second try can match.

## Pros and Cons of the Options

### A search of every combination

* Good, because it never misses a match.
* Bad, because the number of combinations explodes with the size of the queue.

### Wait for more players

* Good, because nothing changes.
* Bad, because a small game may have no more players to wait for.
