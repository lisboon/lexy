---
status: accepted
date: 2026-12-23
decision-makers: lisboon
---

# Read lists in pages

## Context and Problem Statement

Nothing limits how many different items a player can own. How should `GetInventory`, and every list after it, return them?

## Considered Options

* Pages with a token
* The whole list at once

## Decision Outcome

Chosen option: "Pages with a token", following [AIP-158](https://google.aip.dev/158): adding pages later would break existing callers.

* `page_size` is optional. Zero means the default, a value above the maximum is reduced to it, and a negative one is refused.
* `next_page_token` is sent back unchanged to read the next page. An empty one means the end. Callers must not build or interpret it.
* `GetInventory` returns up to 1,000 items, by default too: an item is only an id and a quantity, so almost every player fits in one call.
* A player that Lexy does not know has an empty inventory, not an error.

### Consequences

* Good, because the cost of a call is limited.
* Bad, because a caller that ignores the token silently misses items after the first page.
* Bad, because a change between two pages can show part of the old inventory and part of the new one. `ApplyTransactions` still checks the real quantities.

### Confirmation

Tests cover the size limits, the last page and an unknown player.
