ALTER TABLE matches
  ADD COLUMN fleet text NOT NULL DEFAULT '',
  ADD COLUMN next_request_at timestamptz,
  ADD COLUMN closes_at timestamptz,
  ADD COLUMN server text,
  ADD COLUMN address text,
  ADD COLUMN port integer,
  ADD CHECK (num_nonnulls(server, address, port) IN (0, 3)),
  ADD CHECK (next_request_at IS NULL OR server IS NULL);

CREATE INDEX matches_next_request_idx ON matches (region, next_request_at) WHERE next_request_at IS NOT NULL;

CREATE INDEX matches_closing_idx ON matches (region, closes_at) WHERE closes_at IS NOT NULL;

CREATE TABLE full_regions (
  fleet text NOT NULL,
  region text NOT NULL,
  until timestamptz NOT NULL,
  PRIMARY KEY (fleet, region)
);
