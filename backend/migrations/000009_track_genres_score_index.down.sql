DROP INDEX IF EXISTS idx_track_genres_genre;

CREATE INDEX idx_track_genres_genre ON track_genres (genre);
