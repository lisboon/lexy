ALTER TABLE matches
  ADD COLUMN finished_at timestamptz,
  ADD COLUMN result json,
  ADD CHECK ((finished_at IS NULL) = (result IS NULL));
