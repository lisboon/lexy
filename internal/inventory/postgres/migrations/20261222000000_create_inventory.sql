CREATE TABLE inventories (
  player_id text PRIMARY KEY
);

CREATE TABLE stacks (
  player_id text NOT NULL REFERENCES inventories (player_id),
  item_id text NOT NULL,
  quantity bigint NOT NULL CHECK (quantity > 0),
  PRIMARY KEY (player_id, item_id)
);

CREATE TABLE grants (
  id text PRIMARY KEY,
  player_id text NOT NULL REFERENCES inventories (player_id),
  item_id text NOT NULL,
  quantity bigint NOT NULL CHECK (quantity > 0),
  created_at timestamptz NOT NULL DEFAULT now()
);
