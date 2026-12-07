DROP INDEX idx_track_embeddings_hnsw;

ALTER TABLE track_embeddings
    DROP COLUMN embedding;
