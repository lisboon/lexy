---
status: accepted
date: 2026-12-23
decision-makers: lisboon
---

# Apply signed item changes in transactions

Supersedes [0007](0007-grant-items-in-batches.md).

## Context and Problem Statement

`GrantItems` only adds items. How should a game server also remove and exchange them (sale, craft, purchase) without losing or duplicating any?

## Decision Drivers

* What is paid and what is received happen together or not at all
* Sending the same call again is safe
* The contract still fits when players are split across databases

## Considered Options

* Transactions with signed changes
* `SpendItems` next to `GrantItems`
* `ExchangeItems` with a cost and a reward
* Recipes stored in Lexy

## Decision Outcome

Chosen option: "Transactions with signed changes". `ApplyTransactions` replaces `GrantItems`: a positive quantity adds, a negative one removes, and one operation covers every case.

* A call holds 1 to 100 transactions. A transaction holds 1 to 100 changes, one per item, and is applied whole or not at all.
* A transaction changes a single player, so it always fits in one database. Every change still carries its `player_id`: allowing two players later does not break the contract, forbidding them would.
* Transactions in a batch are independent. Those of the same player are applied in the order received.
* A transaction id is protected against repetition for 30 days. After that its record can be removed.
* A rejected transaction is not recorded, so its id can be sent again.
* The changes are stored in the transaction's own row, as JSON.

These rules of 0007 remain: one commit and one result per transaction in the batch, a required `reason`, the format of ids, the 5 second limit and the fixed lock order.

### Consequences

* Good, because a craft is one call, with no half-finished state to repair.
* Good, because it handled about 45% more batches per second than `GrantItems`, with 286 bytes of history per transaction instead of 766 (20 players, 5 items, 10 batches at once, 200,000 stored transactions, local PostgreSQL).
* Bad, because Lexy does not check prices or recipes: a wrong quantity sent by the game server is applied.
* Bad, because a trade between two players is not covered yet.
* Bad, because finding every transaction of an item requires reading the JSON.

### Confirmation

Tests cover a rejected change inside a transaction, replays, reused ids, and concurrent spending of the same stack.

## Pros and Cons of the Options

### `SpendItems` next to `GrantItems`

* Good, because each operation is simple.
* Bad, because a craft needs two calls, and a crash between them loses items.

### `ExchangeItems` with a cost and a reward

* Good, because the intent is explicit.
* Bad, because it is a third operation that does what signed changes already do.

### Recipes stored in Lexy

* Good, because the game server cannot send a wrong price.
* Bad, because every balance change of the game must also be deployed to Lexy.

## More Information

Revisit when unique items (with their own id and durability) or trades between players are needed.
