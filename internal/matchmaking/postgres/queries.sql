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
SELECT id
FROM tickets
WHERE id = ANY (@ids::text[])
  AND (match_id IS NOT NULL OR cancelled OR expires_at <= @now);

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
SELECT matches.id AS match_id, matches.region, mates.team::smallint AS team, mates.player_ids
FROM tickets
JOIN matches ON matches.id = tickets.match_id
JOIN tickets AS mates ON mates.match_id = matches.id
WHERE tickets.id = @ticket_id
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
  AND NOT tickets.cancelled
ORDER BY waiting_players.player_id
FOR UPDATE SKIP LOCKED;

-- name: InsertMatches :exec
INSERT INTO matches (id, queue, region, formed_at)
SELECT unnest(@ids::text[]), @queue, unnest(@regions::text[]), @formed_at;

-- name: AssignTickets :exec
UPDATE tickets
SET match_id = assigned.match_id, team = assigned.team
FROM (
  SELECT unnest(@ids::text[]) AS id, unnest(@match_ids::text[]) AS match_id, unnest(@teams::smallint[]) AS team
) AS assigned
WHERE tickets.id = assigned.id;
