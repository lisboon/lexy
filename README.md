<h1 align="center">Lexy</h1>
<p align="center">Open-source backend for multiplayer games: matchmaking, game servers and inventory.</p>

<p align="center">
  <a href="https://github.com/lisboon/lexy/actions/workflows/ci.yml"><img src="https://github.com/lisboon/lexy/actions/workflows/ci.yml/badge.svg?branch=main" alt="CI" /></a>
  <img src="https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white" alt="Go 1.27" />
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-Apache_2.0-blue" alt="Apache License 2.0" /></a>
</p>

Lexy puts players in a match, gives the match a dedicated server on Kubernetes through [Agones](https://agones.dev), and keeps what each player owns. You host it: two small Go services and PostgreSQL.

> **Early stage.** The contracts can change before version 1.0.

## Features

- **Matchmaking by goals.** Describe a good match in a file: close skill, balanced teams, low latency.
- **Simulator.** See the waits and the quality of the matches before any player does.
- **Game servers.** Each match gets its own server from an Agones fleet, and Lexy closes the ones that stay open too long.
- **Inventory.** Give, remove and trade items. A call that is sent twice counts once.
- **Match events.** Your services hear when a match forms, finishes or is lost, through NATS. Optional.
- **Ready to operate.** Kubernetes manifests, metrics and alerts for Prometheus.

## Quickstart

With Docker, start Lexy:

```bash
git clone https://github.com/lisboon/lexy.git && cd lexy
docker compose up -d
```

Send two players to a queue and ask for the match:

```bash
lexy() {
  curl "http://localhost:8081/lexy.matchmaking.v1.MatchmakingService/$1" -d "$2" \
    -H "Authorization: Bearer local-development-token-never-use-it-elsewhere" \
    -H "Content-Type: application/json"
}

lexy CreateTicket '{"ticketId":"ticket-1","queue":"duel","playerIds":["ana"],"signals":{"skill":1500}}'
lexy CreateTicket '{"ticketId":"ticket-2","queue":"duel","playerIds":["leo"],"signals":{"skill":1550}}'
lexy GetTicket '{"ticketId":"ticket-1","waitSeconds":30}'
```

```json
{"status":"TICKET_STATUS_MATCHED","match":{"matchId":"VI6ITFQF...","teams":[{"playerIds":["ana"]},{"playerIds":["leo"]}]}}
```

## How It Works

```
Your game backend ──► matchmaking ──► Agones ──► a server for the match
Your game servers ──► matchmaking (results) and inventory
                          │
                     PostgreSQL ──► NATS (optional) ──► your other services
```

The services speak HTTP with JSON, gRPC and [Connect](https://connectrpc.com). The contracts are in [`proto`](proto).

## Documentation

| Guide | What it answers |
| --- | --- |
| [Matchmaking](docs/matchmaking.md) | How to choose goals and regions, and simulate a queue |
| [Game Servers](docs/game-servers.md) | How a match gets its server, and what the game must do |
| [Match Events](docs/events.md) | How your services receive results and give rewards |
| [Inventory](docs/inventory.md) | How to give, trade and read items |
| [Run on Kubernetes](docs/kubernetes.md) | How to install, update and change a queue |
| [Operation](docs/operation.md) | Configuration, metrics and alerts |
| [Decisions](docs/adr/README.md) and [debts](docs/debts.md) | Why it is built this way, and what is missing |

## Roadmap

- [x] Inventory, matchmaking and game servers with Agones
- [x] Match events with NATS: formed, finished, lost
- [ ] Unreal Engine plugin
- [ ] Player login, with limits per player on Redis

## Contributing

Read [CONTRIBUTING.md](CONTRIBUTING.md) before you open a pull request.

## License

[Apache License 2.0](LICENSE)
