package engine_test

// Integration tests for listing one day's listens (date=YYYY-MM-DD), used by the activity grid.
// Fork tests live in their own files so that upstream changes to long_test.go merge without
// conflicts.

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestListensForDate(t *testing.T) {
	truncateTestData(t)
	t.Run("Submit Listens", doSubmitListens)

	lateEvening := time.Date(2026, 3, 10, 23, 30, 0, 0, time.UTC) // 11 March 00:30 in Paris
	noon10 := time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC)
	noon11 := time.Date(2026, 3, 11, 12, 0, 0, 0, time.UTC)
	for _, ts := range []time.Time{lateEvening, noon10, noon11} {
		require.NoError(t, store.Exec(`
			INSERT INTO listens (track_id, listened_at, user_id)
			SELECT id, ?, 1 FROM tracks ORDER BY id LIMIT 1`, ts.Unix()))
	}

	listensOn := func(t *testing.T, query string) []time.Time {
		t.Helper()
		resp, err := http.Get(host() + "/apis/web/v1/listens?" + query)
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusOK, resp.StatusCode)
		var body struct {
			Items []struct {
				Time time.Time `json:"time"`
			} `json:"items"`
		}
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
		times := make([]time.Time, 0, len(body.Items))
		for _, item := range body.Items {
			times = append(times, item.Time.UTC())
		}
		return times
	}

	assert.ElementsMatch(t, []time.Time{lateEvening, noon10}, listensOn(t, "date=2026-03-10&tz=UTC"))
	assert.ElementsMatch(t, []time.Time{noon11}, listensOn(t, "date=2026-03-11&tz=UTC"))
	assert.ElementsMatch(t, []time.Time{noon10}, listensOn(t, "date=2026-03-10&tz=Europe/Paris"))
	assert.ElementsMatch(t, []time.Time{lateEvening, noon11}, listensOn(t, "date=2026-03-11&tz=Europe/Paris"))
	assert.Empty(t, listensOn(t, "date=2026-03-12&tz=UTC"))

	// date takes precedence over a period
	assert.ElementsMatch(t, []time.Time{noon11}, listensOn(t, "date=2026-03-11&tz=UTC&period=all_time"))

	// an invalid date is ignored, so the other parameters apply
	assert.Len(t, listensOn(t, "date=not-a-date&period=all_time"), 6)
}

// Where daylight saving time starts at midnight, a day starts at the first instant that exists.
// Chile moved from 00:00 -04 to 01:00 -03 on 2026-09-06.
func TestListensForDateWithoutMidnight(t *testing.T) {
	truncateTestData(t)
	t.Run("Submit Listens", doSubmitListens)
	require.NoError(t, store.Exec(`DELETE FROM listens`))

	lastHourOf5th := time.Date(2026, 9, 6, 3, 30, 0, 0, time.UTC)  // 23:30 -04 on the 5th
	firstHourOf6th := time.Date(2026, 9, 6, 4, 30, 0, 0, time.UTC) // 01:30 -03 on the 6th
	for _, ts := range []time.Time{lastHourOf5th, firstHourOf6th} {
		require.NoError(t, store.Exec(`
			INSERT INTO listens (track_id, listened_at, user_id)
			SELECT id, ?, 1 FROM tracks ORDER BY id LIMIT 1`, ts.Unix()))
	}

	listens := func(date string) []time.Time {
		resp, err := http.Get(host() + "/apis/web/v1/listens?tz=America/Santiago&date=" + date)
		require.NoError(t, err)
		defer resp.Body.Close()
		var body struct {
			Items []struct {
				Time time.Time `json:"time"`
			} `json:"items"`
		}
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
		var times []time.Time
		for _, item := range body.Items {
			times = append(times, item.Time.UTC())
		}
		return times
	}
	assert.Equal(t, []time.Time{lastHourOf5th}, listens("2026-09-05"))
	assert.Equal(t, []time.Time{firstHourOf6th}, listens("2026-09-06"))
}

// The count of every day in the activity grid must match the listens listed for that day, which is
// where a click on the day leads, including in timezones with a half-hour offset or a day without
// a midnight.
func TestActivityGridMatchesDayListens(t *testing.T) {
	truncateTestData(t)
	t.Run("Submit Listens", doSubmitListens)
	require.NoError(t, store.Exec(`DELETE FROM listens`))

	// Listens close to day boundaries: around 18:30 UTC (midnight in Kolkata, UTC+05:30) on
	// recent days, and around Chile's 2026-09-06 transition.
	now := time.Now().UTC()
	var times []time.Time
	for d := 2; d <= 6; d++ {
		day := time.Date(now.Year(), now.Month(), now.Day()-d, 0, 0, 0, 0, time.UTC)
		for _, m := range []int{18*60 + 15, 18*60 + 29, 18*60 + 31, 18*60 + 45} {
			times = append(times, day.Add(time.Duration(m)*time.Minute))
		}
	}
	times = append(times,
		time.Date(2026, 9, 6, 3, 30, 0, 0, time.UTC),
		time.Date(2026, 9, 6, 4, 30, 0, 0, time.UTC),
		time.Date(2026, 9, 6, 4, 50, 0, 0, time.UTC),
	)
	for _, ts := range times {
		require.NoError(t, store.Exec(`
			INSERT INTO listens (track_id, listened_at, user_id)
			SELECT id, ?, 1 FROM tracks ORDER BY id LIMIT 1`, ts.Unix()))
	}

	for _, tz := range []string{"Asia/Kolkata", "America/Santiago", "UTC"} {
		t.Run(tz, func(t *testing.T) {
			resp, err := http.Get(host() + "/apis/web/v1/listen-activity?step=day&range=200&tz=" + tz)
			require.NoError(t, err)
			var activity struct {
				Activity []struct {
					StartTime string `json:"start_time"`
					Listens   int    `json:"listens"`
				} `json:"activity"`
			}
			require.NoError(t, json.NewDecoder(resp.Body).Decode(&activity))
			resp.Body.Close()

			total := 0
			for _, day := range activity.Activity {
				total += day.Listens
				date := day.StartTime[:10]
				resp, err := http.Get(host() + "/apis/web/v1/listens?limit=500&tz=" + tz + "&date=" + date)
				require.NoError(t, err)
				var listed struct {
					Items []json.RawMessage `json:"items"`
				}
				require.NoError(t, json.NewDecoder(resp.Body).Decode(&listed))
				resp.Body.Close()
				assert.Len(t, listed.Items, day.Listens, "%s on %s", tz, date)
			}
			assert.Equal(t, len(times), total, "every listen is in the grid")
		})
	}
}
