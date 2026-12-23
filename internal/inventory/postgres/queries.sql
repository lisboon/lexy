-- name: EnsureInventories :many
INSERT INTO inventories (player_id)
SELECT unnest(@player_ids::text[])
ON CONFLICT (player_id) DO NOTHING
RETURNING player_id;

-- name: DeleteInventories :exec
DELETE FROM inventories
WHERE player_id = ANY (@player_ids::text[]);

-- name: LockInventories :exec
SELECT player_id
FROM inventories
WHERE player_id = ANY (@player_ids::text[])
ORDER BY player_id
FOR UPDATE;

-- name: ListGrants :many
SELECT grants.id, grants.player_id, grants.reason, grants.metadata, grant_items.item_id, grant_items.quantity
FROM grants
JOIN grant_items ON grant_items.grant_id = grants.id
WHERE grants.id = ANY (@ids::text[]);

-- name: ListStacks :many
SELECT player_id, item_id, quantity
FROM stacks
WHERE player_id = ANY (@player_ids::text[])
  AND item_id = ANY (@item_ids::text[]);

-- name: InsertGrants :exec
INSERT INTO grants (id, player_id, reason, metadata)
SELECT unnest(@ids::text[]), unnest(@player_ids::text[]), unnest(@reasons::text[]), unnest(@metadata::jsonb[]);

-- name: InsertGrantItems :exec
INSERT INTO grant_items (grant_id, item_id, quantity)
SELECT unnest(@grant_ids::text[]), unnest(@item_ids::text[]), unnest(@quantities::bigint[]);

-- name: SaveStacks :exec
INSERT INTO stacks (player_id, item_id, quantity)
SELECT unnest(@player_ids::text[]), unnest(@item_ids::text[]), unnest(@quantities::bigint[])
ON CONFLICT (player_id, item_id) DO UPDATE
SET quantity = excluded.quantity;
