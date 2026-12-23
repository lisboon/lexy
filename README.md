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
Game server ──service token────────►   └── inventory     items and idempotent grants
                                              │
                                 events ── NATS JetStream ──► subscribers

Kubernetes ── Agones Fleet ── dedicated game servers
```

| Part      | Built with                                  |
| --------- | ------------------------------------------- |
| Services  | Go                                          |
| Contracts | Protocol Buffers, Buf and ConnectRPC        |
| Storage   | PostgreSQL, Redis                           |
| Events    | NATS JetStream with a transactional outbox  |
| Runtime   | Docker, Kubernetes, Agones                  |

---

## Getting Started

Requires Docker with Compose, and Go 1.27.

```bash
git clone https://github.com/lisboon/lexy.git
cd lexy
docker compose up -d
go test ./...
```

| Command                  | Effect                                                     |
| ------------------------ | ---------------------------------------------------------- |
| `docker compose up -d`   | Starts PostgreSQL and applies the migrations               |
| `docker compose down`    | Stops it and keeps the data                                |
| `docker compose down -v` | Stops it and deletes the data                              |

The database listens on `127.0.0.1:5433`, with `lexy` as user and password and `inventory` as database. Set `LEXY_POSTGRES_PORT` to change the port. These credentials are for local development only.

### Run the inventory service

```bash
export LEXY_DATABASE_URL="postgres://lexy:lexy@127.0.0.1:5433/inventory?sslmode=disable"
export LEXY_SERVICE_TOKENS="$(openssl rand -hex 32)"
go run ./cmd/inventory
```

| Variable              | Value                                                                                      |
| --------------------- | ------------------------------------------------------------------------------------------ |
| `LEXY_DATABASE_URL`   | PostgreSQL connection string. Required                                                     |
| `LEXY_SERVICE_TOKENS` | Tokens accepted from game servers, separated by commas, 32 characters or more. Required    |
| `LEXY_ADDRESS`        | Address to listen on. Default `:8080`                                                      |

From another terminal with the same `LEXY_SERVICE_TOKENS`:

```bash
curl http://localhost:8080/lexy.inventory.v1.InventoryService/GrantItems \
  -H "Authorization: Bearer $LEXY_SERVICE_TOKENS" \
  -H "Content-Type: application/json" \
  -d '{"grants":[{"grantId":"match-1-player-1","playerId":"player-1","items":[{"itemId":"gold","quantity":50}],"reason":"match_reward"}]}'
```

```json
{"results":[{"grantId":"match-1-player-1","status":"GRANT_STATUS_APPLIED"}]}
```

Sending it again returns `GRANT_STATUS_ALREADY_APPLIED` and adds nothing.

---

## Roadmap

| Step | Scope                                                              | Status      |
| ---- | ------------------------------------------------------------------ | ----------- |
| 1    | Foundation: license, contributing guide, first decisions           | Done        |
| 2    | Inventory domain and the first use case, in plain Go with tests    | Done        |
| 3    | Inventory on PostgreSQL, running with Docker Compose               | Done        |
| 4    | Inventory contract in Protocol Buffers, served over ConnectRPC     | Done        |
| 5    | Matchmaking, sessions and Agones on a local Kubernetes cluster     | Planned     |
| 6    | Unreal Engine client plugin                                        | Planned     |

---

## Contributing

Read [CONTRIBUTING.md](CONTRIBUTING.md) before opening a pull request. Technical decisions live in [`docs/adr`](docs/adr/README.md).

---

## License

[Apache License 2.0](LICENSE).
