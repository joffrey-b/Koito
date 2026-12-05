package engine_test

// Integration tests for the Rewind highlights. Fork tests live in their own files so that
// upstream changes to long_test.go merge without conflicts.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
	"github.com/gabehf/koito/internal/summary"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func getJSON(t *testing.T, endpoint string, out any) {
	t.Helper()
	resp, err := http.Get(host() + endpoint)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode, endpoint)
	require.NoError(t, json.NewDecoder(resp.Body).Decode(out), endpoint)
}

func TestRewindHighlights(t *testing.T) {
	truncateTestData(t)
	t.Run("Submit Listens", doSubmitListens)

	// The submitted listens created three tracks, each by a different artist.
	var top db.PaginatedResponse[db.RankedItem[*models.Track]]
	getJSON(t, "/apis/web/v1/top/tracks?period=all_time", &top)
	require.Len(t, top.Items, 3)
	trackA, trackB, trackC := top.Items[0].Item, top.Items[1].Item, top.Items[2].Item
	require.Len(t, trackA.Artists, 1)
	require.Len(t, trackB.Artists, 1)
	require.Len(t, trackC.Artists, 1)
	artistA, artistB, artistC := trackA.Artists[0].ID, trackB.Artists[0].ID, trackC.Artists[0].ID

	require.NoError(t, store.Exec(`DELETE FROM listens`))
	require.NoError(t, store.Exec(`UPDATE tracks SET duration = 100`))
	at := func(year int, month time.Month, day, hour int) time.Time {
		return time.Date(year, month, day, hour, 0, 0, 0, time.UTC)
	}
	listen := func(track *models.Track, ts time.Time) {
		require.NoError(t, store.Exec(`INSERT INTO listens (track_id, listened_at, user_id) VALUES (?, ?, 1)`, track.ID, ts.Unix()))
	}
	// History starts mid-2024 with artist A.
	listen(trackA, at(2024, time.June, 15, 12))
	// January 2025: artist A twice, on two days.
	listen(trackA, at(2025, time.January, 10, 12))
	listen(trackA, at(2025, time.January, 11, 12))
	// February 2025: artist A three times on the 14th; artist B, new, twice.
	listen(trackA, at(2025, time.February, 14, 10))
	listen(trackA, at(2025, time.February, 14, 14))
	listen(trackA, at(2025, time.February, 14, 20))
	listen(trackB, at(2025, time.February, 20, 9))
	listen(trackB, at(2025, time.February, 21, 9))
	// Artist C only has an undated listen.
	require.NoError(t, store.Exec(`INSERT INTO listens (track_id, listened_at, user_id) VALUES (?, 100, 1)`, trackC.ID))

	t.Run("February", func(t *testing.T) {
		var s summary.Summary
		getJSON(t, "/apis/web/v1/summary?year=2025&month=2&tz=UTC", &s)

		assert.Equal(t, 5, s.Plays)
		assert.Equal(t, 8, s.MinutesListened) // 500 s
		// February 2025 has 28 days; truncating the period's length used to count 27.
		assert.InDelta(t, 5.0/28.0, s.AvgPlaysPerDay, 0.0001)

		require.NotNil(t, s.BiggestDay)
		assert.Equal(t, db.DayListening{Date: "2025-02-14", Listens: 3, Seconds: 300}, *s.BiggestDay)

		// A was already played before, so B is February's discovery.
		require.NotNil(t, s.BestDiscovery)
		assert.Equal(t, artistB, s.BestDiscovery.ID)
		assert.EqualValues(t, 2, s.BestDiscovery.ListenCount)
		assert.EqualValues(t, 200, s.BestDiscovery.TimeListened)

		// January is fully covered by the history, which started in 2024.
		require.NotNil(t, s.Previous)
		assert.Equal(t, summary.PeriodTotals{MinutesListened: 3, Plays: 2}, *s.Previous)

		// Months only come with yearly summaries.
		assert.Nil(t, s.Months)

		require.NotNil(t, s.Habits)
		// The 14th and the 21st are the same weekday: 3 + 1 listens.
		day := at(2025, time.February, 14, 0).Weekday()
		require.Equal(t, day, at(2025, time.February, 21, 0).Weekday())
		assert.EqualValues(t, 4, s.Habits.ByWeekday[day].Listens)
		assert.EqualValues(t, 2, s.Habits.ByHour[9].Listens)
	})

	t.Run("January", func(t *testing.T) {
		var s summary.Summary
		getJSON(t, "/apis/web/v1/summary?year=2025&month=1&tz=UTC", &s)
		// Two days with one listen each: the earliest wins the tie.
		require.NotNil(t, s.BiggestDay)
		assert.Equal(t, "2025-01-10", s.BiggestDay.Date)
		// A was first played in 2024.
		assert.Nil(t, s.BestDiscovery)
		// Nothing was played in December 2024.
		assert.Nil(t, s.Previous)
	})

	t.Run("year", func(t *testing.T) {
		var s summary.Summary
		getJSON(t, "/apis/web/v1/summary?year=2025&tz=UTC", &s)
		assert.Equal(t, 7, s.Plays)
		assert.InDelta(t, 7.0/365.0, s.AvgPlaysPerDay, 0.0001)
		// B is the only artist discovered in 2025; C was known before (undated).
		require.NotNil(t, s.BestDiscovery)
		assert.Equal(t, artistB, s.BestDiscovery.ID)
		// 2024 has a listen, but its history only covers it from June: no comparison.
		assert.Nil(t, s.Previous)

		// Month by month: A tops January (2 plays) and February (3 plays, against B's 2).
		require.Len(t, s.Months, 12)
		for i, m := range s.Months {
			assert.Equal(t, i+1, m.Month)
		}
		jan, feb, mar := s.Months[0], s.Months[1], s.Months[2]
		assert.EqualValues(t, 2, jan.Listens)
		assert.EqualValues(t, 200, jan.Seconds)
		require.NotNil(t, jan.TopArtist)
		assert.Equal(t, artistA, jan.TopArtist.ID)
		assert.EqualValues(t, 2, jan.TopArtist.ListenCount)
		assert.EqualValues(t, 5, feb.Listens)
		assert.EqualValues(t, 500, feb.Seconds)
		require.NotNil(t, feb.TopArtist)
		assert.Equal(t, artistA, feb.TopArtist.ID)
		assert.EqualValues(t, 3, feb.TopArtist.ListenCount)
		assert.Zero(t, mar.Listens)
		assert.Nil(t, mar.TopArtist)
		var total int64
		for _, m := range s.Months {
			total += m.Listens
		}
		assert.EqualValues(t, s.Plays, total)
	})

	t.Run("no discovery where the history starts", func(t *testing.T) {
		// A was first played in June 2024, but so was everything: the history starts there.
		for _, query := range []string{"year=2024", "year=2024&month=6"} {
			var s summary.Summary
			getJSON(t, "/apis/web/v1/summary?tz=UTC&"+query, &s)
			assert.Equal(t, 1, s.Plays, query)
			assert.Nil(t, s.BestDiscovery, query)
		}
		// The years and months after it keep their discovery (see "February" and "year").
	})

	t.Run("no discovery", func(t *testing.T) {
		var s summary.Summary
		getJSON(t, "/apis/web/v1/summary?year=2025&month=3&tz=UTC", &s)
		assert.Nil(t, s.BestDiscovery)
		assert.Nil(t, s.BiggestDay)
	})

	t.Run("period not over", func(t *testing.T) {
		// A listen in the previous month, fully covered by the history: the current month is still
		// not compared with it, as it isn't over.
		now := time.Now().UTC()
		monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
		listen(trackA, monthStart.AddDate(0, 0, -10))
		var s summary.Summary
		getJSON(t, fmt.Sprintf("/apis/web/v1/summary?year=%d&month=%d&tz=UTC", now.Year(), int(now.Month())), &s)
		assert.Nil(t, s.Previous)
	})

	t.Run("undated listens don't date the first listen", func(t *testing.T) {
		var first struct {
			Time time.Time `json:"time"`
		}
		getJSON(t, "/apis/web/v1/first-activity", &first)
		assert.Equal(t, at(2024, time.June, 15, 12), first.Time.UTC())

		var a, c models.Artist
		getJSON(t, fmt.Sprintf("/apis/web/v1/artist/%d", artistA), &a)
		assert.Equal(t, at(2024, time.June, 15, 12).Unix(), a.FirstListen)
		getJSON(t, fmt.Sprintf("/apis/web/v1/artist/%d", artistC), &c)
		assert.Zero(t, c.FirstListen, "an artist with only undated listens has no first listen")
	})
}

// On a database without dated listens the first-activity endpoint answers a single error, not an
// error followed by a second JSON document.
func TestFirstActivityWithoutListens(t *testing.T) {
	truncateTestData(t)
	resp, err := http.Get(host() + "/apis/web/v1/first-activity")
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusInternalServerError, resp.StatusCode)
	var body map[string]any
	dec := json.NewDecoder(resp.Body)
	require.NoError(t, dec.Decode(&body))
	assert.Contains(t, body, "error")
	assert.False(t, dec.More(), "only one JSON document")
}
