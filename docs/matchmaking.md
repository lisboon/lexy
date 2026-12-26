# Matchmaking

The studio describes a good match in a [queue file](../examples/matchmaking/duel.yaml), and Lexy forms the matches.

## Follow a Ticket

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
* This match has no game server. See [Game Servers](game-servers.md).

## Choose the Goals

The queue file lists the goals of a good match, and the simulator shows if they can be met before any player waits. It runs the same code as the queue. Requires [Go](https://go.dev/dl/) 1.27.5.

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

The players are invented, so use the report to compare goals, not to predict a launch. [`raid.yaml`](../examples/matchmaking/raid.yaml) matches by playstyle, without a rank.

## Choose the Regions

Regions are optional. [`ranked.yaml`](../examples/matchmaking/ranked.yaml) has three:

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
