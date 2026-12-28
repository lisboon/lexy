-- name: InsertTicket :execrows
INSERT INTO tickets (id, queue, player_ids, signals, latencies, created_at, expires_at)
VALUES (@id, @queue, @player_ids, @signals, @latencies, @created_at, @expires_at)
ON CONFLICT (id) DO NOTHING;

-- name: ReleaseExpiredPlayers :exec
DELETE FROM waiting_players
WHERE player_id IN (
  SELECT waiting_players.player_id
  FROM waiting_players
  JOIN tickets ON tickets.id = waiting_players.ticket_id
  WHERE waiting_players.player_id = ANY (@player_ids::text[])
    AND tickets.expires_at <= @now
    AND tickets.match_id IS NULL
  ORDER BY waiting_players.player_id
  FOR UPDATE OF waiting_players
);

-- name: InsertWaitingPlayers :execrows
INSERT INTO waiting_players (player_id, ticket_id)
SELECT player_id, @ticket_id
FROM unnest(@player_ids::text[]) AS player_id
ORDER BY player_id
ON CONFLICT (player_id) DO NOTHING;

-- name: DeleteWaitingPlayers :exec
DELETE FROM waiting_players
WHERE ticket_id = ANY (@ticket_ids::text[]);

-- name: GetTicket :one
SELECT *
FROM tickets
WHERE id = @id;

-- name: ListSettledTickets :many
SELECT tickets.id
FROM tickets
LEFT JOIN matches ON matches.id = tickets.match_id
WHERE tickets.id = ANY (@ids::text[])
  AND CASE
    WHEN tickets.match_id IS NULL THEN tickets.cancelled OR tickets.expires_at <= @now
    ELSE matches.next_request_at IS NULL
  END;

-- name: LockTicket :one
SELECT *
FROM tickets
WHERE id = @id
FOR UPDATE;

-- name: CancelTicket :exec
UPDATE tickets
SET cancelled = true
WHERE id = @id;

-- name: ListWaitingTickets :many
SELECT *
FROM tickets
WHERE queue = @queue
  AND expires_at > @now
  AND match_id IS NULL
  AND NOT cancelled
ORDER BY created_at;

-- name: ListMatchPlayers :many
SELECT matches.id AS match_id, matches.region, coalesce(matches.address, '') AS address, coalesce(matches.port, 0) AS port, mates.team::smallint AS team, mates.player_ids
FROM tickets
JOIN matches ON matches.id = tickets.match_id
JOIN tickets AS mates ON mates.match_id = matches.id
WHERE tickets.id = @ticket_id
  AND matches.next_request_at IS NULL
ORDER BY mates.team, mates.created_at, mates.id;

-- name: LeaseQueue :execrows
INSERT INTO queue_leases (queue, owner, expires_at)
VALUES (@queue, @owner, now() + interval '3 seconds')
ON CONFLICT (queue) DO UPDATE
SET owner = excluded.owner, expires_at = excluded.expires_at
WHERE queue_leases.owner = excluded.owner
  OR queue_leases.expires_at <= now();

-- name: LockWaitingPlayers :many
SELECT tickets.id
FROM tickets
JOIN waiting_players ON waiting_players.ticket_id = tickets.id
WHERE tickets.id = ANY (@ids::text[])
  AND tickets.expires_at > @now
  AND tickets.match_id IS NULL
ORDER BY waiting_players.player_id
FOR UPDATE SKIP LOCKED;

-- name: InsertMatches :exec
INSERT INTO matches (id, queue, region, formed_at, fleet, next_request_at, closes_at)
SELECT unnest(@ids::text[]), @queue, unnest(@regions::text[]), @formed_at, @fleet, sqlc.narg(next_request_at)::timestamptz, sqlc.narg(closes_at)::timestamptz;

-- name: AssignTickets :exec
UPDATE tickets
SET match_id = assigned.match_id, team = assigned.team
FROM (
  SELECT unnest(@ids::text[]) AS id, unnest(@match_ids::text[]) AS match_id, unnest(@teams::smallint[]) AS team
) AS assigned
WHERE tickets.id = assigned.id;

-- name: ListFullRegions :many
SELECT region
FROM full_regions
WHERE fleet = @fleet
  AND until > @now;

-- name: ClaimPendingSessions :many
UPDATE matches
SET next_request_at = @claimed_until::timestamptz
WHERE id IN (
  SELECT pending.id
  FROM matches AS pending
  WHERE pending.region = @region
    AND pending.next_request_at <= @now::timestamptz
  ORDER BY pending.next_request_at
  LIMIT 100
  FOR UPDATE SKIP LOCKED
)
RETURNING id, queue, fleet, formed_at, next_request_at::timestamptz AS claimed_until;

-- name: ListTeams :many
SELECT match_id::text AS match_id, team::smallint AS team, player_ids, created_at
FROM tickets
WHERE match_id = ANY (@match_ids::text[])
ORDER BY team, created_at, id;

-- name: SaveServer :execrows
UPDATE matches
SET next_request_at = NULL, server = @server::text, address = @address::text, port = @port::integer
WHERE id = @id
  AND next_request_at = @claimed_until::timestamptz;

-- name: DeleteMatchedPlayers :exec
DELETE FROM waiting_players
USING tickets
WHERE tickets.id = waiting_players.ticket_id
  AND tickets.match_id = @match_id::text;

-- name: UndoMatch :execrows
UPDATE matches
SET next_request_at = NULL, closes_at = @closes_at::timestamptz
WHERE id = @id
  AND next_request_at = @claimed_until::timestamptz;

-- name: ReleaseTickets :exec
UPDATE tickets
SET match_id = NULL, team = NULL
WHERE match_id = @match_id::text;

-- name: ReleaseForgottenMatches :exec
WITH forgotten AS (
  UPDATE matches
  SET next_request_at = NULL, closes_at = @now::timestamptz
  WHERE matches.queue = @queue
    AND matches.next_request_at <= @asked_before::timestamptz
  RETURNING matches.id
)
UPDATE tickets
SET match_id = NULL, team = NULL
FROM forgotten
WHERE tickets.match_id = forgotten.id;

-- name: SaveFullRegion :exec
INSERT INTO full_regions (fleet, region, until)
SELECT fleet, region, @until
FROM matches
WHERE id = @match_id
ON CONFLICT (fleet, region) DO UPDATE
SET until = excluded.until;

-- name: ClaimOverdueSessions :many
UPDATE matches
SET closes_at = @claimed_until::timestamptz
WHERE id IN (
  SELECT overdue.id
  FROM matches AS overdue
  WHERE overdue.region = @region
    AND overdue.closes_at <= @now::timestamptz
    AND overdue.next_request_at IS NULL
  ORDER BY overdue.closes_at
  LIMIT 100
  FOR UPDATE SKIP LOCKED
)
RETURNING id;

-- name: ListOpenSessions :many
SELECT id, server::text AS server
FROM matches
WHERE region = @region
  AND closes_at IS NOT NULL
  AND server IS NOT NULL
  AND finished_at IS NULL
  AND lost_at IS NULL;

-- name: SaveLostMatches :many
UPDATE matches
SET lost_at = @now::timestamptz
WHERE id IN (
  SELECT lost.id
  FROM matches AS lost
  WHERE lost.id = ANY (@ids::text[])
    AND lost.server IS NOT NULL
    AND lost.finished_at IS NULL
    AND lost.lost_at IS NULL
  FOR UPDATE SKIP LOCKED
)
RETURNING id, queue;

-- name: SaveClosedSession :exec
WITH undone AS (
  DELETE FROM matches
  WHERE matches.id = @id
    AND matches.server IS NULL
)
UPDATE matches
SET closes_at = NULL
WHERE matches.id = @id
  AND matches.server IS NOT NULL;

-- name: FinishMatch :execrows
UPDATE matches
SET finished_at = @finished_at::timestamptz, result = @result
WHERE id = @id
  AND finished_at IS NULL
  AND (fleet = '' OR server IS NOT NULL);

-- name: GetResult :one
SELECT result
FROM matches
WHERE id = @id
  AND finished_at IS NOT NULL;

-- name: InsertEvents :exec
INSERT INTO match_events (match_id, type)
SELECT unnest(@match_ids::text[]), @type;

-- name: LockWaitingEvents :many
SELECT match_events.match_id, match_events.type, match_events.created_at, matches.queue, matches.region, coalesce(matches.address, '') AS address, coalesce(matches.port, 0) AS port, matches.result
FROM match_events
JOIN matches ON matches.id = match_events.match_id
WHERE match_events.sent_at IS NULL
ORDER BY match_events.created_at
LIMIT @max_events
FOR UPDATE OF match_events SKIP LOCKED;

-- name: SaveSentEvents :exec
UPDATE match_events
SET sent_at = now()
FROM (
  SELECT unnest(@match_ids::text[]) AS match_id, unnest(@types::text[]) AS type
) AS sent
WHERE match_events.match_id = sent.match_id
  AND match_events.type = sent.type;

-- name: DeleteMatches :execrows
WITH old AS (
  SELECT matches.id
  FROM matches
  WHERE matches.formed_at <= @before
    AND matches.closes_at IS NULL
  ORDER BY matches.formed_at
  LIMIT @max_matches
  FOR UPDATE SKIP LOCKED
), old_tickets AS (
  DELETE FROM tickets
  USING old
  WHERE tickets.match_id = old.id
)
DELETE FROM matches
USING old
WHERE matches.id = old.id;

-- name: DeleteUnmatchedTickets :execrows
WITH old AS (
  SELECT tickets.id
  FROM tickets
  WHERE tickets.expires_at <= @before
    AND tickets.match_id IS NULL
  LIMIT @max_tickets
  FOR UPDATE SKIP LOCKED
), old_players AS (
  DELETE FROM waiting_players
  USING old
  WHERE waiting_players.ticket_id = old.id
)
DELETE FROM tickets
USING old
WHERE tickets.id = old.id;
