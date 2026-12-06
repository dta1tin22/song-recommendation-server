CREATE EXTENSION IF NOT EXISTS vector;

ALTER TABLE track_embeddings
    ADD COLUMN embedding halfvec(1280);

CREATE INDEX idx_track_embeddings_hnsw
    ON track_embeddings USING hnsw (embedding halfvec_cosine_ops)
    WITH (m = 16, ef_construction = 64);
