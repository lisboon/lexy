CREATE TABLE matches (
  id text PRIMARY KEY,
  queue text NOT NULL,
  formed_at timestamptz NOT NULL
);

CREATE TABLE tickets (
  id text PRIMARY KEY,
  queue text NOT NULL,
  player_ids text[] NOT NULL CHECK (cardinality(player_ids) > 0),
  signals jsonb NOT NULL,
  created_at timestamptz NOT NULL,
  expires_at timestamptz NOT NULL,
  cancelled boolean NOT NULL DEFAULT false,
  match_id text REFERENCES matches (id),
  team smallint,
  CHECK ((match_id IS NULL) = (team IS NULL)),
  CHECK (match_id IS NULL OR NOT cancelled)
);

CREATE INDEX tickets_waiting_idx ON tickets (queue, expires_at) WHERE match_id IS NULL AND NOT cancelled;

CREATE INDEX tickets_match_id_idx ON tickets (match_id) WHERE match_id IS NOT NULL;

CREATE TABLE waiting_players (
  player_id text PRIMARY KEY,
  ticket_id text NOT NULL REFERENCES tickets (id)
);

CREATE INDEX waiting_players_ticket_id_idx ON waiting_players (ticket_id);

CREATE TABLE queue_leases (
  queue text PRIMARY KEY,
  owner text NOT NULL,
  expires_at timestamptz NOT NULL
);
