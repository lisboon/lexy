---
status: accepted
date: 2026-12-24
decision-makers: lisboon
---

# Simulate matchmaking with the production code

## Context and Problem Statement

A studio chooses goals before it has players. How does it know if they can be met, and at what wait?

## Decision Drivers

* The answer comes before launch, on a laptop
* What is simulated is what runs
* Anyone can check the numbers of ADR 0014

## Considered Options

* A command that runs the production code with simulated players
* A separate model of the queue
* Shadow mode on real traffic only

## Decision Outcome

Chosen option: "A command that runs the production code with simulated players", because a separate model would drift from the real rules, and shadow mode needs a launched game.

`cmd/simulator` reads two YAML files:

| File | Holds | Read by |
| --- | --- | --- |
| Queue | Teams, patience and goals | The simulator now, the matchmaking service later |
| Players | Groups per minute, group sizes and signals | The simulator |

* It simulates one day, with one round of matches per second.
* It repeats the day with half and double the patience, and once without each goal, to show what each one costs.
* When the first 1,000 groups leave without a match, it stops: a goal is impossible, and the day without it shows which one.
* The same files always give the same report.
* An unknown field or a goal without a measure is an error, not a default.
* YAML is read with `go.yaml.in/yaml/v4`, from the YAML organization. Its v3 receives only security fixes.

### Consequences

* Good, because a change in the rules changes the simulation with no extra work.
* Good, because the example queue confirms ADR 0014: 96% of balanced matches and an average wait of 19 s.
* Bad, because the players are invented. A real queue has habits, regions and ratings that are wrong, so real matches will be less fair.
* Bad, because the report depends on one random day, not on an average of many.

### Confirmation

`depguard` lets the simulation import only the standard library and the matchmaking domain, and the examples are read by a test.

## More Information

Next, a recorded queue can replace the simulated players.
