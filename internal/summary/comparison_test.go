package summary

import (
	"testing"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestComparedPeriod(t *testing.T) {
	paris, err := time.LoadLocation("Europe/Paris")
	require.NoError(t, err)
	now := time.Date(2026, time.December, 9, 21, 30, 0, 0, paris)

	t.Run("a year that is over: the whole year before", func(t *testing.T) {
		cmp, ok := comparedPeriod(db.Timeframe{Year: 2025, Timezone: paris}, now)
		require.True(t, ok)
		assert.False(t, cmp.sameDates)
		assert.Equal(t, db.Timeframe{Year: 2024, Timezone: paris}, cmp.previous)
	})

	t.Run("a month that is over: the whole month before", func(t *testing.T) {
		cmp, ok := comparedPeriod(db.Timeframe{Year: 2026, Month: 1, Timezone: paris}, now)
		require.True(t, ok)
		assert.Equal(t, db.Timeframe{Year: 2025, Month: 12, Timezone: paris}, cmp.previous)
	})

	t.Run("the year going on: the same dates of the year before", func(t *testing.T) {
		cmp, ok := comparedPeriod(db.Timeframe{Year: 2026, Timezone: paris}, now)
		require.True(t, ok)
		assert.True(t, cmp.sameDates)
		start, end := db.TimeframeToTimeRange(cmp.previous)
		assert.Equal(t, time.Date(2025, time.January, 1, 0, 0, 0, 0, paris), start)
		assert.Equal(t, time.Date(2025, time.December, 9, 21, 30, 0, 0, paris), end)
		assert.True(t, end.Equal(cmp.until))
		// Both sides cover the same time, daylight saving changes included.
		currentStart, _ := db.TimeframeToTimeRange(db.Timeframe{Year: 2026, Timezone: paris})
		assert.Equal(t, now.Sub(currentStart), end.Sub(start))
	})

	t.Run("on February 29th", func(t *testing.T) {
		leap := time.Date(2028, time.February, 29, 10, 0, 0, 0, time.UTC)
		cmp, ok := comparedPeriod(db.Timeframe{Year: 2028}, leap)
		require.True(t, ok)
		start, end := db.TimeframeToTimeRange(cmp.previous)
		// 2027 has no February 29th: its side ends on March 1st, as long as the other.
		assert.Equal(t, time.Date(2027, time.March, 1, 10, 0, 0, 0, time.UTC), end)
		assert.Equal(t, leap.Sub(time.Date(2028, 1, 1, 0, 0, 0, 0, time.UTC)), end.Sub(start))
	})

	t.Run("not compared", func(t *testing.T) {
		for _, tf := range []db.Timeframe{
			{Year: 2026, Month: 12, Timezone: paris}, // a month going on
			{Year: 2027, Timezone: paris},            // not started
			{Period: db.PeriodMonth},                 // not a calendar period
		} {
			_, ok := comparedPeriod(tf, now)
			assert.False(t, ok, tf)
		}
	})
}

func TestAddPeriodDates(t *testing.T) {
	at := summaryTime{
		now:        time.Date(2026, time.December, 9, 21, 30, 0, 0, time.UTC),
		first:      time.Date(2020, time.January, 1, 0, 0, 0, 0, time.UTC),
		hasHistory: true,
	}
	year := db.Timeframe{Year: 2026}

	var s Summary
	require.NoError(t, addPeriodDates(year, &s, at))
	assert.Equal(t, "2026-12-09", s.Until)
	assert.Empty(t, s.PreviousUntil, "no comparison shown, no dates for it")

	s = Summary{Previous: &PeriodTotals{Plays: 3}}
	require.NoError(t, addPeriodDates(year, &s, at))
	assert.Equal(t, "2025-12-09", s.PreviousUntil)

	// A year that is over and a month going on have no comparison dates; the month still says
	// how far it goes.
	s = Summary{Previous: &PeriodTotals{Plays: 3}}
	require.NoError(t, addPeriodDates(db.Timeframe{Year: 2025}, &s, at))
	assert.Empty(t, s.Until)
	assert.Empty(t, s.PreviousUntil)
	s = Summary{}
	require.NoError(t, addPeriodDates(db.Timeframe{Year: 2026, Month: 12}, &s, at))
	assert.Equal(t, "2026-12-09", s.Until)
	assert.Empty(t, s.PreviousUntil)
}
