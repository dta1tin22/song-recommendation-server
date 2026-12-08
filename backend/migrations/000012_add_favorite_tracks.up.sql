-- Tracks a user marked as a favorite. The primary key makes marking the same
-- track twice a no-op.
CREATE TABLE favorite_tracks (
    user_id    BIGINT      NOT NULL REFERENCES users(id)  ON DELETE CASCADE,
    track_id   BIGINT      NOT NULL REFERENCES tracks(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, track_id)
);

-- Serves the newest-first listing.
CREATE INDEX idx_favorite_tracks_user_created
    ON favorite_tracks (user_id, created_at DESC, track_id DESC);
