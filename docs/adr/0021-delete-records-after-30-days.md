---
status: accepted
date: 2026-12-26
decision-makers: lisboon
---

# Delete records after 30 days

## Context and Problem Statement

Transactions, tickets and matches are only useful for some time, and nothing deletes them. [ADR 0010](0010-apply-signed-item-changes-in-transactions.md) protects a transaction id for 30 days. Who deletes the old records, and how?

## Decision Drivers

* The protection against repetition stays whole.
* Players do not notice the cleaning.
* Nothing new to install.

## Considered Options

* The services delete in small batches
* One table partition for each day
* `pg_cron`, inside PostgreSQL

## Decision Outcome

Chosen option: "The services delete in small batches". Every instance looks for old records each minute and deletes 1,000 at a time. Locked records are skipped, so instances do not wait for each other.

| Record | Deleted 30 days after |
| --- | --- |
| Transaction | It was applied. The items of the player stay |
| Ticket without a match | It expired |
| Match and its tickets | It was formed, once its server is closed |

### Consequences

* Good, because a batch takes 16 to 150 milliseconds.
* Good, because the ids need no change.
* Bad, because the index by age makes the transactions table about 10% larger.
* Bad, because the history of items also ends after 30 days. A studio that needs it for longer copies the table.
* Bad, because a ticket or transaction sent again after 30 days counts as new.

### Confirmation

With 300,000 old transactions, 100,000 matches and 250,000 tickets, the services deleted everything in less than a minute, on one laptop. The median call went from 3.4 to 4 milliseconds during a cleaning.

## Pros and Cons of the Options

### One table partition for each day

* Good, because removing a day is instant.
* Bad, because PostgreSQL only guarantees a unique id inside each partition, and a repeated transaction would give the items twice.

### `pg_cron`

* Good, because the services do nothing.
* Bad, because the studio must install an extension.
