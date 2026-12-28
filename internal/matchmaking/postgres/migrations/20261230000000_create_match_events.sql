CREATE TABLE match_events (
  match_id text NOT NULL REFERENCES matches (id) ON DELETE CASCADE,
  type text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  sent_at timestamptz,
  PRIMARY KEY (match_id, type)
);

CREATE INDEX match_events_waiting_idx ON match_events (created_at) WHERE sent_at IS NULL;
