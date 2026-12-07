-- Reverses 000005_music_schema.up.sql.
--
-- Tables are dropped in reverse dependency order, so the join and child tables
-- go before the canonical tracks/artists rows they reference. Indexes are
-- dropped implicitly with their tables.
--
-- pg_trgm is intentionally left installed: it is database-scoped shared
-- infrastructure, and dropping it would cascade to any other trigram index.
-- DROP EXTENSION IF EXISTS pg_trgm;

DROP TABLE IF EXISTS track_embeddings;
DROP TABLE IF EXISTS track_artists;
DROP TABLE IF EXISTS track_recording_variants;
DROP TABLE IF EXISTS artists;
DROP TABLE IF EXISTS tracks;
