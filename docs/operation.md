# Operation

## Configuration

| Variable                        | Value                                                                                              |
| ------------------------------- | -------------------------------------------------------------------------------------------------- |
| `LEXY_DATABASE_URL`             | PostgreSQL connection string. Required. The service, the migrations and `pg_dump` use the same one |
| `LEXY_DATABASE_MAX_CONNECTIONS` | Largest number of connections of each instance. Default: the number of CPUs, and at least 4        |
| `LEXY_SERVICE_TOKENS`           | Tokens accepted from game servers, separated by commas, 32 characters or more. Required            |
| `LEXY_QUEUE_FILES`              | Files of the matchmaking queues, separated by commas. Required by matchmaking                      |
| `LEXY_CLUSTER_FILE`             | File of the clusters with Agones. Required when a queue has a `fleet`                              |
| `LEXY_NATS_URL`                 | Address of NATS, for the [match events](events.md). Without it, there are no events                |
| `LEXY_ADDRESS`                  | Address to listen on. Default `:8080`                                                              |
| `LEXY_METRICS_ADDRESS`          | Address of the metrics. Default `:9090`                                                            |

## Good to Know

* `GET /healthz` answers 200 while the service accepts requests. It does not check the database, so a database failure does not restart every instance.
* The services delete transactions, tickets and matches after 30 days. The items of the players stay. Until then, sending the same id again is safe.
* Run several instances of matchmaking for availability: one forms the matches of each queue, and `SELECT * FROM queue_leases` shows which.
* A log with `was slow` means that a round took more than 3 seconds.
* Keep the clocks of the machines synchronized (NTP): with a difference, a group that was told `EXPIRED` can still get a match.

## Metrics

`GET /metrics` on port 9090 answers in the Prometheus format, without a token: keep this port inside your network. With Docker Compose, `docker compose port matchmaking 9090` shows its local address.

| Metric                          | Shows                                                                    |
| ------------------------------- | ------------------------------------------------------------------------ |
| `lexy_waiting_tickets`          | Groups in the line of each queue                                         |
| `lexy_longest_wait_seconds`     | How long the oldest group in the line has waited                         |
| `lexy_ticket_lifetime_seconds`  | How long a ticket of the queue lives                                     |
| `lexy_ticket_wait_seconds`      | How long groups waited until they got a match, with its server if any    |
| `lexy_matches_total`            | Matches delivered                                                        |
| `lexy_lost_matches_total`       | Matches whose server was gone, or closed by Lexy, without a result       |
| `lexy_server_requests_total`    | Servers asked to each region, by result: `given`, `full` or `failed`     |
| `lexy_requests_total`           | Calls by method and code                                                 |
| `lexy_request_duration_seconds` | Duration of the calls. `GetTicket` includes the time it was told to wait |
| `lexy_task_*`                   | Runs, failures and time of the background tasks                          |
| `lexy_database_connections_*`   | Connections in use and the maximum                                       |

Only the instance that forms the matches of a queue shows its line, the others show 0: use `max by (queue)`. A group whose match waits for a server is no longer in the line: watch `lexy_server_requests_total`. Calls without a valid token are only in the log.

[`examples/metrics/alerts.yaml`](../examples/metrics/alerts.yaml) has alerts for a Prometheus that reads the metrics every 15 seconds. Remove `InventoryDown` or `MatchmakingDown` if you do not run that service.

## Backup

The `inventory` database has the items of the players. Copy it with the `pg_dump` of PostgreSQL 18, also while the service runs:

```bash
pg_dump --format=custom --file=inventory.dump "$LEXY_DATABASE_URL"
```

To restore, stop every instance of inventory, create an empty database with the same owner, and run this before you start them again:

```bash
pg_restore --exit-on-error --single-transaction --dbname="$LEXY_DATABASE_URL" inventory.dump
```

* What changed after the copy is lost. To lose less, use the point-in-time recovery of your PostgreSQL.
* `matchmaking` needs no backup: with an empty database, the groups enter the queue again. Lexy no longer closes the servers of the matches that it lost.

## Docker Compose

| Command                        | Effect                                                              |
| ------------------------------ | ------------------------------------------------------------------- |
| `docker compose up -d`         | Starts PostgreSQL and NATS, applies the migrations, starts the services |
| `docker compose up -d --build` | The same, after a code change                                       |
| `docker compose down`          | Stops everything and keeps the data                                 |
| `docker compose down -v`       | Stops everything and deletes the data                               |

| Port                | Service     | Change it with          |
| ------------------- | ----------- | ----------------------- |
| `127.0.0.1:8080`    | Inventory   | `LEXY_INVENTORY_PORT`   |
| `127.0.0.1:8081`    | Matchmaking | `LEXY_MATCHMAKING_PORT` |
| `127.0.0.1:5433`    | PostgreSQL  | `LEXY_POSTGRES_PORT`    |
| `127.0.0.1:4222`    | NATS        | `LEXY_NATS_PORT`        |

Each service has its own database, `inventory` and `matchmaking`, with `lexy` as user and password. These credentials and the token in the examples are for local development only.
