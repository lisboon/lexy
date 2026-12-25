---
status: accepted
date: 2026-12-24
decision-makers: lisboon
---

# Only who waited plays far away

## Context and Problem Statement

A studio can have game servers in several regions. Close players make a better match, but a region alone may not have enough of them. Who plays far from home, and when?

## Decision Drivers

* A player who just arrived should not pay for the wait of another.
* A small game must still find matches.
* The studio and the player must understand the rule.

## Considered Options

* Each group accepts regions by its own wait
* The oldest group decides for the match
* The accepted distance grows with the wait of each group, as in Call of Duty
* Each group plays only in its nearest region

## Decision Outcome

Chosen option: "Each group accepts regions by its own wait", because nobody travels above the ideal before the patience ends, and it is one rule with two numbers.

The game measures the latency to each region and sends the ones the player accepts, so "automatic" and "only my region" are the same request. A group always accepts its nearest region, the others up to `ideal`, and up to `limit` after its patience ends. Its regions are tried from the nearest. A queue without regions works as before.

### Consequences

* Good, because the match says its region, which is what the allocation of a server needs.
* Bad, because players at the ideal and at the limit meet: in half of the matches the latencies differ by more than 100 ms. A limit of 60 ms on this gap was tested and refused. Until the patience ends it changes almost nothing; always on, players who never match go from 9% to 13% with 4 groups per minute. A lower `limit` is the way to reduce it.
* Bad, because the latency comes from the game client, which can lie or be wrong.
* Bad, because a region that is full or has no servers still gets matches, until sessions exist.
* Bad, because a round with 20,000 tickets in 7 regions takes 119 ms, against 71 ms without regions. With a goal that is impossible to meet it takes seconds.

### Confirmation

One simulated day of 5v5 in 7 regions, averaged over 3 seeds. The latencies between 25 cities are measured; the distribution of players and the latency of home connections are estimates.

| 30 groups per minute | Above 100 ms | 95% up to | Sent above 80 ms before the patience ends | Average wait | Never matched |
| --- | --- | --- | --- | --- | --- |
| Own wait | 19% | 156 ms | 0% | 48 s | 0.8% |
| Oldest group decides | 38% | 159 ms | 33% | 42 s | 0.5% |
| Grows with the wait | 17% | 164 ms | 9% | 49 s | 0.6% |
| Only the nearest | 10% | 148 ms | 0% | 63 s | 2.3% |

With 4 groups per minute, 31% of the players never play in "only the nearest", against 8.5% in the chosen option.

`TestEveryPlayerAcceptsTheRegionOfTheMatch` checks the rule on 2,000 groups.

## Pros and Cons of the Options

* **The oldest group decides:** the shortest wait, but a third of the players go far away in their first seconds.
* **The accepted distance grows:** as good as the chosen option, but with no simple limit to explain.
* **Only the nearest:** the lowest latency, but it does not work for a small game.
