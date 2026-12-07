-- Cover Art Archive lookups cached per track/release.
--
-- One row records the Cover Art Archive (CAA) responses for a release that was
-- matched to a track. coverartarchive.org is slow and rate-limited, so this
-- table is a cache: the raw `images` JSONB keeps every CAA image entry, while
-- `image_url` is the chosen front-cover image. `image_url` may be NULL and
-- `images` may be `[]` for a release that has no art.
--
-- The primary key allows several releases per track (a track can appear on
-- multiple albums). `title_norm` is the normalized release title used by the
-- matcher; a track may cache only one release per normalized title.
--
-- `track_id` cascades so removing a track drops its cached art. Rows are
-- written by the importer, which sets `verified_at` explicitly.

CREATE TABLE track_release_cover_art (
    track_id            BIGINT NOT NULL REFERENCES tracks(id) ON DELETE CASCADE,
    release_mbid        UUID NOT NULL,
    release_title       TEXT NOT NULL,
    title_norm          TEXT NOT NULL,
    release_artist      TEXT,
    caa_release_url     TEXT NOT NULL,
    image_url           TEXT,
    images              JSONB NOT NULL DEFAULT '[]'::jsonb,
    verified_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    PRIMARY KEY (track_id, release_mbid),
    UNIQUE (track_id, title_norm)
);

CREATE INDEX idx_track_release_cover_art_release_mbid
    ON track_release_cover_art (release_mbid);
