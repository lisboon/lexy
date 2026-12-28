# Match Events

Lexy can tell your other services what happens to each match, through [NATS JetStream](https://docs.nats.io/nats-concepts/jetstream). Set `LEXY_NATS_URL` in matchmaking to turn it on. Without it, no event is saved.

| Subject | When | Use it to |
| --- | --- | --- |
| `lexy.match.formed` | The players can connect | Tell the players, start a history |
| `lexy.match.finished` | The game server told the result | Give rewards, update the rating |
| `lexy.match.lost` | The server is gone and there is no result | Give back what the players paid to enter |

An event has everything about the match, so you do not need to ask Lexy again. `result` is only in `finished`, and `region`, `address` and `port` only in queues that use them:

```json
{
  "match": {
    "matchId": "VI6ITFQFYSI5SKZBAFCPGVBJE3",
    "teams": [{"playerIds": ["player-1"]}, {"playerIds": ["player-2"]}],
    "region": "sa-east",
    "address": "203.0.113.10",
    "port": 7152
  },
  "queue": "duel",
  "time": "2026-12-28T01:02:03Z",
  "result": {"winner": 0, "score": [13, 9]}
}
```

The contract is `MatchEvent`, in [`events.proto`](../proto/lexy/matchmaking/v1/events.proto).

## Receive the Events

With `docker compose up`, NATS is at `localhost:4222`. In Go:

```go
connection, err := nats.Connect("nats://localhost:4222")
// ...
bus, err := jetstream.New(connection)
// ...
consumer, err := bus.CreateOrUpdateConsumer(ctx, "LEXY_MATCHES", jetstream.ConsumerConfig{
	Durable: "rewards", FilterSubject: "lexy.match.finished",
})
// ...
consumer.Consume(func(message jetstream.Msg) {
	event := &matchmakingv1.MatchEvent{}
	if err := protojson.Unmarshal(message.Data(), event); err != nil {
		log.Print(err)
		return
	}
	if err := reward(event); err != nil {
		log.Print(err)
		return
	}
	message.Ack()
})
```

* **An event can come more than once.** Make the second time harmless. In the inventory, use the match id as `transactionId`: the items are given only once.
* **The order is not guaranteed.** `finished` can come before `formed`.
* **`finished` can come after `lost`**, when the result was late. Then `finished` is the one that counts.
* Confirm (`Ack`) only after your work is saved. NATS sends again what was not confirmed.

## Run NATS

* Set `sync_interval: always`, as in [`nats.conf`](../examples/kubernetes/nats.conf). Without it, a power failure loses the events of the last minutes, even those that NATS confirmed.
* Lexy creates the stream `LEXY_MATCHES`, which keeps the events for 7 days. To change it, such as to have 3 copies, create or edit the stream yourself: Lexy never changes one that exists.
* If NATS stops, the matches go on. The events wait in the database and are sent when it comes back.
* If NATS loses its disk, send the events again. They stay in the database for 30 days, with their match:

```sql
UPDATE match_events SET sent_at = NULL WHERE created_at > now() - interval '1 day';
```
