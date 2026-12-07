package track

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// The four statements below are sent as one pgx batch. They are intentionally
// separate: joining tracks, artists, genres and releases in one result set would
// multiply the relations JSONB blob and the release rows once per related row.
const (
	trackMetadataQuery = `
		SELECT id, primary_mbid, acoustid_id, title,
		       artist_display, primary_album, duration_ms, release_year,
		       relations
		FROM tracks
		WHERE id = $1
	`

	trackArtistsQuery = `
		SELECT a.id, a.mbid, a.name, a.sort_name, ta.join_phrase, ta.position
		FROM track_artists ta
		JOIN artists a ON a.id = ta.artist_id
		WHERE ta.track_id = $1
		ORDER BY ta.position ASC, a.id ASC
	`

	trackGenresQuery = `
		SELECT rank, genre, score
		FROM track_genres
		WHERE track_id = $1
		  AND model_version = (
		      SELECT MAX(model_version) FROM track_genres WHERE track_id = $1
		  )
		ORDER BY rank ASC, genre ASC
	`

	trackReleasesQuery = `
		SELECT release_title, release_artist, release_mbid
		FROM track_release_cover_art
		WHERE track_id = $1
		ORDER BY title_norm ASC, release_mbid ASC
	`
)

// PostgresRepository is the pgx-backed Repository. It is read-only: writes
// belong to the import/indexing pipeline.
type PostgresRepository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

var _ Repository = (*PostgresRepository)(nil)

// GetTrackMetadata reads the track and its related rows in one batch. A
// non-positive id cannot match a row and is answered as a miss without touching
// the database.
func (r *PostgresRepository) GetTrackMetadata(ctx context.Context, id int64) (*TrackMetadataRow, error) {
	if id <= 0 {
		return nil, ErrTrackNotFound
	}

	batch := &pgx.Batch{}
	batch.Queue(trackMetadataQuery, id)
	batch.Queue(trackArtistsQuery, id)
	batch.Queue(trackGenresQuery, id)
	batch.Queue(trackReleasesQuery, id)

	results := r.pool.SendBatch(ctx, batch)
	defer results.Close()

	track, err := scanTrackRow(results.QueryRow())
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrTrackNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get track metadata: scan track: %w", err)
	}

	artists, err := scanArtists(results)
	if err != nil {
		return nil, fmt.Errorf("get track metadata: scan artists: %w", err)
	}

	genres, err := scanGenres(results)
	if err != nil {
		return nil, fmt.Errorf("get track metadata: scan genres: %w", err)
	}

	releases, err := scanReleases(results)
	if err != nil {
		return nil, fmt.Errorf("get track metadata: scan releases: %w", err)
	}

	return &TrackMetadataRow{
		Track:    track,
		Artists:  artists,
		Genres:   genres,
		Releases: releases,
	}, nil
}

func scanTrackRow(row pgx.Row) (TrackRow, error) {
	var (
		track     TrackRow
		relations []byte
	)

	err := row.Scan(
		&track.ID,
		&track.MBID,
		&track.AcoustID,
		&track.Title,
		&track.ArtistDisplay,
		&track.PrimaryAlbum,
		&track.DurationMS,
		&track.ReleaseYear,
		&relations,
	)
	if err != nil {
		return TrackRow{}, err
	}

	track.Relations = json.RawMessage(relations)

	return track, nil
}

func scanArtists(results pgx.BatchResults) ([]ArtistRow, error) {
	rows, err := results.Query()
	if err != nil {
		return nil, err
	}

	artists := make([]ArtistRow, 0)
	for rows.Next() {
		var artist ArtistRow
		if err := rows.Scan(
			&artist.ID,
			&artist.MBID,
			&artist.Name,
			&artist.SortName,
			&artist.JoinPhrase,
			&artist.Position,
		); err != nil {
			rows.Close()
			return nil, err
		}

		artists = append(artists, artist)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}

	rows.Close()

	return artists, nil
}

func scanGenres(results pgx.BatchResults) ([]GenreRow, error) {
	rows, err := results.Query()
	if err != nil {
		return nil, err
	}

	genres := make([]GenreRow, 0)
	for rows.Next() {
		var genre GenreRow
		if err := rows.Scan(&genre.Rank, &genre.Genre, &genre.Score); err != nil {
			rows.Close()
			return nil, err
		}

		genres = append(genres, genre)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}

	rows.Close()

	return genres, nil
}

func scanReleases(results pgx.BatchResults) ([]ReleaseRow, error) {
	rows, err := results.Query()
	if err != nil {
		return nil, err
	}

	releases := make([]ReleaseRow, 0)
	for rows.Next() {
		var release ReleaseRow
		if err := rows.Scan(&release.Title, &release.Artist, &release.MBID); err != nil {
			rows.Close()
			return nil, err
		}

		releases = append(releases, release)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}

	rows.Close()

	return releases, nil
}
