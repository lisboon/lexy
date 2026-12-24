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

A ticket carries numbers, called signals, one value for the whole group. A goal limits one signal in one of two ways:

| Measure | Limits | Example |
| --- | --- | --- |
| Spread | The difference between any two groups of the match | Playstyle, skill |
| Balance | The difference between the averages of the teams | Skill, healers |

* Each goal has an ideal and a limit. Until the patience of the queue ends, the oldest ticket of a match accepts only the ideal. After it, anything up to the limit, which can be `NoLimit`.
* A queue without goals keeps the order of arrival.
* The match starts from the oldest ticket and takes the nearest groups, by the signal of the first goal and up to half of each spread away from it, or the whole spread when the match has only two players. Groups of the same size then change places until the teams are as balanced as possible.
* After the patience, a match that does not meet the goals loses the team farthest from the oldest ticket, down to the minimum of teams. Teams can also be smaller, down to their minimum.
* Friends who play together can have a bonus per group size. It counts only to balance the teams, never as the skill of the player.

One simulated day of 5v5, with friends playing better together:

| | Win chance from 45% to 55% | Average wait |
| --- | --- | --- |
| Goals, without the bonus for friends | 63% | 18 s |
| Goals, with the right bonus | 96% | 19 s |
| Goals, with the right bonus and playstyle | 95% | 33 s |

### Consequences

* Good, because skill, playstyle and roles are configuration, not code.
* Good, because a queue of 20,000 tickets takes about 0.06 s, in 5v5 or in 25 squads of 4. `BenchmarkFormMatches` measures it.
* Bad, because a match is only as fair as the numbers sent, and the players of the simulation are invented.
* Bad, because the bonus must be close to the real advantage: at half of it, 79% of the matches are fair.
* Bad, because small queues are less fair: 77% with one group every 10 seconds.
* Bad, because a goal that is impossible to meet is slow: about 1.6 s in 5v5 and up to 14 s in matches of 100 players.
* Bad, because a player with rare numbers can wait until the ticket expires when a goal has a tight limit.

### Confirmation

A test forms matches from 600 groups with three goals and checks every match against every goal.

## Pros and Cons of the Options

### A difference that grows with the wait

* Good, because it is common and simple.
* Bad, because its best configuration gave 73% in a simulation without the advantage of friends, against 97%.
* Bad, because the studio cannot tell how bad a match can become.

### A skill rating built into Lexy

* Good, because the studio sends only results.
* Bad, because games without rank do not need it. It can come later and send its number as a signal.

## More Information

Keeping full teams of friends apart from the others was tested and dropped: with the bonus, it only made the wait longer.

Next, a simulator tells the studio if its goals can be met with its number of players.
