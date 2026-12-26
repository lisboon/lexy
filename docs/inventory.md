# Inventory

The items of each player. Every change is a transaction with an id, so a call that is sent twice changes the items once.

[Start Lexy](../README.md#quickstart), then give a player some wood, as a game server would:

```bash
curl http://localhost:8080/lexy.inventory.v1.InventoryService/ApplyTransactions \
  -H "Authorization: Bearer local-development-token-never-use-it-elsewhere" \
  -H "Content-Type: application/json" \
  -d '{"transactions":[{"transactionId":"match-1-player-1","reason":"match_reward","changes":[{"playerId":"player-1","itemId":"wood","quantity":10}]}]}'
```

```json
{"results":[{"transactionId":"match-1-player-1","status":"TRANSACTION_STATUS_APPLIED"}]}
```

Sending it again returns `TRANSACTION_STATUS_ALREADY_APPLIED` and changes nothing. An id is protected this way for 30 days.

A rejected transaction is not recorded, so sending it again can apply it: once you give up on one, never send its id again. A call holds up to 100 transactions and 4 MiB.

A negative quantity removes. This transaction exchanges the wood for a sword, or does nothing if the player has less than 10:

```json
{"transactionId":"craft-1","reason":"craft","changes":[
  {"playerId":"player-1","itemId":"wood","quantity":-10},
  {"playerId":"player-1","itemId":"sword","quantity":1}
]}
```

`GetInventory` reads what the player has:

```bash
curl http://localhost:8080/lexy.inventory.v1.InventoryService/GetInventory \
  -H "Authorization: Bearer local-development-token-never-use-it-elsewhere" \
  -H "Content-Type: application/json" \
  -d '{"playerId":"player-1"}'
```

```json
{"items":[{"itemId":"wood","quantity":"10"}]}
```

It returns up to 1,000 items. When there are more, send the `nextPageToken` of the answer as `pageToken` to read the next page.
