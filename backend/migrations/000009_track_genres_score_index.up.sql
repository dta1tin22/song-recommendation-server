-- Genre search lists a genre's tracks best score first, so the genre index
-- carries the score too. Databases restored from the catalog dump already have
-- this definition; recreating it keeps every install the same.
DROP INDEX IF EXISTS idx_track_genres_genre;

CREATE INDEX idx_track_genres_genre ON track_genres (genre, score DESC);
