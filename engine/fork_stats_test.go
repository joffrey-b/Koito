package engine_test

// Integration tests for the fork's statistics fixes. Fork tests live in their own files so that
// upstream changes to long_test.go merge without conflicts.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/gabehf/koito/engine/handlers"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// getAllTimeStats bypasses the stats cache with a unique, otherwise ignored, query parameter.
func getAllTimeStats(t *testing.T) handlers.StatsResponse {
	t.Helper()
	return getStats(t, "period=all_time")
}

func getStats(t *testing.T, query string) handlers.StatsResponse {
	t.Helper()
	resp, err := http.Get(fmt.Sprintf("%s/apis/web/v1/stats?%s&nocache=%d", host(), query, time.Now().UnixNano()))
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var stats handlers.StatsResponse
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&stats), "stats response must be valid JSON")
	return stats
}

// Upstream issue #301: on an empty database the averages divided by zero, the NaN result could not
// be encoded, and the endpoint answered 200 with an empty body.
func TestStatsEmptyDatabase(t *testing.T) {
	truncateTestData(t)
	stats := getAllTimeStats(t)
	assert.EqualValues(t, 0, stats.ListenCount)
	assert.EqualValues(t, 0, stats.DaysActive)
	assert.EqualValues(t, 0, stats.AvgDailyPlays)
	assert.EqualValues(t, 0, stats.TracksPerArtist)
	assert.EqualValues(t, 0, stats.AlbumsPerArtist)
}

// Upstream issue #393: listens imported without a date are stored as 1970-01-01. They count in the
// totals but not as a day of activity, nor in the average daily plays.
func TestStatsIgnoreUndatedListens(t *testing.T) {
	truncateTestData(t)
	t.Run("Submit Listens", doSubmitListens)
	before := getAllTimeStats(t)

	for i := range 5 {
		require.NoError(t, store.Exec(`
			INSERT INTO listens (track_id, listened_at, user_id)
			SELECT id, ?, 1 FROM tracks ORDER BY id LIMIT 1`, i*3600))
	}
	after := getAllTimeStats(t)

	assert.EqualValues(t, before.ListenCount+5, after.ListenCount)
	assert.Equal(t, before.DaysActive, after.DaysActive)
	assert.Equal(t, before.AvgDailyPlays, after.AvgDailyPlays)
	assert.NotZero(t, after.AvgDailyPlays)

	// Only undated listens: no active day, and no division by zero.
	require.NoError(t, store.Exec(`DELETE FROM listens WHERE listened_at >= 86400`))
	onlyUndated := getAllTimeStats(t)
	assert.EqualValues(t, 5, onlyUndated.ListenCount)
	assert.EqualValues(t, 0, onlyUndated.DaysActive)
	assert.EqualValues(t, 0, onlyUndated.AvgDailyPlays)
}

// Active days are calendar days in the user's timezone, counted within the requested timeframe.
func TestStatsActiveDays(t *testing.T) {
	truncateTestData(t)
	t.Run("Submit Listens", doSubmitListens)
	require.NoError(t, store.Exec(`DELETE FROM listens`))

	// 22:30 and 23:30 UTC on 10 March: one UTC day, but 23:30 and 00:30 in Paris.
	late := time.Date(2026, 3, 10, 22, 30, 0, 0, time.UTC)
	later := late.Add(time.Hour)
	// A week later, outside the window queried below.
	nextWeek := late.AddDate(0, 0, 7)
	for _, ts := range []time.Time{late, later, nextWeek} {
		require.NoError(t, store.Exec(`
			INSERT INTO listens (track_id, listened_at, user_id)
			SELECT id, ?, 1 FROM tracks ORDER BY id LIMIT 1`, ts.Unix()))
	}

	assert.Equal(t, 2, getStats(t, "period=all_time&tz=UTC").DaysActive)
	paris := getStats(t, "period=all_time&tz=Europe/Paris")
	assert.Equal(t, 3, paris.DaysActive)
	assert.EqualValues(t, 1, paris.AvgDailyPlays)

	// Only the first week: 2 listens on 1 UTC day, not divided by every active day ever.
	window := fmt.Sprintf("from=%d&to=%d&tz=UTC", late.Add(-time.Hour).Unix(), late.AddDate(0, 0, 3).Unix())
	week := getStats(t, window)
	assert.EqualValues(t, 2, week.ListenCount)
	assert.Equal(t, 1, week.DaysActive)
	assert.EqualValues(t, 2, week.AvgDailyPlays)
}
