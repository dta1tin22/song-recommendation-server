-- Reverses 000006_track_release_cover_art.up.sql.
-- The table is a self-contained cache with no dependants, so it is dropped
-- outright. Indexes and constraints are dropped with it.
DROP TABLE IF EXISTS track_release_cover_art;
