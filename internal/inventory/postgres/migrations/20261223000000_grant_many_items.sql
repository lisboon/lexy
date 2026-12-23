CREATE TABLE grant_items (
  grant_id text NOT NULL REFERENCES grants (id),
  item_id text NOT NULL,
  quantity bigint NOT NULL CHECK (quantity > 0),
  PRIMARY KEY (grant_id, item_id)
);

INSERT INTO grant_items (grant_id, item_id, quantity)
SELECT id, item_id, quantity
FROM grants;

ALTER TABLE grants
  DROP COLUMN item_id,
  DROP COLUMN quantity,
  ADD COLUMN reason text NOT NULL DEFAULT 'unknown',
  ADD COLUMN metadata jsonb NOT NULL DEFAULT '{}';

ALTER TABLE grants
  ALTER COLUMN reason DROP DEFAULT,
  ALTER COLUMN metadata DROP DEFAULT;
