-- Reverses 000008_track_genres.up.sql.
--
-- The index is dropped implicitly with the table. No other migration references
-- track_genres, so nothing else has to be unwound.

DROP TABLE IF EXISTS track_genres;
