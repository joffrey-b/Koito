package db_test

import (
	"testing"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStartOfDay(t *testing.T) {
	santiago, err := time.LoadLocation("America/Santiago")
	require.NoError(t, err)
	paris, err := time.LoadLocation("Europe/Paris")
	require.NoError(t, err)

	// An ordinary day starts at midnight.
	assert.Equal(t, time.Date(2026, 3, 10, 0, 0, 0, 0, paris), db.StartOfDay(2026, 3, 10, paris))
	// Paris switches at 02:00, so midnight exists on the day daylight saving time starts.
	assert.Equal(t, time.Date(2026, 3, 29, 0, 0, 0, 0, paris), db.StartOfDay(2026, 3, 29, paris))

	// Chile starts daylight saving time on 2026-09-06 at midnight: 00:00 -04 becomes 01:00 -03,
	// so the day starts at 01:00 local, 04:00 UTC.
	start := db.StartOfDay(2026, 9, 6, santiago)
	assert.Equal(t, time.Date(2026, 9, 6, 4, 0, 0, 0, time.UTC), start.UTC())
	assert.Equal(t, 6, start.Day())
	assert.Equal(t, 1, start.Hour())

	// The day before ends where that day starts.
	assert.Equal(t, 24*time.Hour, start.Sub(db.StartOfDay(2026, 9, 5, santiago)))

	// Days are normalized like time.Date: day 32 of August is September 1st.
	assert.Equal(t, db.StartOfDay(2026, 9, 1, paris), db.StartOfDay(2026, 8, 32, paris))
}

func TestDayLocation(t *testing.T) {
	paris, err := time.LoadLocation("Europe/Paris")
	require.NoError(t, err)
	assert.Equal(t, paris, db.DayLocation(paris))
	// No timezone given: UTC, like the activity grid.
	assert.Equal(t, time.UTC, db.DayLocation(nil))
	assert.Equal(t, time.UTC, db.DayLocation(time.Local))
	assert.Equal(t, time.UTC, db.DayLocation(time.Now().Location()))
}
