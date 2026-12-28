# Architecture Decision Records

One file per decision, in [MADR 4](https://adr.github.io/madr/). A decision is never rewritten: a new ADR supersedes it and both link to each other.

## Index

| ADR | Decision | Status |
| --- | --- | --- |
| [0001](0001-go-for-the-services.md) | Go for the services | Accepted |
| [0002](0002-protobuf-and-connect-for-contracts.md) | Protocol Buffers and ConnectRPC for contracts | Accepted |
| [0003](0003-nats-jetstream-as-event-bus.md) | NATS JetStream as the event bus | Accepted |
| [0004](0004-apache-2-license.md) | Apache License 2.0 | Accepted |
| [0005](0005-go-style-and-package-layout.md) | Go style and package layout | Accepted |
| [0006](0006-postgresql-access-with-pgx-sqlc-and-atlas.md) | PostgreSQL access with pgx, sqlc and Atlas | Accepted |
| [0007](0007-grant-items-in-batches.md) | Grant items in batches with one result per player | Superseded by [0010](0010-apply-signed-item-changes-in-transactions.md) |
| [0008](0008-one-deployment-per-game.md) | One deployment per game | Accepted |
| [0009](0009-service-tokens-for-game-servers.md) | Service tokens for game servers | Accepted |
| [0010](0010-apply-signed-item-changes-in-transactions.md) | Apply signed item changes in transactions | Accepted |
| [0011](0011-read-lists-in-pages.md) | Read lists in pages | Accepted |
| [0012](0012-matchmaking-queue-in-postgresql.md) | Matchmaking queue in PostgreSQL | Accepted |
| [0013](0013-form-matches-from-whole-groups.md) | Form matches from whole groups | Accepted |
| [0014](0014-declare-matchmaking-goals.md) | Declare matchmaking goals | Accepted |
| [0015](0015-simulate-matchmaking-with-the-production-code.md) | Simulate matchmaking with the production code | Accepted |
| [0016](0016-lease-each-matchmaking-queue.md) | Lease each matchmaking queue to one instance | Accepted |
| [0017](0017-wait-for-a-match-in-the-request.md) | Wait for a match in the request | Accepted |
| [0018](0018-try-the-largest-groups-first.md) | Try the largest groups first when the oldest form no match | Accepted |
| [0019](0019-only-who-waited-plays-far-away.md) | Only who waited plays far away | Accepted |
| [0020](0020-ask-for-the-server-after-the-match.md) | Ask for the server after the match | Accepted |
| [0021](0021-delete-records-after-30-days.md) | Delete records after 30 days | Accepted |
| [0022](0022-expose-metrics-in-the-prometheus-format.md) | Expose metrics in the Prometheus format | Accepted |
| [0023](0023-ship-kubernetes-manifests-with-kustomize.md) | Ship Kubernetes manifests with Kustomize | Accepted |
| [0024](0024-the-game-server-tells-the-result.md) | The game server tells the result | Accepted |
| [0025](0025-find-lost-matches-by-listing-the-servers.md) | Find lost matches by listing the servers | Accepted |
| [0026](0026-send-match-events-through-an-outbox.md) | Send match events through an outbox | Accepted |

## Template

`docs/adr/NNNN-short-title.md`, with the next free number. Optional sections only when they add information.

```markdown
---
status: proposed | accepted | superseded by NNNN
date: YYYY-MM-DD
decision-makers: lisboon
---

# Short title of the decision

## Context and Problem Statement

One or two sentences, ending with the question being decided.

## Decision Drivers

* Criterion

## Considered Options

* Option A
* Option B

## Decision Outcome

Chosen option: "Option A", because ...

### Consequences

* Good, because ...
* Bad, because ...

### Confirmation (optional)

How compliance is checked.

## Pros and Cons of the Options (optional)

### Option B

* Good, because ...
* Bad, because ...

## More Information (optional)

Links, follow-ups, when to revisit.
```
