package sqlite

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/utils"
)

// AlbumsMissingImages returns up to limit albums that have no image, most played first, and the
// total number of albums without an image.
func (s *Sqlite) AlbumsMissingImages(ctx context.Context, limit int) ([]db.MissingImageItem, int64, error) {
	var total int64
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM releases_with_title WHERE image IS NULL`).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("AlbumsMissingImages: count: %w", err)
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT r.id, r.title, COUNT(l.track_id) AS listen_count
		FROM releases_with_title r
		LEFT JOIN tracks t ON t.release_id = r.id
		LEFT JOIN listens l ON l.track_id = t.id
		WHERE r.image IS NULL
		GROUP BY r.id, r.title
		ORDER BY listen_count DESC, r.id ASC
		LIMIT ?`, limit)
	if err != nil {
		return nil, 0, fmt.Errorf("AlbumsMissingImages: %w", err)
	}
	items, err := scanMissingImageItems(rows)
	if err != nil {
		return nil, 0, fmt.Errorf("AlbumsMissingImages: %w", err)
	}

	// The rows are closed by now, so the connection is free for the artist lookups.
	for i := range items {
		artists, err := s.artistsForRelease(ctx, items[i].ID)
		if err != nil {
			return nil, 0, fmt.Errorf("AlbumsMissingImages: artists: %w", err)
		}
		items[i].Artists = utils.FlattenSimpleArtistNames(artists)
	}
	return items, total, nil
}

// ArtistsMissingImages returns up to limit artists that have no image, most played first, and
// the total number of artists without an image.
func (s *Sqlite) ArtistsMissingImages(ctx context.Context, limit int) ([]db.MissingImageItem, int64, error) {
	var total int64
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM artists_with_name WHERE image IS NULL`).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("ArtistsMissingImages: count: %w", err)
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT a.id, a.name, COUNT(l.track_id) AS listen_count
		FROM artists_with_name a
		LEFT JOIN artist_tracks at2 ON at2.artist_id = a.id
		LEFT JOIN listens l ON l.track_id = at2.track_id
		WHERE a.image IS NULL
		GROUP BY a.id, a.name
		ORDER BY listen_count DESC, a.id ASC
		LIMIT ?`, limit)
	if err != nil {
		return nil, 0, fmt.Errorf("ArtistsMissingImages: %w", err)
	}
	items, err := scanMissingImageItems(rows)
	if err != nil {
		return nil, 0, fmt.Errorf("ArtistsMissingImages: %w", err)
	}
	return items, total, nil
}

// scanMissingImageItems reads (id, name, listen_count) rows and always closes them.
func scanMissingImageItems(rows *sql.Rows) ([]db.MissingImageItem, error) {
	defer rows.Close()
	items := make([]db.MissingImageItem, 0)
	for rows.Next() {
		var item db.MissingImageItem
		if err := rows.Scan(&item.ID, &item.Name, &item.ListenCount); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, rows.Close()
}
