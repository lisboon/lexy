---
status: accepted
date: 2026-12-22
decision-makers: lisboon
---

# NATS JetStream as the event bus

## Context and Problem Statement

Services announce what happened (item granted, match formed) so others react without direct calls, and Lexy must run on a laptop. Which event bus should carry these events?

## Decision Drivers

* Low memory for local development
* Persistent streams with acknowledgements and replay
* Simple to operate

## Considered Options

* NATS JetStream
* Apache Kafka
* Redis Streams

## Decision Outcome

Chosen option: "NATS JetStream", because it meets every driver in a single small binary. Services write events to an outbox table in the same transaction as their data; a publisher sends them to JetStream.

### Consequences

* Good, because the full stack runs locally.
* Good, because the outbox keeps data and events consistent.
* Bad, because there are fewer managed offerings and connectors than for Kafka.

## Pros and Cons of the Options

### Apache Kafka

* Good, because it is the default for high-volume streams.
* Bad, because a cluster needs gigabytes of memory.

### Redis Streams

* Good, because Redis is already in the stack.
* Bad, because persistence and consumer management are weaker.
