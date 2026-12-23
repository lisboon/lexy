---
status: accepted
date: 2026-12-22
decision-makers: lisboon
---

# One deployment per game

## Context and Problem Statement

A studio can run several games, and Lexy may be offered as a hosted service later. Should one deployment serve several games?

## Decision Drivers

* Data of one game never reaches another
* Simple for a studio that hosts its own
* A hosted offer stays possible

## Considered Options

* One deployment and one database per game
* A game id on every table and request

## Decision Outcome

Chosen option: "One deployment and one database per game", because isolation does not depend on every query being right. A hosted offer would create deployments from outside, without changing the services.

### Consequences

* Good, because contracts and tables carry no game id.
* Good, because games are upgraded, restored and scaled separately.
* Bad, because every game has a minimum running cost.
* Bad, because games cannot share an inventory.

## More Information

[Heroic Cloud](https://heroiclabs.com/heroic-cloud/) hosts Nakama in the same way, with a dedicated instance and database per project.
