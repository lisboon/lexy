---
status: accepted
date: 2026-12-28
decision-makers: lisboon
---

# Send match events through an outbox

## Context and Problem Statement

Other services need to know that a match was formed, finished or lost, to give rewards for example. [ADR 0003](0003-nats-jetstream-as-event-bus.md) chose NATS JetStream and an outbox. What is in the outbox, and what does Lexy promise?

## Decision Drivers

* A saved result is always announced.
* A match never waits for NATS.
* A studio that does not need events does not run NATS.

## Considered Options

* An outbox with only the match and the type of the event
* An outbox with the whole event
* Send to NATS when the match changes, without an outbox

## Decision Outcome

Chosen option: "An outbox with only the match and the type of the event". The row is written in the transaction that changes the match. Twice a second, the instances share the waiting rows, build the events from the tables and send them.

| Rule | Why |
| --- | --- |
| Each event is confirmed by itself | One that NATS refuses does not hold the others |
| An event can be sent twice, with the same id | The confirmation can be lost after NATS saved the event |
| Sent rows stay until the match is deleted | If NATS loses its disk, they can be sent again |
| Without `LEXY_NATS_URL`, no row is written | Turning NATS on does not announce old matches |
| Lexy creates the stream and never changes it | The number of copies belongs to the studio |

### Consequences

* Good, because an event cannot disagree with the match, and the row is small.
* Good, because the event has the teams and the result: who receives it does not call Lexy.
* Bad, because who receives must accept repeated events in any order.
* Bad, because events are sent up to half a second later.
* Bad, because the client of NATS adds about 1 MB to the image.

### Confirmation

In a prototype, NATS was killed twice and paused once: 0 of 9,000 events were lost with the outbox, and 2 without it. After the disk of NATS was erased, sending the rows again recovered every event.

The default configuration of NATS lost 4,145 of 8,000 confirmed events in a power cut. With `sync_interval: always`, 3 cuts lost none, at about 190 events a second instead of 17,000. That is enough for about 90 matches a second, so the examples use it.

## Pros and Cons of the Options

### An outbox with the whole event

* Good, because the event does not change if the tables change.
* Bad, because every match and result is saved twice.

### Send to NATS when the match changes, without an outbox

* Good, because there is no table and no delay.
* Bad, because a result saved while NATS is away is never announced.
