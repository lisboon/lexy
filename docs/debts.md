# Known Debts

What is missing or incomplete, and when to come back to it. Remove a line in the pull request that solves it. Limits that were chosen are in the [ADRs](adr/README.md).

## Game Servers

| Debt | Effect | When |
| --- | --- | --- |
| When a machine stops, Agones still shows its servers as free until the machine leaves the cluster | New matches can go to a dead server, and its matches are not lost yet | Unreal plugin: queue again when the server does not answer |
| Any service token can finish any match | A stolen token can invent results | Before the first production use |
| Only the game knows that nobody joined | An empty server runs until `maxDuration` | Unreal plugin: close by itself after 1 minute |
| The game server cannot check who connects | Anyone with the address can try to join | Player login |
| Nobody can join a match that already started, and there are no private rooms | A player who leaves is not replaced | First game that needs it. `internal/session` may become a service |
| Only the first port of a server is returned | Games with a second port, such as voice, cannot use it | First game that needs it |
| One cluster per region | A region stops when its cluster stops, until its players accept another one | Several clusters in production |
| A cluster removed from the file is forgotten | Its servers are not closed at `maxDuration`, and the matches that waited for one keep their record | Before the first production use |
| The players of a match are an annotation of the server, up to 256 KiB | A match with thousands of players would get no server | First game above 1,000 players |
| The certificate of a cluster is read only when Lexy starts | A new certificate needs a restart | First cluster in the cloud |
| The token in the example never expires | A stolen token works until somebody replaces it | Before the first production use |
| Tested only with local clusters | The time between distant regions is unknown | First cluster in the cloud |

## Matchmaking

| Debt | Effect | When |
| --- | --- | --- |
| The latency comes from the game client | It can lie or be wrong | Unreal plugin measures it; compare with the game server |
| The simulator invents its players | Its numbers compare goals, not predict a launch | Record a real queue and simulate it |
| No difference between a new player and a known one | A strong player on a new account meets weak ones | Rating with a degree of doubt |
| Nothing compares the promise of the simulator with the matches played | The studio cannot see a goal that stopped working | First studio that needs it |
| The same `patience` serves goals and regions | They cannot be relaxed at different times | First game that needs it |
| Adding the first regions, a goal or a fleet needs care with who already waits | Every instance must stop, or groups wait until they expire | Before the first production use |
| A goal that is impossible to meet makes a round take seconds | With 20,000 tickets, the queue slows down | Load test |

## Data and Operation

| Debt | Effect | When |
| --- | --- | --- |
| The 30 days that records are kept cannot be changed | A studio that needs a longer history copies the tables | First studio that needs it |
| The services use the database user that applies the migrations | An attacker inside a service can change the tables | First studio that needs two users |
| No load test on real servers | Limits are known only on one laptop | Before the first production use |
| Instances depend on synchronized clocks (NTP) | A group that was told `EXPIRED` can get a match | If a studio cannot guarantee it |
| One PostgreSQL run stalled for seconds in a benchmark | Cause unknown, not seen again in 13 runs | Load test |
| No test notices if the read timeout of the servers is removed | A slow client could hold connections | Next change in `httpserver` |
| PostgreSQL 19 is out | Nothing is missing today | After its first fixes |

## Events

| Debt | Effect | When |
| --- | --- | --- |
| Only matches have events | Who needs changes of the inventory has to ask for them | First game that needs it |
| No example of NATS with 3 copies | With one, events wait while it restarts | First cluster in the cloud |
| Nothing shows how many events wait | An alert says that sending fails, not how late it is | Before the first production use |

## Planned Parts

| Part | Enters with |
| --- | --- |
| Redis | Limits of calls per player, or a queue too large for PostgreSQL ([ADR 0012](adr/0012-matchmaking-queue-in-postgresql.md)) |
| Player login | Games that call Lexy without a backend of their own |
| Unreal Engine plugin | After player login |
| Unique items and trades between players | First game that needs them |
| Protection of game servers against floods, such as Quilkin | First public game |
| Code of conduct, issue templates and security policy | First outside contributors |
