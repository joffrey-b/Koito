package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/gabehf/koito/internal/db"
)

func (s *Sqlite) GetListenActivity(ctx context.Context, opts db.ListenActivityOpts) ([]db.ListenActivityItem, error) {
	if opts.Month != 0 && opts.Year == 0 {
		return nil, errors.New("GetListenActivity: year must be specified with month")
	}
	if opts.Range == 0 {
		opts.Range = db.DefaultRange
	}

	t1, t2 := db.ListenActivityOptsToTimes(opts)

	loc := opts.Timezone

	var rows *sql.Rows
	var err error

	switch {
	case opts.ArtistID > 0:
		rows, err = s.db.QueryContext(ctx, `
			SELECT (l.listened_at / 900) * 900 AS hour_bucket, COUNT(*) AS listen_count
			FROM listens l
			JOIN artist_tracks at2 ON l.track_id = at2.track_id
			WHERE l.listened_at >= ? AND l.listened_at < ? AND at2.artist_id = ?
			GROUP BY hour_bucket`,
			t1.Unix(), t2.Unix(), opts.ArtistID,
		)
	case opts.AlbumID > 0:
		rows, err = s.db.QueryContext(ctx, `
			SELECT (l.listened_at / 900) * 900 AS hour_bucket, COUNT(*) AS listen_count
			FROM listens l
			JOIN tracks t ON l.track_id = t.id
			WHERE l.listened_at >= ? AND l.listened_at < ? AND t.release_id = ?
			GROUP BY hour_bucket`,
			t1.Unix(), t2.Unix(), opts.AlbumID,
		)
	case opts.TrackID > 0:
		rows, err = s.db.QueryContext(ctx, `
			SELECT (listened_at / 900) * 900 AS hour_bucket, COUNT(*) AS listen_count
			FROM listens
			WHERE listened_at >= ? AND listened_at < ? AND track_id = ?
			GROUP BY hour_bucket`,
			t1.Unix(), t2.Unix(), opts.TrackID,
		)
	default:
		rows, err = s.db.QueryContext(ctx, `
			SELECT (listened_at / 900) * 900 AS hour_bucket, COUNT(*) AS listen_count
			FROM listens
			WHERE listened_at >= ? AND listened_at < ?
			GROUP BY hour_bucket`,
			t1.Unix(), t2.Unix(),
		)
	}

	if err != nil {
		return nil, fmt.Errorf("GetListenActivity: %w", err)
	}
	defer rows.Close()

	countsByDay := make(map[time.Time]int)

	for rows.Next() {
		var hourUnix int64
		var count int
		if err := rows.Scan(&hourUnix, &count); err != nil {
			return nil, err
		}

		// Convert the UTC 15-minute block to the user's timezone. Every UTC offset is a multiple
		// of 15 minutes, so a block never straddles two local days.
		t := time.Unix(hourUnix, 0).In(loc)

		// Collapse it into its calendar day. StartOfDay also handles days without a midnight.
		day := db.StartOfDay(t.Year(), t.Month(), t.Day(), loc)

		countsByDay[day] += count
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Convert the map to the final slice and sort it chronologically
	activity := make([]db.ListenActivityItem, 0, len(countsByDay))
	for day, count := range countsByDay {
		activity = append(activity, db.ListenActivityItem{
			Start:   day,
			Listens: int64(count),
		})
	}

	sort.Slice(activity, func(i, j int) bool {
		return activity[i].Start.Before(activity[j].Start)
	})

	return activity, nil
}

func (s *Sqlite) GetListenStreak(ctx context.Context, opts db.ListenActivityOpts) (int, error) {
	loc := opts.Timezone
	if loc == nil {
		loc = time.UTC
	}

	now := time.Now().In(loc)
	endOfToday := time.Date(now.Year(), now.Month(), now.Day(), 23, 59, 59, 999999999, loc)

	var rows *sql.Rows
	var err error

	switch {
	case opts.ArtistID > 0:
		rows, err = s.db.QueryContext(ctx, `
			SELECT (l.listened_at / 3600) * 3600 AS hour_bucket
			FROM listens l
			JOIN artist_tracks at2 ON l.track_id = at2.track_id
			WHERE l.listened_at <= ? AND at2.artist_id = ?
			GROUP BY hour_bucket
			ORDER BY hour_bucket DESC`,
			endOfToday.Unix(), opts.ArtistID,
		)
	case opts.AlbumID > 0:
		rows, err = s.db.QueryContext(ctx, `
			SELECT (l.listened_at / 3600) * 3600 AS hour_bucket
			FROM listens l
			JOIN tracks t ON l.track_id = t.id
			WHERE l.listened_at <= ? AND t.release_id = ?
			GROUP BY hour_bucket
			ORDER BY hour_bucket DESC`,
			endOfToday.Unix(), opts.AlbumID,
		)
	case opts.TrackID > 0:
		rows, err = s.db.QueryContext(ctx, `
			SELECT (listened_at / 3600) * 3600 AS hour_bucket
			FROM listens
			WHERE listened_at <= ? AND track_id = ?
			GROUP BY hour_bucket
			ORDER BY hour_bucket DESC`,
			endOfToday.Unix(), opts.TrackID,
		)
	default:
		rows, err = s.db.QueryContext(ctx, `
			SELECT (listened_at / 3600) * 3600 AS hour_bucket
			FROM listens
			WHERE listened_at <= ?
			GROUP BY hour_bucket
			ORDER BY hour_bucket DESC`,
			endOfToday.Unix(),
		)
	}
	if err != nil {
		return 0, fmt.Errorf("GetListenStreak: %w", err)
	}
	defer rows.Close()

	daySet := make(map[time.Time]struct{})
	for rows.Next() {
		var hourUnix int64
		if err := rows.Scan(&hourUnix); err != nil {
			return 0, fmt.Errorf("GetListenStreak: %w", err)
		}
		t := time.Unix(hourUnix, 0).In(loc)
		day := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, loc)
		daySet[day] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}

	days := make([]time.Time, 0, len(daySet))
	for day := range daySet {
		days = append(days, day)
	}
	sort.Slice(days, func(i, j int) bool {
		return days[i].After(days[j])
	})

	if len(days) == 0 {
		return 0, nil
	}

	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	yesterday := today.AddDate(0, 0, -1)
	if days[0].Before(yesterday) {
		return 0, nil
	}

	streak := 0
	expected := days[0]
	for _, day := range days {
		if !day.Equal(expected) {
			break
		}
		streak++
		expected = expected.AddDate(0, 0, -1)
	}

	return streak, nil
}

// GetActiveDays counts the calendar days, in the timeframe's timezone, with at least one listen in
// the timeframe. Listens are grouped into 15-minute UTC buckets, which each fall within a single
// local day whatever the timezone (see habitBucketSeconds), then converted to local dates.
// Undated listens are not a day of activity (see db.UndatedListenCutoff).
func (s *Sqlite) GetActiveDays(ctx context.Context, tf db.Timeframe) (int, error) {
	t1, t2 := db.TimeframeToTimeRange(tf)
	loc := tf.Timezone
	if loc == nil {
		loc = time.UTC
	}
	from := max(t1.Unix(), db.UndatedListenCutoff)

	rows, err := s.db.QueryContext(ctx, `
		SELECT DISTINCT (listened_at / ?) * ?
		FROM listens
		WHERE listened_at BETWEEN ? AND ?`,
		habitBucketSeconds, habitBucketSeconds, from, t2.Unix())
	if err != nil {
		return 0, fmt.Errorf("GetActiveDays: %w", err)
	}
	defer rows.Close()

	type day struct {
		year  int
		month time.Month
		day   int
	}
	days := make(map[day]struct{})
	for rows.Next() {
		var bucket int64
		if err := rows.Scan(&bucket); err != nil {
			return 0, fmt.Errorf("GetActiveDays: scan: %w", err)
		}
		local := time.Unix(bucket, 0).In(loc)
		days[day{local.Year(), local.Month(), local.Day()}] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		return 0, fmt.Errorf("GetActiveDays: %w", err)
	}
	return len(days), nil
}

func (s *Sqlite) GetLongestListenStreak(ctx context.Context, opts db.ListenActivityOpts) (int, error) {
	loc := opts.Timezone
	if loc == nil {
		loc = time.UTC
	}

	now := time.Now().In(loc)
	endOfToday := time.Date(now.Year(), now.Month(), now.Day(), 23, 59, 59, 999999999, loc)

	var rows *sql.Rows
	var err error

	switch {
	case opts.ArtistID > 0:
		rows, err = s.db.QueryContext(ctx, `
			SELECT (l.listened_at / 3600) * 3600 AS hour_bucket
			FROM listens l
			JOIN artist_tracks at2 ON l.track_id = at2.track_id
			WHERE l.listened_at <= ? AND at2.artist_id = ?
			GROUP BY hour_bucket
			ORDER BY hour_bucket DESC`,
			endOfToday.Unix(), opts.ArtistID,
		)
	case opts.AlbumID > 0:
		rows, err = s.db.QueryContext(ctx, `
			SELECT (l.listened_at / 3600) * 3600 AS hour_bucket
			FROM listens l
			JOIN tracks t ON l.track_id = t.id
			WHERE l.listened_at <= ? AND t.release_id = ?
			GROUP BY hour_bucket
			ORDER BY hour_bucket DESC`,
			endOfToday.Unix(), opts.AlbumID,
		)
	case opts.TrackID > 0:
		rows, err = s.db.QueryContext(ctx, `
			SELECT (listened_at / 3600) * 3600 AS hour_bucket
			FROM listens
			WHERE listened_at <= ? AND track_id = ?
			GROUP BY hour_bucket
			ORDER BY hour_bucket DESC`,
			endOfToday.Unix(), opts.TrackID,
		)
	default:
		rows, err = s.db.QueryContext(ctx, `
			SELECT (listened_at / 3600) * 3600 AS hour_bucket
			FROM listens
			WHERE listened_at <= ?
			GROUP BY hour_bucket
			ORDER BY hour_bucket DESC`,
			endOfToday.Unix(),
		)
	}
	if err != nil {
		return 0, fmt.Errorf("GetListenStreak: %w", err)
	}
	defer rows.Close()

	daySet := make(map[time.Time]struct{})
	for rows.Next() {
		var hourUnix int64
		if err := rows.Scan(&hourUnix); err != nil {
			return 0, fmt.Errorf("GetLongestListenStreak: %w", err)
		}
		t := time.Unix(hourUnix, 0).In(loc)
		day := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, loc)
		daySet[day] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}

	days := make([]time.Time, 0, len(daySet))
	for day := range daySet {
		days = append(days, day)
	}
	sort.Slice(days, func(i, j int) bool {
		return days[i].After(days[j])
	})

	longest := 0
	current := 0
	for i, day := range days {
		if i == 0 {
			current = 1
			continue
		}
		if days[i-1].AddDate(0, 0, -1).Equal(day) {
			current++
		} else {
			if current > longest {
				longest = current
			}
			current = 1
		}
	}
	if current > longest {
		longest = current
	}

	return longest, nil
}
