package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gabehf/koito/internal/catalog"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
)

// GetTimedListens returns the dated listens of the timeframe, oldest first, with the lengths of
// their tracks. Listens of the same second are ordered by track ID. Undated listens are left out
// (see db.UndatedListenCutoff).
func (s *Sqlite) GetTimedListens(ctx context.Context, tf db.Timeframe) ([]db.TimedListen, error) {
	t1, t2 := db.TimeframeToTimeRange(tf)
	from := max(t1.Unix(), db.UndatedListenCutoff)
	rows, err := s.db.QueryContext(ctx, `
		SELECT l.listened_at, l.track_id, t.duration
		FROM listens l
		JOIN tracks t ON t.id = l.track_id
		WHERE l.listened_at BETWEEN ? AND ?
		ORDER BY l.listened_at, l.track_id`,
		from, t2.Unix())
	if err != nil {
		return nil, fmt.Errorf("GetTimedListens: %w", err)
	}
	defer rows.Close()

	var listens []db.TimedListen
	for rows.Next() {
		var l db.TimedListen
		if err := rows.Scan(&l.ListenedAt, &l.TrackID, &l.Duration); err != nil {
			return nil, fmt.Errorf("GetTimedListens: scan: %w", err)
		}
		listens = append(listens, l)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("GetTimedListens: %w", err)
	}
	return listens, nil
}

// GetArtistsOfListenedTracks returns the IDs of the artists credited on each track with a dated
// listen in the timeframe, by track ID, the same tracks GetTimedListens returns listens of.
func (s *Sqlite) GetArtistsOfListenedTracks(ctx context.Context, tf db.Timeframe) (map[int32][]int32, error) {
	t1, t2 := db.TimeframeToTimeRange(tf)
	from := max(t1.Unix(), db.UndatedListenCutoff)
	rows, err := s.db.QueryContext(ctx, `
		SELECT at2.track_id, at2.artist_id
		FROM artist_tracks at2
		WHERE at2.track_id IN (
			SELECT DISTINCT track_id FROM listens WHERE listened_at BETWEEN ? AND ?
		)
		ORDER BY at2.track_id, at2.artist_id`,
		from, t2.Unix())
	if err != nil {
		return nil, fmt.Errorf("GetArtistsOfListenedTracks: %w", err)
	}
	defer rows.Close()

	artists := make(map[int32][]int32)
	for rows.Next() {
		var trackID, artistID int32
		if err := rows.Scan(&trackID, &artistID); err != nil {
			return nil, fmt.Errorf("GetArtistsOfListenedTracks: scan: %w", err)
		}
		artists[trackID] = append(artists[trackID], artistID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("GetArtistsOfListenedTracks: %w", err)
	}
	return artists, nil
}

// CountListensBefore counts every listen before the given time, undated listens included, as
// the total number of listens does.
func (s *Sqlite) CountListensBefore(ctx context.Context, before time.Time) (int64, error) {
	var count int64
	err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM listens WHERE listened_at < ?`, before.Unix()).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("CountListensBefore: %w", err)
	}
	return count, nil
}

// CountListensByArtist counts the listens of each artist in the timeframe, by artist ID: the
// counts the top artists are ranked by (see GetTopArtistsPaginated). Artists without listens in
// the timeframe are left out.
func (s *Sqlite) CountListensByArtist(ctx context.Context, tf db.Timeframe) (map[int32]int64, error) {
	t1, t2 := db.TimeframeToTimeRange(tf)
	rows, err := s.db.QueryContext(ctx, `
		SELECT at2.artist_id, COUNT(*)
		FROM listens l
		JOIN artist_tracks at2 ON l.track_id = at2.track_id
		WHERE l.listened_at BETWEEN ? AND ?
		GROUP BY at2.artist_id`,
		t1.Unix(), t2.Unix())
	if err != nil {
		return nil, fmt.Errorf("CountListensByArtist: %w", err)
	}
	defer rows.Close()

	counts := make(map[int32]int64)
	for rows.Next() {
		var artistID int32
		var count int64
		if err := rows.Scan(&artistID, &count); err != nil {
			return nil, fmt.Errorf("CountListensByArtist: scan: %w", err)
		}
		counts[artistID] = count
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("CountListensByArtist: %w", err)
	}
	return counts, nil
}

// GetArtistReturns returns, for each artist with a dated listen in the timeframe, its number of
// dated listens and first dated listen in the timeframe, and its last dated listen before the
// timeframe (0 when there is none). The earlier listens are found through the
// (track_id, listened_at) index, so the whole history isn't scanned.
func (s *Sqlite) GetArtistReturns(ctx context.Context, tf db.Timeframe) ([]db.ArtistReturn, error) {
	t1, t2 := db.TimeframeToTimeRange(tf)
	from := max(t1.Unix(), db.UndatedListenCutoff)
	rows, err := s.db.QueryContext(ctx, `
		WITH period AS (
			SELECT at2.artist_id, COUNT(*) AS listens, MIN(l.listened_at) AS first_listen
			FROM listens l
			JOIN artist_tracks at2 ON at2.track_id = l.track_id
			WHERE l.listened_at BETWEEN ? AND ?
			GROUP BY at2.artist_id
		)
		SELECT p.artist_id, p.listens, p.first_listen,
			COALESCE((
				SELECT MAX(l2.listened_at)
				FROM artist_tracks at3
				JOIN listens l2 ON l2.track_id = at3.track_id
				WHERE at3.artist_id = p.artist_id AND l2.listened_at >= ? AND l2.listened_at < ?
			), 0)
		FROM period p
		ORDER BY p.artist_id`,
		from, t2.Unix(), db.UndatedListenCutoff, from)
	if err != nil {
		return nil, fmt.Errorf("GetArtistReturns: %w", err)
	}
	defer rows.Close()

	var returns []db.ArtistReturn
	for rows.Next() {
		var r db.ArtistReturn
		if err := rows.Scan(&r.ArtistID, &r.Listens, &r.FirstListen, &r.LastBefore); err != nil {
			return nil, fmt.Errorf("GetArtistReturns: scan: %w", err)
		}
		returns = append(returns, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("GetArtistReturns: %w", err)
	}
	return returns, nil
}

// CountListensWithArtists counts the listens of the timeframe crediting at least one of the given
// artists. A listen crediting several of them counts once, so the result never exceeds
// CountListens.
func (s *Sqlite) CountListensWithArtists(ctx context.Context, tf db.Timeframe, artistIDs []int32) (int64, error) {
	if len(artistIDs) == 0 {
		return 0, nil
	}
	t1, t2 := db.TimeframeToTimeRange(tf)
	args := []any{t1.Unix(), t2.Unix()}
	for _, id := range artistIDs {
		args = append(args, id)
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(artistIDs)), ",")
	var count int64
	err := s.db.QueryRowContext(ctx, fmt.Sprintf(`
		SELECT COUNT(*)
		FROM listens
		WHERE listened_at BETWEEN ? AND ?
		  AND track_id IN (SELECT track_id FROM artist_tracks WHERE artist_id IN (%s))`, placeholders),
		args...).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("CountListensWithArtists: %w", err)
	}
	return count, nil
}

// GetArtistBasics returns an artist's name, MusicBrainz ID and image, without the listen
// statistics GetArtist computes over the whole history.
func (s *Sqlite) GetArtistBasics(ctx context.Context, id int32) (*models.Artist, error) {
	var a models.Artist
	var mbzID, image sql.NullString
	err := s.db.QueryRowContext(ctx, `
		SELECT id, musicbrainz_id, image, name FROM artists_with_name WHERE id = ?`, id).
		Scan(&a.ID, &mbzID, &image, &a.Name)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("GetArtistBasics: %w", db.ErrNotFound)
	}
	if err != nil {
		return nil, fmt.Errorf("GetArtistBasics: %w", err)
	}
	a.MbzID = parseNullableUUID(mbzID)
	a.Image = catalog.BuildImageList(parseNullableUUID(image))
	return &a, nil
}

// GetTrackBasics returns a track's title, artists, album, length and image, without the listen
// statistics GetTrack computes over the whole history.
func (s *Sqlite) GetTrackBasics(ctx context.Context, id int32) (*models.Track, error) {
	var t models.Track
	var mbzID, image sql.NullString
	err := s.db.QueryRowContext(ctx, `
		SELECT t.id, t.musicbrainz_id, t.duration, t.release_id, t.title, r.image
		FROM tracks_with_title t
		JOIN releases r ON t.release_id = r.id
		WHERE t.id = ?`, id).
		Scan(&t.ID, &mbzID, &t.Duration, &t.AlbumID, &t.Title, &image)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("GetTrackBasics: %w", db.ErrNotFound)
	}
	if err != nil {
		return nil, fmt.Errorf("GetTrackBasics: %w", err)
	}
	t.MbzID = parseNullableUUID(mbzID)
	t.Image = catalog.BuildImageList(parseNullableUUID(image))
	if t.Artists, err = s.artistsForTrack(ctx, id); err != nil {
		return nil, fmt.Errorf("GetTrackBasics: artists: %w", err)
	}
	return &t, nil
}
