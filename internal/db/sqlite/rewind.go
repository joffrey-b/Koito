package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/gabehf/koito/internal/db"
)

// GetBiggestDay returns the calendar day of the timeframe, in its timezone, with the most listens,
// or nil when nothing was played. Ties go to the day with the most time listened, then to the
// earliest one. Undated listens are left out (see db.UndatedListenCutoff).
func (s *Sqlite) GetBiggestDay(ctx context.Context, tf db.Timeframe) (*db.DayListening, error) {
	t1, t2 := db.TimeframeToTimeRange(tf)
	loc := tf.Timezone
	if loc == nil {
		loc = time.UTC
	}
	from := max(t1.Unix(), db.UndatedListenCutoff)

	// 15-minute buckets each fall within one local day (see habitBucketSeconds).
	rows, err := s.db.QueryContext(ctx, `
		SELECT (l.listened_at / ?) * ? AS bucket, COUNT(*), COALESCE(SUM(t.duration), 0)
		FROM listens l
		JOIN tracks t ON t.id = l.track_id
		WHERE l.listened_at BETWEEN ? AND ?
		GROUP BY bucket`,
		habitBucketSeconds, habitBucketSeconds, from, t2.Unix())
	if err != nil {
		return nil, fmt.Errorf("GetBiggestDay: %w", err)
	}
	defer rows.Close()

	days := make(map[string]*db.DayListening)
	for rows.Next() {
		var bucket, listens, seconds int64
		if err := rows.Scan(&bucket, &listens, &seconds); err != nil {
			return nil, fmt.Errorf("GetBiggestDay: scan: %w", err)
		}
		date := time.Unix(bucket, 0).In(loc).Format("2006-01-02")
		day, ok := days[date]
		if !ok {
			day = &db.DayListening{Date: date}
			days[date] = day
		}
		day.Listens += listens
		day.Seconds += seconds
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("GetBiggestDay: %w", err)
	}

	var biggest *db.DayListening
	for _, day := range days {
		if biggest == nil ||
			day.Listens > biggest.Listens ||
			(day.Listens == biggest.Listens && day.Seconds > biggest.Seconds) ||
			(day.Listens == biggest.Listens && day.Seconds == biggest.Seconds && day.Date < biggest.Date) {
			biggest = day
		}
	}
	return biggest, nil
}

// GetBestDiscovery returns the artist discovered in the timeframe, i.e. first listened to in it as
// CountNewArtists defines it, that was played the most in it, and its number of listens in the
// timeframe. It returns 0, 0 when no artist was discovered. Ties go to the lowest artist ID.
func (s *Sqlite) GetBestDiscovery(ctx context.Context, tf db.Timeframe) (int32, int64, error) {
	t1, t2 := db.TimeframeToTimeRange(tf)
	var artistID int32
	var listens int64
	err := s.db.QueryRowContext(ctx, `
		WITH first AS (
			SELECT at2.artist_id, MIN(l.listened_at) AS first_listen
			FROM listens l
			JOIN artist_tracks at2 ON at2.track_id = l.track_id
			GROUP BY at2.artist_id
		)
		SELECT f.artist_id, COUNT(*) AS listens
		FROM listens l
		JOIN artist_tracks at2 ON at2.track_id = l.track_id
		JOIN first f ON f.artist_id = at2.artist_id
		WHERE l.listened_at BETWEEN ? AND ? AND f.first_listen BETWEEN ? AND ?
		GROUP BY f.artist_id
		ORDER BY listens DESC, f.artist_id ASC
		LIMIT 1`,
		t1.Unix(), t2.Unix(), t1.Unix(), t2.Unix()).Scan(&artistID, &listens)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, 0, nil
	}
	if err != nil {
		return 0, 0, fmt.Errorf("GetBestDiscovery: %w", err)
	}
	return artistID, listens, nil
}
