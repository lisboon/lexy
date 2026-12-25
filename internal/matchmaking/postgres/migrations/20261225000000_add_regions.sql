ALTER TABLE tickets ADD COLUMN latencies jsonb NOT NULL DEFAULT '{}';

ALTER TABLE matches ADD COLUMN region text NOT NULL DEFAULT '';
