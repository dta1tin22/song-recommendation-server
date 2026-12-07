-- Genre tags predicted per track by the audio classifier.
--
-- This table is read by the track metadata endpoint
-- (internal/track/repo.go: trackGenresQuery), which serves the tags of the
-- track's highest model_version only. The column set mirrors that query:
-- rank, genre and score for one (track, model_version) pair.
--
-- `model_version` follows track_embeddings: re-running the classifier writes a
-- new version instead of overwriting the previous tags, so a bad model can be
-- rolled back by deleting its rows. Readers pick MAX(model_version) per track.
--
-- `rank` is the classifier's 1-based ordering and the contract caps the list at
-- 10 tags; `score` is the confidence in 0..1. Both bounds are enforced here so
-- an importer bug cannot emit values the API contract forbids.
--
-- Rows are written by the indexing pipeline, which sets model_version
-- explicitly. This migration only defines the shape: the table starts empty and
-- a track without tags is served as "genres": [].

CREATE TABLE track_genres (
    track_id            BIGINT NOT NULL REFERENCES tracks(id) ON DELETE CASCADE,
    model_version       SMALLINT NOT NULL,
    rank                SMALLINT NOT NULL,
    genre               TEXT NOT NULL,
    score               REAL NOT NULL,

    PRIMARY KEY (track_id, model_version, rank),
    UNIQUE (track_id, model_version, genre),
    CONSTRAINT track_genres_model_version_positive CHECK (model_version > 0),
    CONSTRAINT track_genres_rank_range CHECK (rank BETWEEN 1 AND 10),
    CONSTRAINT track_genres_score_range CHECK (score >= 0 AND score <= 1)
);

-- The primary key already covers (track_id, model_version) prefix scans, so the
-- latest-version lookup in trackGenresQuery needs no extra index. This one
-- serves the reverse direction: "which tracks are tagged <genre>", which the
-- matcher will need once genre-aware filtering lands.
CREATE INDEX idx_track_genres_genre ON track_genres (genre);
