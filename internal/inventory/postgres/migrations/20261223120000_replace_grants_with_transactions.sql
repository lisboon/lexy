CREATE TABLE transactions (
  id text PRIMARY KEY,
  player_id text NOT NULL REFERENCES inventories (player_id),
  quantities jsonb NOT NULL,
  reason text NOT NULL,
  metadata jsonb NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);

INSERT INTO transactions (id, player_id, quantities, reason, metadata, created_at)
SELECT grants.id, grants.player_id, jsonb_object_agg(grant_items.item_id, grant_items.quantity), grants.reason, grants.metadata, grants.created_at
FROM grants
JOIN grant_items ON grant_items.grant_id = grants.id
GROUP BY grants.id;

DROP TABLE grant_items;

DROP TABLE grants;
