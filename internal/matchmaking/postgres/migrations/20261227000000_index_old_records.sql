CREATE INDEX matches_formed_at_idx ON matches (formed_at);

CREATE INDEX tickets_unmatched_idx ON tickets (queue, expires_at) WHERE match_id IS NULL;

DROP INDEX tickets_waiting_idx;
