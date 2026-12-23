-- name: EnsureInventory :exec
INSERT INTO inventories (player_id)
VALUES (@player_id)
ON CONFLICT (player_id) DO NOTHING;

-- name: LockInventory :exec
SELECT player_id
FROM inventories
WHERE player_id = @player_id
FOR UPDATE;

-- name: InsertGrant :execrows
INSERT INTO grants (id, player_id, item_id, quantity)
VALUES (@id, @player_id, @item_id, @quantity)
ON CONFLICT (id) DO NOTHING;

-- name: GetGrant :one
SELECT id, player_id, item_id, quantity
FROM grants
WHERE id = @id;

-- name: ListStacks :many
SELECT item_id, quantity
FROM stacks
WHERE player_id = @player_id;

-- name: SaveStack :exec
INSERT INTO stacks (player_id, item_id, quantity)
VALUES (@player_id, @item_id, @quantity)
ON CONFLICT (player_id, item_id) DO UPDATE
SET quantity = excluded.quantity;
