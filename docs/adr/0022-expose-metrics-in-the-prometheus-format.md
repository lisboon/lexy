---
status: accepted
date: 2026-12-25
decision-makers: lisboon
---

# Expose metrics in the Prometheus format

## Context and Problem Statement

Problems are only seen in the logs. A studio cannot tell how long players wait, whether a queue stopped, or whether a fleet is full. How does Lexy show this?

## Decision Drivers

* It works with the tools that studios already have.
* The images stay small, with few dependencies.
* The domain does not know that it is measured.

## Considered Options

* `VictoriaMetrics/metrics`
* `prometheus/client_golang`
* OpenTelemetry

## Decision Outcome

Chosen option: "`VictoriaMetrics/metrics`". It writes the text format of Prometheus and is the smallest of the three.

| Library | Added to the binary | Modules |
| --- | --- | --- |
| `VictoriaMetrics/metrics` | 0.5 MB | 3 |
| `prometheus/client_golang` | 3.4 MB | 9 |
| OpenTelemetry | 4.9 MB | 22 |

* `GET /metrics` answers on its own port, 9090, without a token. The port of the game servers does not show it.
* The measures wrap the storage, the clusters and the calls. The domain and application packages do not import the library.
* A match counts when the players can receive it: with a fleet, that is after the server is given.
* Labels are only queues, regions, fleets, methods, codes and tasks. Ids of players and matches never become labels, because each one would create a new series.

### Consequences

* Good, because any tool that reads the Prometheus format works.
* Good, because the size of the line costs no query: the round that forms matches already reads it.
* Bad, because whoever reaches port 9090 reads the metrics. The studio keeps it inside its network.
* Bad, because the library has fewer users than the official one. Only the packages named `monitoring`, `background` and `cmd` import it, so changing it is a small job.
* Bad, because there is no tracing.

### Confirmation

The parser of Prometheus read the pages of both services, and its query engine evaluated each alert of [`alerts.yaml`](../../examples/metrics/alerts.yaml) against series that must and must not raise it.

## Pros and Cons of the Options

### `prometheus/client_golang`

* Good, because it is the official library.
* Bad, because it adds seven times more to the binary.

### OpenTelemetry

* Good, because it also has tracing.
* Bad, because it is the largest, and one service calling PostgreSQL has little to trace.
