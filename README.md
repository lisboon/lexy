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
                                       └── inventory     items and idempotent grants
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

## Roadmap

| Step | Scope                                                              | Status      |
| ---- | ------------------------------------------------------------------ | ----------- |
| 1    | Foundation: license, contributing guide, first decisions           | In progress |
| 2    | Inventory domain and the first use case, in plain Go with tests    | Planned     |
| 3    | Inventory on PostgreSQL, running with Docker Compose               | Planned     |
| 4    | Inventory contract in Protocol Buffers, served over ConnectRPC     | Planned     |
| 5    | Matchmaking, sessions and Agones on a local Kubernetes cluster     | Planned     |
| 6    | Unreal Engine client plugin                                        | Planned     |

---

## Contributing

Read [CONTRIBUTING.md](CONTRIBUTING.md) before opening a pull request. Technical decisions live in [`docs/adr`](docs/adr/README.md).

---

## License

[Apache License 2.0](LICENSE).
