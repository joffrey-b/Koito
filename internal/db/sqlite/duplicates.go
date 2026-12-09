package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/gabehf/koito/internal/db"
)

// The catalog as the duplicate finder compares it: every artist, album and track with listens,
// under its main name, with its number of listens.

// GetListenedArtists returns the artists with listens, credited on the listened tracks.
func (s *Sqlite) GetListenedArtists(ctx context.Context) ([]db.ListenedArtist, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT awn.id, awn.name, COUNT(*)
		FROM listens l
		JOIN artist_tracks at2 ON at2.track_id = l.track_id
		JOIN artists_with_name awn ON awn.id = at2.artist_id
		GROUP BY awn.id
		ORDER BY awn.id`)
	if err != nil {
		return nil, fmt.Errorf("GetListenedArtists: %w", err)
	}
	defer rows.Close()

	var artists []db.ListenedArtist
	for rows.Next() {
		var a db.ListenedArtist
		if err := rows.Scan(&a.ID, &a.Name, &a.Listens); err != nil {
			return nil, fmt.Errorf("GetListenedArtists: scan: %w", err)
		}
		artists = append(artists, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("GetListenedArtists: %w", err)
	}
	return artists, nil
}

// GetListenedAlbums returns the albums with listens, each with its main artist: a primary album
// artist first, in name order, as the album pages list them.
func (s *Sqlite) GetListenedAlbums(ctx context.Context) ([]db.ListenedAlbum, error) {
	rows, err := s.db.QueryContext(ctx, `
		WITH plays AS (
			SELECT t.release_id, COUNT(*) AS listens
			FROM listens l
			JOIN tracks t ON t.id = l.track_id
			GROUP BY t.release_id
		)
		SELECT p.release_id, rwt.title, p.listens,
			COALESCE((
				SELECT awn.name
				FROM artist_releases ar
				JOIN artists_with_name awn ON awn.id = ar.artist_id
				WHERE ar.release_id = p.release_id
				ORDER BY ar.is_primary DESC, awn.name
				LIMIT 1
			), '')
		FROM plays p
		JOIN releases_with_title rwt ON rwt.id = p.release_id
		ORDER BY p.release_id`)
	if err != nil {
		return nil, fmt.Errorf("GetListenedAlbums: %w", err)
	}
	defer rows.Close()

	var albums []db.ListenedAlbum
	for rows.Next() {
		var a db.ListenedAlbum
		if err := rows.Scan(&a.ID, &a.Title, &a.Listens, &a.Artist); err != nil {
			return nil, fmt.Errorf("GetListenedAlbums: scan: %w", err)
		}
		albums = append(albums, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("GetListenedAlbums: %w", err)
	}
	return albums, nil
}

// GetListenedTracks returns the tracks with listens, with their albums and their artists, primary
// artists first, then in name order, as the track pages list them.
func (s *Sqlite) GetListenedTracks(ctx context.Context) ([]db.ListenedTrack, error) {
	rows, err := s.db.QueryContext(ctx, `
		WITH plays AS (
			SELECT track_id, COUNT(*) AS listens FROM listens GROUP BY track_id
		)
		SELECT p.track_id, twt.title, twt.release_id, rwt.title, p.listens
		FROM plays p
		JOIN tracks_with_title twt ON twt.id = p.track_id
		JOIN releases_with_title rwt ON rwt.id = twt.release_id
		ORDER BY p.track_id`)
	if err != nil {
		return nil, fmt.Errorf("GetListenedTracks: %w", err)
	}
	var tracks []db.ListenedTrack
	index := make(map[int32]int)
	for rows.Next() {
		var t db.ListenedTrack
		if err := rows.Scan(&t.ID, &t.Title, &t.AlbumID, &t.Album, &t.Listens); err != nil {
			rows.Close()
			return nil, fmt.Errorf("GetListenedTracks: scan: %w", err)
		}
		index[t.ID] = len(tracks)
		tracks = append(tracks, t)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, fmt.Errorf("GetListenedTracks: %w", err)
	}

	// The artists of every track at once, rather than a query per track.
	rows, err = s.db.QueryContext(ctx, `
		SELECT at2.track_id, awn.name
		FROM artist_tracks at2
		JOIN artists_with_name awn ON awn.id = at2.artist_id
		ORDER BY at2.track_id, at2.is_primary DESC, awn.name`)
	if err != nil {
		return nil, fmt.Errorf("GetListenedTracks: artists: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var trackID int32
		var name string
		if err := rows.Scan(&trackID, &name); err != nil {
			return nil, fmt.Errorf("GetListenedTracks: artists: scan: %w", err)
		}
		if i, ok := index[trackID]; ok {
			tracks[i].Artists = append(tracks[i].Artists, name)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("GetListenedTracks: artists: %w", err)
	}
	return tracks, nil
}

// GetQuickRepeats returns the first limit dated listens of the same track as the listen just
// before them, less than maxGap seconds later, oldest first, and how many there are in all.
// Listens are ordered by time, then by track ID. Undated listens are left out: their gaps mean
// nothing (see db.UndatedListenCutoff).
func (s *Sqlite) GetQuickRepeats(ctx context.Context, maxGap int64, limit int) ([]db.QuickRepeat, int, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT track_id, listened_at, gap
		FROM (
			SELECT track_id, listened_at,
				listened_at - LAG(listened_at) OVER w AS gap,
				LAG(track_id) OVER w AS previous_track
			FROM listens
			WHERE listened_at >= ?
			WINDOW w AS (ORDER BY listened_at, track_id)
		)
		WHERE previous_track = track_id AND gap < ?
		ORDER BY listened_at, track_id`,
		db.UndatedListenCutoff, maxGap)
	if err != nil {
		return nil, 0, fmt.Errorf("GetQuickRepeats: %w", err)
	}
	var repeats []db.QuickRepeat
	total := 0
	for rows.Next() {
		total++
		if len(repeats) >= limit {
			continue
		}
		var r db.QuickRepeat
		if err := rows.Scan(&r.TrackID, &r.ListenedAt, &r.Gap); err != nil {
			rows.Close()
			return nil, 0, fmt.Errorf("GetQuickRepeats: scan: %w", err)
		}
		repeats = append(repeats, r)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, 0, fmt.Errorf("GetQuickRepeats: %w", err)
	}

	// Titles and artists, once per track.
	type info struct {
		title   string
		artists []string
	}
	infos := make(map[int32]info)
	for i, r := range repeats {
		in, ok := infos[r.TrackID]
		if !ok {
			// A track without a main title is still listed, without a title.
			err := s.db.QueryRowContext(ctx,
				`SELECT title FROM tracks_with_title WHERE id = ?`, r.TrackID).Scan(&in.title)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return nil, 0, fmt.Errorf("GetQuickRepeats: title: %w", err)
			}
			artists, err := s.artistsForTrack(ctx, r.TrackID)
			if err != nil {
				return nil, 0, fmt.Errorf("GetQuickRepeats: artists: %w", err)
			}
			for _, a := range artists {
				in.artists = append(in.artists, a.Name)
			}
			infos[r.TrackID] = in
		}
		repeats[i].Title, repeats[i].Artists = in.title, in.artists
	}
	return repeats, total, nil
}
