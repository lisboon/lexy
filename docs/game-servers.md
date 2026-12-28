# Game Servers

A queue with a `fleet` gives each match a dedicated server from [Agones](https://agones.dev), and `GetTicket` answers with its address.

## Try It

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

Send the two tickets of the [matchmaking guide](matchmaking.md#follow-a-ticket). The match now has an address:

```json
{"status":"TICKET_STATUS_MATCHED","match":{"matchId":"VI6ITFQFYSI5SKZBAFCPGVBJE3","teams":[{"playerIds":["player-1"]},{"playerIds":["player-2"]}],"address":"172.18.0.2","port":7152}}
```

`kubectl get gameservers -L lexy.dev/match` shows which server it is.

## What the Studio Configures

The [queue](../examples/kubernetes/duel.yaml) says the fleet and how long a match can last, from `1m` to `24h`:

```yaml
fleet: duel-servers
maxDuration: 30m
```

The [cluster file](../examples/kubernetes/clusters.yaml) says where the fleets are. The example uses the cluster where Lexy runs. With regions, it has one cluster for each:

```yaml
clusters:
  - region: sa-east
    server: https://sa-east.example.com
    namespace: default
    tokenFile: /clusters/sa-east/token
    caFile: /clusters/sa-east/ca.crt
```

In each of these clusters, apply [`access.yaml`](../deploy/matchmaking/access.yaml), with the only permissions that Lexy needs: to ask for a server, to list the servers and to delete those of a match. [`token.yaml`](../examples/kubernetes/token.yaml) creates its token and certificate: mount them in the matchmaking pods.

## What the Game Server Does

| Moment | With the [SDK of Agones](https://agones.dev/site/docs/guides/client-sdks/) |
| --- | --- |
| It starts | Call `Ready` |
| It gets a match | Read the label `lexy.dev/match`, with the id of the match, and the annotation `lexy.dev/players`, with the players of each team: `[["player-1"],["player-2"]]` |
| The match ends | [Tell Lexy the result](#tell-the-result), then call `Shutdown` |
| Nobody joins | Call `Shutdown` |

Lexy closes a server that is still open at `maxDuration`, so set it above the longest match. The time counts from when the match is formed.

## Tell the Result

The game server calls `FinishMatch` with one of the tokens in `LEXY_SERVICE_TOKENS`. Never send this call from the game client: a player could choose the winner.

```bash
curl http://localhost:8081/lexy.matchmaking.v1.MatchmakingService/FinishMatch \
  -H "Authorization: Bearer local-development-token-never-use-it-elsewhere" \
  -H "Content-Type: application/json" \
  -d '{"matchId":"VI6ITFQFYSI5SKZBAFCPGVBJE3","result":{"winner":0,"score":[13,9]}}'
```

`result` is any JSON object of up to 64 KiB, and Lexy does not read it. Send numbers above 2^53 as text.

| Answer | What the game server does |
| --- | --- |
| 200 | Calls `Shutdown`. The same result sent again also answers 200 |
| 409 `already_exists` | Calls `Shutdown`. The match already has another result, and the first one stays |
| 400 `invalid_argument` or 401 `unauthenticated` | Writes it to the log and calls `Shutdown`: the call or the token is wrong |
| Any other, or none | Sends it again after 1 second. Lexy can be restarting |

The result stays in the column `result` of the table `matches` for 30 days, and your other services can receive it as an [event](events.md). A queue without a `fleet` also accepts it, from the server that the studio gave to the match.

## When a Server Crashes

Every 10 seconds, Lexy lists the servers of each cluster. A match without a result whose server is gone is lost: its column `lost_at` is filled and `lexy_lost_matches_total` goes up. So is a match that reaches `maxDuration` without a result.

* A game that does not call `FinishMatch` has every match lost.
* A result that arrives later is still saved, and then it is the one that counts.
* Agones takes 1 or 2 seconds to remove a server that crashed, and longer one that stopped answering. The servers of a machine that stopped stay until the machine leaves the cluster.

## When Something Fails

* Without a free server, the players go back to the queue with their place, and the servers that open go to the matches that wait longest. The log says `no game server is free` and the name of the fleet: raise its replicas, or correct the name.
* When a cluster does not answer, Lexy asks again for up to 15 seconds, then the players go back to the queue.
* To add the first fleet to a queue, stop every instance before you start one with the new file. An instance with the old file forms matches without a server.
* Only Lexy can take servers from the fleet of a queue. If another program does, and the game calls `Ready` again instead of `Shutdown`, Lexy can close a server in use.
* Before you remove a cluster from the file, remove its region from the queues and wait for its matches to end.
