package engine_test

// Integration tests for the listening habits endpoint. Fork tests live in their own files so that
// upstream changes to long_test.go merge without conflicts.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// getHabits bypasses the habits cache with a unique, otherwise ignored, query parameter.
func getHabits(t *testing.T, query string) db.ListeningHabits {
	t.Helper()
	resp, err := http.Get(fmt.Sprintf("%s/apis/web/v1/listening-habits?%s&nocache=%d", host(), query, time.Now().UnixNano()))
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var habits db.ListeningHabits
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&habits))
	return habits
}

func totalListens(buckets []db.HabitBucket) int64 {
	var n int64
	for _, b := range buckets {
		n += b.Listens
	}
	return n
}

func TestListeningHabits(t *testing.T) {
	truncateTestData(t)
	t.Run("Submit Listens", doSubmitListens)

	// Replace the submitted listens with known ones on a track lasting 200 s.
	require.NoError(t, store.Exec(`DELETE FROM listens`))
	require.NoError(t, store.Exec(`UPDATE tracks SET duration = 200`))
	monday0810 := time.Date(2026, 3, 9, 8, 10, 0, 0, time.UTC)
	monday0850 := time.Date(2026, 3, 9, 8, 50, 0, 0, time.UTC)
	saturday2330 := time.Date(2026, 3, 14, 23, 30, 0, 0, time.UTC) // Sunday 00:30 in Paris
	for _, ts := range []int64{monday0810.Unix(), monday0850.Unix(), saturday2330.Unix(), 100 /* undated */} {
		require.NoError(t, store.Exec(`
			INSERT INTO listens (track_id, listened_at, user_id)
			SELECT id, ?, 1 FROM tracks ORDER BY id LIMIT 1`, ts))
	}

	t.Run("UTC", func(t *testing.T) {
		h := getHabits(t, "period=all_time&tz=UTC")
		assert.EqualValues(t, 3, totalListens(h.ByHour[:]), "the undated listen is left out")
		assert.EqualValues(t, 3, totalListens(h.ByWeekday[:]))
		assert.Equal(t, db.HabitBucket{Listens: 2, Seconds: 400}, h.ByHour[8])
		assert.Equal(t, db.HabitBucket{Listens: 1, Seconds: 200}, h.ByHour[23])
		assert.EqualValues(t, 2, h.ByWeekday[time.Monday].Listens)
		assert.EqualValues(t, 1, h.ByWeekday[time.Saturday].Listens)
	})

	t.Run("Paris", func(t *testing.T) {
		h := getHabits(t, "period=all_time&tz=Europe/Paris")
		assert.EqualValues(t, 2, h.ByHour[9].Listens)
		assert.EqualValues(t, 1, h.ByHour[0].Listens)
		assert.EqualValues(t, 1, h.ByWeekday[time.Sunday].Listens)
		assert.EqualValues(t, 0, h.ByWeekday[time.Saturday].Listens)
	})

	t.Run("quarter-hour offset", func(t *testing.T) {
		// Kathmandu is UTC+05:45: 08:10 UTC is 13:55 and 08:50 UTC is 14:35.
		h := getHabits(t, "period=all_time&tz=Asia/Kathmandu")
		assert.EqualValues(t, 1, h.ByHour[13].Listens)
		assert.EqualValues(t, 1, h.ByHour[14].Listens)
	})

	t.Run("timeframe", func(t *testing.T) {
		h := getHabits(t, "tz=UTC&from=1773014400&to=1773100799") // 2026-03-09, UTC
		assert.EqualValues(t, 2, totalListens(h.ByHour[:]))
		h = getHabits(t, "tz=UTC&period=day")
		assert.EqualValues(t, 0, totalListens(h.ByHour[:]))
		assert.Len(t, h.ByHour, 24)
		assert.Len(t, h.ByWeekday, 7)
	})
}
