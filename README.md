<h1 align="center">Lexy</h1>
<p align="center">Lightweight open-source game backend for Kubernetes and Agones.</p>

<p align="center">
  <img src="https://img.shields.io/badge/Go-1.27-00ADD8?style=for-the-badge&logo=go" />
  <img src="https://img.shields.io/badge/Kubernetes-Agones-326CE5?style=for-the-badge&logo=kubernetes" />
  <img src="https://img.shields.io/badge/License-Apache_2.0-blue?style=for-the-badge" />
  <img src="https://img.shields.io/badge/Status-Under_construction-orange?style=for-the-badge" />
</p>

---

> **Under construction.** No usable release yet. Decisions are recorded in [`docs/adr`](docs/adr/README.md).

## Summary

- [What Lexy Is](#what-lexy-is)
- [How It Works](#how-it-works)
- [Getting Started](#getting-started)
- [Try a Matchmaking Queue](#try-a-matchmaking-queue)
- [Roadmap](#roadmap)
- [Contributing](#contributing)
- [License](#license)

---

## What Lexy Is

Lexy is the backend a multiplayer game needs around its game servers: player inventory, matchmaking, and session allocation on Kubernetes through [Agones](https://agones.dev). It aims to be small enough to run on a laptop, easy to read in an afternoon, and ready to host yourself.

---

## How It Works

```
Game backend ──service token─────────► Lexy services
                                       ├── matchmaking   queue and tickets
                                       ├── session       asks Agones for a game server
Game server ──service token───────────►└── inventory     items and idempotent transactions
                                              │
                                 events ── NATS JetStream ──► subscribers

Kubernetes ── Agones Fleet ── dedicated game servers
```

| Part      | Built with                                  |
| --------- | ------------------------------------------- |
| Services  | Go                                          |
| Contracts | Protocol Buffers, Buf and ConnectRPC        |
| Storage   | PostgreSQL, Redis (planned)                 |
| Events    | NATS JetStream with an outbox (planned)     |
| Runtime   | Docker, Kubernetes and Agones (planned)     |

---

## Getting Started

Requires Docker with Compose.

```bash
git clone https://github.com/lisboon/lexy.git
cd lexy
docker compose up -d
```

Then give a player some wood, as a game server would:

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

| Command                        | Effect                                                              |
| ------------------------------ | ------------------------------------------------------------------- |
| `docker compose up -d`         | Starts PostgreSQL, applies the migrations and starts the services   |
| `docker compose up -d --build` | The same, after a code change                                       |
| `docker compose down`          | Stops everything and keeps the data                                 |
| `docker compose down -v`       | Stops everything and deletes the data                               |

| Port                | Service     | Change it with          |
| ------------------- | ----------- | ----------------------- |
| `127.0.0.1:8080`    | Inventory   | `LEXY_INVENTORY_PORT`   |
| `127.0.0.1:8081`    | Matchmaking | `LEXY_MATCHMAKING_PORT` |
| `127.0.0.1:5433`    | PostgreSQL  | `LEXY_POSTGRES_PORT`    |

Each service has its own database, `inventory` and `matchmaking`, with `lexy` as user and password. These credentials and the token above are for local development only.

### Configuration

| Variable              | Value                                                                                   |
| --------------------- | --------------------------------------------------------------------------------------- |
| `LEXY_DATABASE_URL`   | PostgreSQL connection string. Required. `pool_max_conns` sets the size of the pool      |
| `LEXY_SERVICE_TOKENS` | Tokens accepted from game servers, separated by commas, 32 characters or more. Required |
| `LEXY_QUEUE_FILES`    | Files of the matchmaking queues, separated by commas. Required by matchmaking           |
| `LEXY_ADDRESS`        | Address to listen on. Default `:8080`                                                   |

`GET /healthz` answers 200 while the service accepts requests. It does not check the database, so a database failure does not restart every instance.

Run several instances of matchmaking for availability: one forms the matches of each queue, and `SELECT * FROM queue_leases` shows which. A log with `was slow` means that a round took more than 3 seconds. Keep the clocks of the machines synchronized (NTP): with a difference, a group that was told `EXPIRED` can still get a match.

---

## Try a Matchmaking Queue

The backend of the studio sends a ticket for each group of players, with an id of its choice:

```bash
curl http://localhost:8081/lexy.matchmaking.v1.MatchmakingService/CreateTicket \
  -H "Authorization: Bearer local-development-token-never-use-it-elsewhere" \
  -H "Content-Type: application/json" \
  -d '{"ticketId":"ticket-1","queue":"duel","playerIds":["player-1"],"signals":{"skill":1500}}'
```

Send another one, with `ticket-2`, `player-2` and a skill of 1550. Then follow the first:

```bash
curl http://localhost:8081/lexy.matchmaking.v1.MatchmakingService/GetTicket \
  -H "Authorization: Bearer local-development-token-never-use-it-elsewhere" \
  -H "Content-Type: application/json" \
  -d '{"ticketId":"ticket-1","waitSeconds":30}'
```

```json
{"status":"TICKET_STATUS_MATCHED","match":{"matchId":"VI6ITFQFYSI5SKZBAFCPGVBJE3","teams":[{"playerIds":["player-1"]},{"playerIds":["player-2"]}]}}
```

* `GetTicket` answers as soon as the ticket leaves the queue, or after `waitSeconds`, up to 30. While the status is `TICKET_STATUS_WAITING`, call it again.
* `CancelTicket` takes a `ticketId` and leaves the queue. It fails once there is a match.
* Sending the same ticket again is safe. A player waits in one ticket at a time.
* Use a new `ticketId` each time a group enters a queue. An id that was cancelled or expired is refused, and one that has a match keeps that match.
* A new goal does not apply to groups that already wait: without its signal, they stay until their tickets expire. Add it to an empty queue, or create a queue with another name.
* A match has no game server yet. Agones is the next step.

### Choose the Goals

The studio describes a good match with goals, and the simulator shows if they can be met before any player waits. It runs the same code as the queue. Requires [Go](https://go.dev/dl/) 1.27.5.

```bash
go run ./cmd/simulator examples/matchmaking/ranked.yaml examples/matchmaking/players.yaml
```

```
Queue ranked, one simulated day

GOAL            MATCHES AT THE IDEAL
skill spread    83.9%
skill balance   95.8%

GROUP OF   PLAYERS   AVERAGE WAIT   95% WAIT UP TO   NEVER MATCHED
1          24300     19s            1m16s            0.0%
2          15068     16s            1m14s            0.0%
3          10998     17s            1m17s            0.0%
5          9600      25s            1m32s            2.1%
Any        59966     19s            1m23s            0.4%

WHAT IF                 MATCHES WITH EVERY IDEAL   AVERAGE WAIT   95% WAIT UP TO   NEVER MATCHED
As configured           83.0%                      19s            1m23s            0.4%
Patience of 45s         70.6%                      17s            47s              0.4%
Patience of 3m0s        90.7%                      21s            1m39s            0.3%
Without skill spread    12.2%                      13s            49s              0.6%
Without skill balance   47.0%                      15s            1m4s             0.0%
```

| Field of a goal | Value                                                                                       |
| --------------- | ------------------------------------------------------------------------------------------- |
| `signal`        | Name of a number the studio sends with each group, such as skill or playstyle               |
| `measure`       | `spread`, between any two groups of a match, or `balance`, between the averages of the teams |
| `ideal`         | Largest difference accepted until the `patience` of the queue ends                          |
| `limit`         | Largest difference accepted after it. Without it, any difference                            |
| `groupBonus`    | Points added to friends who play together, by group size. Only for `balance`                |

The players are invented, so use the report to compare goals, not to predict a launch. [`raid.yaml`](examples/matchmaking/raid.yaml) matches by playstyle, without a rank.

---

## Roadmap

| Step | Scope                                                              | Status      |
| ---- | ------------------------------------------------------------------ | ----------- |
| 1    | Foundation: license, contributing guide, first decisions           | Done        |
| 2    | Inventory domain and the first use case, in plain Go with tests    | Done        |
| 3    | Inventory on PostgreSQL, running with Docker Compose               | Done        |
| 4    | Inventory contract in Protocol Buffers, served over ConnectRPC     | Done        |
| 5    | Matchmaking, sessions and Agones on a local Kubernetes cluster     | In progress |
| 6    | Unreal Engine client plugin                                        | Planned     |

---

## Contributing

Read [CONTRIBUTING.md](CONTRIBUTING.md) before opening a pull request. Technical decisions live in [`docs/adr`](docs/adr/README.md).

---

## License

[Apache License 2.0](LICENSE).
