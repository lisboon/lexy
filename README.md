<h1 align="center">Lexy</h1>
<p align="center">Lightweight open-source game backend for Kubernetes and Agones.</p>

<p align="center">
  <img src="https://img.shields.io/badge/Go-1.27-00ADD8?style=for-the-badge&logo=go" />
  <img src="https://img.shields.io/badge/Kubernetes-Agones-326CE5?style=for-the-badge&logo=kubernetes" />
  <img src="https://img.shields.io/badge/License-Apache_2.0-blue?style=for-the-badge" />
  <img src="https://img.shields.io/badge/Status-Under_construction-orange?style=for-the-badge" />
</p>

---

> **Under construction.** No usable release yet. Decisions are recorded in [`docs/adr`](docs/adr/README.md), and what is missing in [`docs/debts.md`](docs/debts.md).

## Summary

- [What Lexy Is](#what-lexy-is)
- [How It Works](#how-it-works)
- [Getting Started](#getting-started)
- [Try a Matchmaking Queue](#try-a-matchmaking-queue)
- [Give Each Match a Server](#give-each-match-a-server)
- [Run on Kubernetes](#run-on-kubernetes)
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
                                       ├── matchmaking   queue, tickets and game servers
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
| Runtime   | Docker, Kubernetes and Agones               |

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

| Variable               | Value                                                                                   |
| ---------------------- | --------------------------------------------------------------------------------------- |
| `LEXY_DATABASE_URL`    | PostgreSQL connection string. Required. `pool_max_conns` sets the size of the pool      |
| `LEXY_SERVICE_TOKENS`  | Tokens accepted from game servers, separated by commas, 32 characters or more. Required |
| `LEXY_QUEUE_FILES`     | Files of the matchmaking queues, separated by commas. Required by matchmaking           |
| `LEXY_CLUSTER_FILE`    | File of the clusters with Agones. Required when a queue has a `fleet`                   |
| `LEXY_ADDRESS`         | Address to listen on. Default `:8080`                                                   |
| `LEXY_METRICS_ADDRESS` | Address of the metrics. Default `:9090`                                                 |

`GET /healthz` answers 200 while the service accepts requests. It does not check the database, so a database failure does not restart every instance.

The services delete transactions, tickets and matches after 30 days. The items of the players stay. Until then, sending the same id again is safe.

Run several instances of matchmaking for availability: one forms the matches of each queue, and `SELECT * FROM queue_leases` shows which. A log with `was slow` means that a round took more than 3 seconds. Keep the clocks of the machines synchronized (NTP): with a difference, a group that was told `EXPIRED` can still get a match.

### Metrics

`GET /metrics` on port 9090 answers in the Prometheus format, without a token: keep this port inside your network. With Docker Compose, `docker compose port matchmaking 9090` shows its local address.

| Metric                          | Shows                                                                    |
| ------------------------------- | ------------------------------------------------------------------------ |
| `lexy_waiting_tickets`          | Groups in the line of each queue                                         |
| `lexy_longest_wait_seconds`     | How long the oldest group in the line has waited                         |
| `lexy_ticket_lifetime_seconds`  | How long a ticket of the queue lives                                     |
| `lexy_ticket_wait_seconds`      | How long groups waited until they got a match, with its server if any    |
| `lexy_matches_total`            | Matches delivered                                                        |
| `lexy_server_requests_total`    | Servers asked to each region, by result: `given`, `full` or `failed`     |
| `lexy_requests_total`           | Calls by method and code                                                 |
| `lexy_request_duration_seconds` | Duration of the calls. `GetTicket` includes the time it was told to wait |
| `lexy_task_*`                   | Runs, failures and time of the background tasks                          |
| `lexy_database_connections_*`   | Connections in use and the maximum                                       |

Only the instance that forms the matches of a queue shows its line, the others show 0: use `max by (queue)`. A group whose match waits for a server is no longer in the line: watch `lexy_server_requests_total`. Calls without a valid token are only in the log.

[`examples/metrics/alerts.yaml`](examples/metrics/alerts.yaml) has alerts for a Prometheus that reads the metrics every 15 seconds. Remove `InventoryDown` or `MatchmakingDown` if you do not run that service.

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
* `CancelTicket` takes a `ticketId` and leaves the queue. It fails once there is a match, even if the match still waits for its server.
* Sending the same ticket again, with the same signals and latencies, is safe. A player waits in one ticket at a time.
* Use a new `ticketId` each time a group enters a queue. An id that was cancelled or expired is refused, and one that has a match keeps that match.
* A new goal does not apply to groups that already wait: without its signal, they stay until their tickets expire. Add it to an empty queue, or create a queue with another name.
* This match has no game server. See [Give Each Match a Server](#give-each-match-a-server).

### Choose the Goals

The studio describes a good match with goals, and the simulator shows if they can be met before any player waits. It runs the same code as the queue. Requires [Go](https://go.dev/dl/) 1.27.5.

```bash
go run ./cmd/simulator examples/matchmaking/ranked.yaml examples/matchmaking/players.yaml
```

```
Queue ranked, one simulated day

GOAL            MATCHES AT THE IDEAL
skill spread    60.5%
skill balance   91.3%

REGION       MATCHES   MEDIAN LATENCY   95% UP TO   MEDIAN GAP IN A MATCH   95% UP TO
sa-east      1646      25 ms            60 ms       35 ms                   120 ms
us-east      2594      40 ms            130 ms      50 ms                   90 ms
eu-central   1699      25 ms            25 ms       0 ms                    95 ms
Any          5939      25 ms            110 ms      35 ms                   95 ms

GROUP OF   PLAYERS   AVERAGE WAIT   95% WAIT UP TO   NEVER MATCHED
1          24332     35s            1m32s            0.1%
2          14770     31s            1m31s            0.1%
3          11094     31s            1m31s            0.1%
5          9475      43s            2m15s            2.6%
Any        59671     34s            1m34s            0.5%

WHAT IF                   MATCHES WITH EVERY IDEAL   AVERAGE WAIT   95% WAIT UP TO   NEVER MATCHED   95% LATENCY UP TO
As configured             58.6%                      34s            1m34s            0.5%            110 ms
Patience of 45s           33.8%                      26s            1m7s             0.5%            130 ms
Patience of 3m0s          76.6%                      43s            3m0s             0.5%            90 ms
Without skill spread      10.6%                      25s            1m37s            0.6%            90 ms
Without skill balance     32.0%                      28s            1m31s            0.0%            90 ms
Only the nearest region   59.7%                      36s            1m44s            1.5%            90 ms
```

| Field of a goal | Value                                                                                       |
| --------------- | ------------------------------------------------------------------------------------------- |
| `signal`        | Name of a number the studio sends with each group, such as skill or playstyle               |
| `measure`       | `spread`, between any two groups of a match, or `balance`, between the averages of the teams |
| `ideal`         | Largest difference accepted until the `patience` of the queue ends                          |
| `limit`         | Largest difference accepted after it. Without it, any difference                            |
| `groupBonus`    | Points added to friends who play together, by group size. Only for `balance`                |

The players are invented, so use the report to compare goals, not to predict a launch. [`raid.yaml`](examples/matchmaking/raid.yaml) matches by playstyle, without a rank.

### Choose the Regions

Regions are optional. [`ranked.yaml`](examples/matchmaking/ranked.yaml) has three:

```yaml
regions:
  names: [sa-east, us-east, eu-central]
  ideal: 80
  limit: 160
```

The game measures the latency to each region, in milliseconds, and the ticket carries it:

```json
{"ticketId":"ticket-1","queue":"ranked","playerIds":["player-1"],"signals":{"skill":1500},"latenciesMs":{"sa-east":25,"us-east":130}}
```

* A group always accepts its nearest region, and the others up to `ideal`. Once it has waited for the `patience` of the queue, it accepts them up to `limit`. The match says its `region`.
* Send every region by default. For a player who wants only some regions, send only those.
* For friends, send the highest latency of the group to each region.
* Regions that the queue does not have are ignored. A ticket without any region of the queue is refused.
* Start with few regions: each one divides the players.
* To add the first regions, stop every instance before you start one with the new file. An instance with the old file forms matches at any distance and without a `region`.
* When a region is removed, or the first ones are added, the groups that wait without another region stay until their tickets expire. A match that waited for a server there returns its players to the queue after 1 minute.

---

## Give Each Match a Server

A queue with a `fleet` gives each match a dedicated server from [Agones](https://agones.dev), and `GetTicket` answers with its address.

Requires [kind](https://kind.sigs.k8s.io) and [kubectl](https://kubernetes.io/docs/tasks/tools/). Stop Docker Compose with `docker compose down`, and create a cluster with Agones:

```bash
kind create cluster --name lexy
kubectl create namespace agones-system
kubectl create -f https://raw.githubusercontent.com/agones-dev/agones/release-1.63.0/install/yaml/install.yaml
kubectl wait --for=condition=Available deployment --all -n agones-system --timeout=5m
```

Start Lexy, a PostgreSQL for tests and three game servers in it:

```bash
kubectl apply -k examples/kubernetes
kubectl wait --for=condition=Available deployment/lexy-matchmaking --timeout=5m
kubectl port-forward service/lexy-matchmaking 8081:8080
```

Send the two tickets of the [previous section](#try-a-matchmaking-queue). The match now has an address:

```json
{"status":"TICKET_STATUS_MATCHED","match":{"matchId":"VI6ITFQFYSI5SKZBAFCPGVBJE3","teams":[{"playerIds":["player-1"]},{"playerIds":["player-2"]}],"address":"172.18.0.2","port":7152}}
```

`kubectl get gameservers -L lexy.dev/match` shows which server it is.

### What the Studio Configures

The [queue](examples/kubernetes/duel.yaml) says the fleet and how long a match can last, from `1m` to `24h`:

```yaml
fleet: duel-servers
maxDuration: 30m
```

The [cluster file](examples/kubernetes/clusters.yaml) says where the fleets are. The example uses the cluster where Lexy runs. With regions, it has one cluster for each:

```yaml
clusters:
  - region: sa-east
    server: https://sa-east.example.com
    namespace: default
    tokenFile: /clusters/sa-east/token
    caFile: /clusters/sa-east/ca.crt
```

In each of these clusters, apply [`access.yaml`](deploy/matchmaking/access.yaml), with the only permissions that Lexy needs: to ask for a server and to delete the servers of a match. [`token.yaml`](examples/kubernetes/token.yaml) creates its token and certificate: mount them in the matchmaking pods.

### What the Game Server Does

| Moment | With the [SDK of Agones](https://agones.dev/site/docs/guides/client-sdks/) |
| --- | --- |
| It starts | Call `Ready` |
| It gets a match | Read the annotation `lexy.dev/players`, with the players of each team: `[["player-1"],["player-2"]]` |
| The match ends, or nobody joins | Call `Shutdown` |

Lexy closes a server that is still open at `maxDuration`, so set it above the longest match. The time counts from when the match is formed.

### When Something Fails

* Without a free server, the players go back to the queue with their place, and the servers that open go to the matches that wait longest. The log says `no game server is free` and the name of the fleet: raise its replicas, or correct the name.
* When a cluster does not answer, Lexy asks again for up to 15 seconds, then the players go back to the queue.
* To add the first fleet to a queue, stop every instance before you start one with the new file. An instance with the old file forms matches without a server.
* Only Lexy can take servers from the fleet of a queue. If another program does, and the game calls `Ready` again instead of `Shutdown`, Lexy can close a server in use.
* Before you remove a cluster from the file, remove its region from the queues and wait for its matches to end.

---

## Run on Kubernetes

Requires Kubernetes 1.30 or later and PostgreSQL 18, with one database for each service. The user of each database must be able to create tables.

Create one secret for each service, in the namespace of your fleets:

```bash
kubectl create secret generic lexy-matchmaking \
  --from-literal=LEXY_DATABASE_URL="postgres://user:password@host:5432/matchmaking" \
  --from-literal=LEXY_SERVICE_TOKENS="$(openssl rand -hex 32)"
```

Next to your queue files, write a `kustomization.yaml` and run `kubectl apply -k .`:

```yaml
resources:
  - https://github.com/lisboon/lexy//deploy/inventory?ref=v0.1.0
  - https://github.com/lisboon/lexy//deploy/matchmaking?ref=v0.1.0
configMapGenerator:
  - name: lexy-queues
    files: [duel.yaml, clusters.yaml]
    literals:
      - LEXY_QUEUE_FILES=/queues/duel.yaml
      - LEXY_CLUSTER_FILE=/queues/clusters.yaml
```

* Game servers in the cluster call `http://lexy-inventory:8080` and `http://lexy-matchmaking:8080`. Outside it, use your ingress, with TLS.
* To change a queue or the version, edit the files and apply again. The instances are replaced one by one, and each new one applies the migrations before it starts.
* Leave out a service that you do not use. Leave out `LEXY_CLUSTER_FILE` if no queue has a `fleet`.

---

## Roadmap

| Step | Scope                                                              | Status      |
| ---- | ------------------------------------------------------------------ | ----------- |
| 1    | Foundation: license, contributing guide, first decisions           | Done        |
| 2    | Inventory domain and the first use case, in plain Go with tests    | Done        |
| 3    | Inventory on PostgreSQL, running with Docker Compose               | Done        |
| 4    | Inventory contract in Protocol Buffers, served over ConnectRPC     | Done        |
| 5    | Matchmaking, sessions and Agones on a local Kubernetes cluster     | Done        |
| 6    | Match events with NATS JetStream: formed, ended, server lost       | Planned     |
| 7    | Player login, with limits per player on Redis                      | Planned     |
| 8    | Unreal Engine client plugin                                        | Planned     |

---

## Contributing

Read [CONTRIBUTING.md](CONTRIBUTING.md) before opening a pull request. Technical decisions live in [`docs/adr`](docs/adr/README.md).

---

## License

[Apache License 2.0](LICENSE).
