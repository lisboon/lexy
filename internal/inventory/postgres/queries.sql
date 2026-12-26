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

-- name: ListTransactions :many
SELECT id, player_id, quantities, reason, metadata
FROM transactions
WHERE id = ANY (@ids::text[]);

-- name: ListStacks :many
SELECT player_id, item_id, quantity
FROM stacks
WHERE (player_id, item_id) IN (SELECT unnest(@player_ids::text[]), unnest(@item_ids::text[]));

-- name: ListPlayerStacks :many
SELECT item_id, quantity
FROM stacks
WHERE player_id = @player_id
  AND item_id > @after
ORDER BY item_id
LIMIT @max_stacks;

-- name: InsertTransactions :exec
INSERT INTO transactions (id, player_id, quantities, reason, metadata)
SELECT unnest(@ids::text[]), unnest(@player_ids::text[]), unnest(@quantities::jsonb[]), unnest(@reasons::text[]), unnest(@metadata::jsonb[]);

-- name: SaveStacks :exec
INSERT INTO stacks (player_id, item_id, quantity)
SELECT unnest(@player_ids::text[]), unnest(@item_ids::text[]), unnest(@quantities::bigint[])
ON CONFLICT (player_id, item_id) DO UPDATE
SET quantity = excluded.quantity;

-- name: DeleteStacks :exec
DELETE FROM stacks
WHERE (player_id, item_id) IN (SELECT unnest(@player_ids::text[]), unnest(@item_ids::text[]));

-- name: DeleteTransactions :execrows
WITH old AS (
  SELECT transactions.id
  FROM transactions
  WHERE transactions.created_at <= @before
  ORDER BY transactions.created_at
  LIMIT @max_transactions
  FOR UPDATE SKIP LOCKED
)
DELETE FROM transactions
USING old
WHERE transactions.id = old.id;
