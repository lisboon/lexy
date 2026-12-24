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
- [Roadmap](#roadmap)
- [Contributing](#contributing)
- [License](#license)

---

## What Lexy Is

Lexy is the backend a multiplayer game needs around its game servers: player inventory, matchmaking, and session allocation on Kubernetes through [Agones](https://agones.dev). It aims to be small enough to run on a laptop, easy to read in an afternoon, and ready to host yourself.

---

## How It Works

```
Game client ──HTTP/JSON (Connect)──► Lexy services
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
| `docker compose up -d`         | Starts PostgreSQL, applies the migrations and starts the inventory  |
| `docker compose up -d --build` | The same, after a code change                                       |
| `docker compose down`          | Stops everything and keeps the data                                 |
| `docker compose down -v`       | Stops everything and deletes the data                               |

| Port                | Service    | Change it with        |
| ------------------- | ---------- | --------------------- |
| `127.0.0.1:8080`    | Inventory  | `LEXY_INVENTORY_PORT` |
| `127.0.0.1:5433`    | PostgreSQL | `LEXY_POSTGRES_PORT`  |

The database is `inventory`, with `lexy` as user and password. These credentials and the token above are for local development only.

### Configuration

| Variable              | Value                                                                                   |
| --------------------- | --------------------------------------------------------------------------------------- |
| `LEXY_DATABASE_URL`   | PostgreSQL connection string. Required. `pool_max_conns` sets the size of the pool      |
| `LEXY_SERVICE_TOKENS` | Tokens accepted from game servers, separated by commas, 32 characters or more. Required |
| `LEXY_ADDRESS`        | Address to listen on. Default `:8080`                                                   |

`GET /healthz` answers 200 while the service accepts requests. It does not check the database, so a database failure does not restart every instance.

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
