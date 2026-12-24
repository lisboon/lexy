---
status: accepted
date: 2026-12-24
decision-makers: lisboon
---

# Declare matchmaking goals

## Context and Problem Statement

A ranked game cares about skill, an extraction game about playstyle, and a co-op game about neither. How does a studio say what a good match is?

## Decision Drivers

* The studio makes its own rules, without writing code
* No game concept, such as rank, is required
* Fair matches with a wait that players accept

## Considered Options

* Goals over numbers sent by the studio
* A difference that grows with the wait
* A skill rating built into Lexy

## Decision Outcome

Chosen option: "Goals over numbers sent by the studio", because the same rules serve every kind of game and gave the fairest matches in a simulation.

A ticket carries numbers, called signals, one value for the whole group. A goal limits one signal:

| Measure | Limits | Example |
| --- | --- | --- |
| Spread | The difference between any two groups of the match | Playstyle, skill |
| Balance | The difference between the averages of the teams | Skill, healers |

* Until the patience of the queue ends, the oldest ticket of a match accepts only the ideal of each goal. After it, anything up to the limit, which can be `NoLimit`.
* The match takes the groups nearest to the oldest ticket, up to half of each spread away, or the whole spread in a match of two players. Without goals, it follows the order of arrival.
* Groups of the same size change places until the teams are as balanced as possible.
* After the patience, a match that misses a goal loses its farthest team, down to the minimum.
* Friends can have a bonus per group size. It counts only to balance the teams.

One simulated day of 5v5, with friends playing better together:

| | Win chance from 45% to 55% | Average wait |
| --- | --- | --- |
| Without the bonus | 63% | 18 s |
| With the right bonus | 96% | 19 s |
| With the right bonus and playstyle | 95% | 33 s |

### Consequences

* Good, because skill, playstyle and roles are configuration, not code.
* Good, because a round with 20,000 tickets takes about 0.06 s. `BenchmarkFormMatches` measures it.
* Bad, because a match is only as fair as the numbers sent: with half of the right bonus, 79% are fair.
* Bad, because small queues are less fair: 77% with one group every 10 seconds.
* Bad, because a goal that is impossible to meet is slow: about 1.6 s in 5v5 and up to 14 s in matches of 100 players.

### Confirmation

A test forms matches from 600 groups with three goals and checks every match against every goal.

## Pros and Cons of the Options

### A difference that grows with the wait

* Good, because it is common and simple.
* Bad, because its best configuration gave 73% in a simulation without the advantage of friends, against 97%.

### A skill rating built into Lexy

* Good, because the studio sends only results.
* Bad, because games without rank do not need it. It can come later as a signal.

## More Information

Keeping full teams of friends apart was tested and dropped: with the bonus, it only made the wait longer.
