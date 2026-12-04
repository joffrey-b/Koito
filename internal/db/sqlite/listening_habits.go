package sqlite

import (
	"context"
	"fmt"
	"time"

	"github.com/gabehf/koito/internal/db"
)

// habitBucketSeconds is the size of the UTC buckets listens are grouped in before being converted to
// local time. Every timezone offset is a multiple of 15 minutes (e.g. +05:45 in Nepal), so a
// 15-minute bucket always falls into a single local hour.
const habitBucketSeconds = 15 * 60

// GetListeningHabits groups the listens of a timeframe by local hour of the day and day of the
// week, in the timeframe's timezone. Undated listens are left out (see db.UndatedListenCutoff).
func (s *Sqlite) GetListeningHabits(ctx context.Context, tf db.Timeframe) (*db.ListeningHabits, error) {
	t1, t2 := db.TimeframeToTimeRange(tf)
	loc := tf.Timezone
	if loc == nil {
		loc = time.UTC
	}
	from := max(t1.Unix(), db.UndatedListenCutoff)

	rows, err := s.db.QueryContext(ctx, `
		SELECT (l.listened_at / ?) * ? AS bucket, COUNT(*), COALESCE(SUM(t.duration), 0)
		FROM listens l
		JOIN tracks t ON t.id = l.track_id
		WHERE l.listened_at BETWEEN ? AND ?
		GROUP BY bucket`,
		habitBucketSeconds, habitBucketSeconds, from, t2.Unix())
	if err != nil {
		return nil, fmt.Errorf("GetListeningHabits: %w", err)
	}
	defer rows.Close()

	habits := new(db.ListeningHabits)
	for rows.Next() {
		var bucket, listens, seconds int64
		if err := rows.Scan(&bucket, &listens, &seconds); err != nil {
			return nil, fmt.Errorf("GetListeningHabits: scan: %w", err)
		}
		local := time.Unix(bucket, 0).In(loc)

		hour := &habits.ByHour[local.Hour()]
		hour.Listens += listens
		hour.Seconds += seconds

		day := &habits.ByWeekday[local.Weekday()]
		day.Listens += listens
		day.Seconds += seconds
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("GetListeningHabits: %w", err)
	}
	return habits, nil
}
