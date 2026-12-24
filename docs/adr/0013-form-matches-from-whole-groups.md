---
status: accepted
date: 2026-12-24
decision-makers: lisboon
---

# Form matches from whole groups

## Context and Problem Statement

Friends queue together, and each game mode has its own teams. Which rules turn a queue into matches?

## Decision Drivers

* Friends always play on the same team
* One set of rules covers solo, duos, squads, ranked and co-op
* Nobody waits for a full match that will not come

## Considered Options

* Teams of whole groups, with a range for teams and team size
* Only a number of players per match
* Matching rules written by the studio

## Decision Outcome

Chosen option: "Teams of whole groups, with a range for teams and team size". Counting players is not enough: groups of 4, 4 and 2 are 10 players, but not two teams of 5.

| Mode | Teams | Team size |
| --- | --- | --- |
| Solo, up to 100 players | 50 to 100 | 1 |
| Squads | 20 to 25 | 1 to 4 |
| Ranked 5v5 | 2 | 5 |
| Co-op | 1 | 1 to 4 |

* A ticket is a group of 1 player up to a full team, and is never split.
* A full match, with the maximum of teams and players, is formed at once. The oldest tickets are chosen first.
* When the patience of the queue ends, a ticket accepts a smaller match, down to the minimums.
* A ticket without partners does not block the younger ones.
* A ticket can be cancelled until it has a match, and expires at the end of its lifetime.

### Consequences

* Good, because a mode is configuration, not code.
* Good, because a queue of 20,000 tickets is matched in under 30 ms, database not included.
* Bad, because a range of team sizes can put 4 players against 2. A mode that must be fair uses a single size.
* Bad, because skill, region and latency are not considered yet.

### Confirmation

A test forms teams from every combination of up to 6 groups, in teams of 1 to 5, and checks that no possible team is left behind.

## Pros and Cons of the Options

### Only a number of players per match

* Good, because it is simpler.
* Bad, because the game server may have to split friends.

### Matching rules written by the studio

* Good, because anything is possible.
* Bad, because every studio has to write and run code before its first match.

## More Information

Skill and playstyle come next, as goals: numbers sent by the studio, each with an ideal range used until the patience ends and an optional limit after it.
