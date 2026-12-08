package sqlite

// Support for recognising tracks, albums and artists under their other names, so that a
// renamed or merged entry doesn't come back as a duplicate.

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/gabehf/koito/internal/models"
)

// keepMergedNames copies the names of the merged entry (fromId) to the entry it is merged into
// (toId), as other names: its main name with the source "Merge", its other names with their own
// source. table and column are the alias table and its ID column, such as "track_aliases" and
// "track_id"; they come from this package, never from input.
func keepMergedNames(ctx context.Context, tx *sql.Tx, table, column string, fromId, toId int32) error {
	if fromId == toId {
		return nil
	}
	query := fmt.Sprintf(`
		INSERT OR IGNORE INTO %[1]s (%[2]s, alias, source, is_primary)
		SELECT ?, alias, CASE WHEN is_primary = 1 THEN 'Merge' ELSE source END, 0
		FROM %[1]s WHERE %[2]s = ?`, table, column)
	if _, err := tx.ExecContext(ctx, query, toId, fromId); err != nil {
		return fmt.Errorf("keep merged names: %w", err)
	}
	return nil
}

// TracksByReleaseAndArtist lists the tracks of a release that credit the given artist, with their
// main name, MusicBrainz ID and artists.
func (s *Sqlite) TracksByReleaseAndArtist(ctx context.Context, releaseID, artistID int32) ([]*models.Track, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT t.id, t.musicbrainz_id, t.title FROM tracks_with_title t
		JOIN artist_tracks at2 ON at2.track_id = t.id
		WHERE t.release_id = ? AND at2.artist_id = ?`, releaseID, artistID)
	if err != nil {
		return nil, fmt.Errorf("TracksByReleaseAndArtist: %w", err)
	}
	var tracks []*models.Track
	for rows.Next() {
		var t models.Track
		var mbzID sql.NullString
		if err := rows.Scan(&t.ID, &mbzID, &t.Title); err != nil {
			rows.Close()
			return nil, fmt.Errorf("TracksByReleaseAndArtist: %w", err)
		}
		t.MbzID = parseNullableUUID(mbzID)
		t.AlbumID = releaseID
		tracks = append(tracks, &t)
	}
	err = rows.Err()
	rows.Close() // before the next queries: tests run on a single connection
	if err != nil {
		return nil, fmt.Errorf("TracksByReleaseAndArtist: %w", err)
	}
	for _, t := range tracks {
		if t.Artists, err = s.artistsForTrack(ctx, t.ID); err != nil {
			return nil, fmt.Errorf("TracksByReleaseAndArtist: artists: %w", err)
		}
	}
	return tracks, nil
}
