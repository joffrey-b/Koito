package summary

import (
	"errors"
	"testing"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func listenAt(t time.Time, track int32, duration int32) db.TimedListen {
	return db.TimedListen{ListenedAt: t.Unix(), TrackID: track, Duration: duration}
}

func TestLongestRepeat(t *testing.T) {
	base := time.Date(2025, 3, 1, 20, 0, 0, 0, time.UTC)
	at := func(minutes int) time.Time { return base.Add(time.Duration(minutes) * time.Minute) }

	t.Run("plays in a row", func(t *testing.T) {
		listens := []db.TimedListen{
			listenAt(at(0), 1, 240), listenAt(at(4), 1, 240), // two in a row
			listenAt(at(8), 2, 240),
			listenAt(at(12), 1, 240), listenAt(at(16), 1, 240), listenAt(at(20), 1, 240), // three
			listenAt(at(24), 3, 240),
		}
		run := longestRepeat(listens)
		assert.Equal(t, trackRun{trackID: 1, plays: 3, start: at(12).Unix()}, run)
	})

	t.Run("a long pause breaks the run", func(t *testing.T) {
		listens := []db.TimedListen{
			listenAt(at(0), 1, 240),
			listenAt(at(4), 1, 240),
			// 4 minutes of track and 31 minutes of pause.
			listenAt(at(39), 1, 240),
			listenAt(at(43), 1, 240),
		}
		assert.Equal(t, 2, longestRepeat(listens).plays)
		// A pause of 30 minutes is still in a row.
		listens[2] = listenAt(at(38), 1, 240)
		listens[3] = listenAt(at(42), 1, 240)
		assert.Equal(t, 4, longestRepeat(listens).plays)
	})

	t.Run("a long track is no pause", func(t *testing.T) {
		listens := []db.TimedListen{listenAt(at(0), 1, 50*60), listenAt(at(50), 1, 50*60), listenAt(at(100), 1, 50*60)}
		assert.Equal(t, 3, longestRepeat(listens).plays)
	})

	t.Run("ties go to the earliest run", func(t *testing.T) {
		listens := []db.TimedListen{
			listenAt(at(0), 2, 240), listenAt(at(4), 2, 240),
			listenAt(at(8), 1, 240), listenAt(at(12), 1, 240),
		}
		assert.Equal(t, int32(2), longestRepeat(listens).trackID)
	})

	t.Run("no listens", func(t *testing.T) {
		assert.Zero(t, longestRepeat(nil).plays)
	})
}

func TestBusiestTrackDay(t *testing.T) {
	paris, err := time.LoadLocation("Europe/Paris")
	require.NoError(t, err)
	// 23:30 UTC on March 1st is already March 2nd in Paris.
	late := time.Date(2025, 3, 1, 23, 30, 0, 0, time.UTC)
	listens := []db.TimedListen{
		listenAt(late.Add(-2*time.Hour), 1, 200),
		listenAt(late.Add(-time.Hour), 1, 200),
		listenAt(late, 1, 200),
		listenAt(late.Add(time.Hour), 2, 200),
		listenAt(late.Add(2*time.Hour), 2, 200),
	}

	run, day := busiestTrackDay(listens, time.UTC)
	assert.Equal(t, int32(1), run.trackID)
	assert.Equal(t, 3, run.plays)
	assert.Equal(t, "2025-03-01", dayString(day))

	// In Paris, track 1 has 2 plays on each day, and track 2 two on March 2nd: the earliest day
	// wins, then the lowest track ID.
	run, day = busiestTrackDay(listens, paris)
	assert.Equal(t, int32(1), run.trackID)
	assert.Equal(t, 2, run.plays)
	assert.Equal(t, "2025-03-01", dayString(day))
}

func TestStreaks(t *testing.T) {
	paris, err := time.LoadLocation("Europe/Paris")
	require.NoError(t, err)
	day := func(month time.Month, d, hour int) time.Time { return time.Date(2025, month, d, hour, 0, 0, 0, paris) }

	t.Run("days in a row, across a daylight saving change", func(t *testing.T) {
		// March 30th, 2025 is 23 hours long in Paris.
		listens := []db.TimedListen{
			listenAt(day(3, 20, 12), 1, 0),
			listenAt(day(3, 21, 12), 1, 0),
			listenAt(day(3, 29, 23), 1, 0),
			listenAt(day(3, 30, 0), 1, 0),
			listenAt(day(3, 30, 23), 1, 0),
			listenAt(day(3, 31, 0), 1, 0),
		}
		run := listeningStreak(listens, paris)
		assert.Equal(t, 3, run.days)
		assert.Equal(t, "2025-03-29", dayString(run.start))
	})

	t.Run("ties go to the earliest run", func(t *testing.T) {
		days := map[int64]struct{}{10: {}, 11: {}, 13: {}, 14: {}}
		assert.Equal(t, dayRun{start: 10, days: 2}, longestRun(days))
		assert.Equal(t, dayRun{}, longestRun(nil))
	})

	t.Run("artist streak", func(t *testing.T) {
		// Track 1 is by artists 10 and 20 (a featuring), track 2 by artist 20, track 3 by 30.
		artists := map[int32][]int32{1: {10, 20}, 2: {20}, 3: {30}}
		listens := []db.TimedListen{
			listenAt(day(5, 1, 12), 1, 0),
			listenAt(day(5, 2, 12), 2, 0),
			listenAt(day(5, 3, 12), 1, 0),
			listenAt(day(5, 3, 13), 3, 0),
			listenAt(day(5, 4, 12), 3, 0),
		}
		id, run := artistStreak(listens, artists, paris)
		assert.Equal(t, int32(20), id)
		assert.Equal(t, dayRun{start: dayNumber(day(5, 1, 12).Unix(), paris), days: 3}, run)
	})

	t.Run("artist streak ties", func(t *testing.T) {
		artists := map[int32][]int32{1: {10}, 2: {20}, 3: {30}}
		listens := []db.TimedListen{
			// 20 and 30 both have two days from May 2nd; 30 has more listens. 10 starts later.
			listenAt(day(5, 2, 12), 2, 0),
			listenAt(day(5, 2, 13), 3, 0),
			listenAt(day(5, 2, 14), 3, 0),
			listenAt(day(5, 3, 12), 2, 0),
			listenAt(day(5, 3, 13), 3, 0),
			listenAt(day(5, 5, 12), 1, 0),
			listenAt(day(5, 6, 12), 1, 0),
		}
		id, _ := artistStreak(listens, artists, paris)
		assert.Equal(t, int32(30), id)
		// With as many listens, the lowest ID wins.
		listens = listens[1:]
		listens = append([]db.TimedListen{listenAt(day(5, 2, 11), 2, 0), listenAt(day(5, 2, 11).Add(time.Minute), 2, 0)}, listens...)
		id, _ = artistStreak(listens, artists, paris)
		assert.Equal(t, int32(20), id)
	})

	t.Run("no artists", func(t *testing.T) {
		id, run := artistStreak([]db.TimedListen{listenAt(day(5, 2, 12), 9, 0)}, nil, paris)
		assert.Zero(t, id)
		assert.Zero(t, run.days)
	})
}

func TestMilestones(t *testing.T) {
	for _, n := range []int64{100, 500, 1000, 2500, 5000, 10000, 20000, 90000, 1000000} {
		assert.True(t, isMilestone(n), n)
	}
	for _, n := range []int64{0, 1, 99, 200, 2000, 7500, 15000, 25000, 99999} {
		assert.False(t, isMilestone(n), n)
	}

	listens := make([]db.TimedListen, 5)
	// Listens 9,998 to 10,002: the 10,000th is the third.
	i, n := lastMilestone(9997, listens)
	assert.Equal(t, 2, i)
	assert.Equal(t, int64(10000), n)
	// The largest of several.
	i, n = lastMilestone(0, make([]db.TimedListen, 600))
	assert.Equal(t, 499, i)
	assert.Equal(t, int64(500), n)
	i, _ = lastMilestone(10001, listens)
	assert.Equal(t, -1, i)
}

func TestRankArtists(t *testing.T) {
	ranks := rankArtists(map[int32]int64{1: 10, 2: 10, 3: 5, 4: 7, 5: 1})
	assert.Equal(t, map[int32]int{1: 1, 2: 1, 4: 3, 3: 4, 5: 5}, ranks)
	assert.Empty(t, rankArtists(nil))
}

func TestBiggestClimbAndDrop(t *testing.T) {
	t.Run("climb", func(t *testing.T) {
		ranks := map[int32]int{1: 1, 2: 2, 3: 3, 4: 11}
		previous := map[int32]int{1: 7, 2: 9, 4: 40}
		// 2 climbed 7 places, 1 six; 3 wasn't played before and 4 isn't in the top 10.
		assert.Equal(t, int32(2), biggestClimb(ranks, previous))
		// Ties go to the best current rank.
		previous[1] = 8
		assert.Equal(t, int32(1), biggestClimb(ranks, previous))
		// Fewer than 5 places isn't a climb.
		assert.Zero(t, biggestClimb(map[int32]int{1: 1}, map[int32]int{1: 5}))
		assert.Equal(t, int32(1), biggestClimb(map[int32]int{1: 1}, map[int32]int{1: 6}))
	})

	t.Run("drop", func(t *testing.T) {
		previous := map[int32]int{1: 1, 2: 2, 3: 3, 4: 12}
		ranks := map[int32]int{1: 20, 2: 3, 4: 50}
		// 3 isn't played any more: the biggest drop. 4 wasn't in the top 10.
		assert.Equal(t, int32(3), biggestDrop(ranks, previous))
		ranks[3] = 4
		assert.Equal(t, int32(1), biggestDrop(ranks, previous))
		// Ties go to the best previous rank.
		ranks[1], ranks[2] = 7, 8
		assert.Equal(t, int32(1), biggestDrop(ranks, previous))
		// Fewer than 5 places isn't a drop.
		assert.Zero(t, biggestDrop(map[int32]int{1: 5}, map[int32]int{1: 1}))
	})
}

func TestTopRuns(t *testing.T) {
	// Artist 1 is top every year from 2021, artist 2 in 2024 and 2025 only, artist 3 is never
	// top: 11 artists have more listens.
	years := map[int]map[int32]int64{}
	for y := 2020; y <= 2025; y++ {
		counts := map[int32]int64{3: 1}
		for id := int32(100); id < 111; id++ {
			counts[id] = 5
		}
		if y >= 2021 {
			counts[1] = 50
		}
		if y >= 2024 {
			counts[2] = 40
		}
		years[y] = counts
	}
	var asked []int
	counts := func(year int) (map[int32]int64, error) {
		asked = append(asked, year)
		return years[year], nil
	}
	runs, err := topRuns(2025, 2019, counts)
	require.NoError(t, err)
	assert.Equal(t, 5, runs[1])
	assert.Equal(t, 2, runs[2])
	assert.Zero(t, runs[3])
	// The eleven tied artists are 3rd, so in the top 10, every year.
	assert.Equal(t, 6, runs[100])
	assert.Equal(t, []int{2025, 2024, 2023, 2022, 2021, 2020, 2019}, asked)

	// Years are no longer read once every run has ended.
	asked = nil
	delete(years[2023], 2)
	for id := int32(100); id < 111; id++ {
		delete(years[2022], id)
	}
	delete(years[2022], 1)
	_, err = topRuns(2025, 2019, counts)
	require.NoError(t, err)
	assert.Equal(t, []int{2025, 2024, 2023, 2022}, asked)

	_, err = topRuns(2025, 2019, func(int) (map[int32]int64, error) { return nil, errors.New("boom") })
	assert.Error(t, err)
}

func TestBestComeback(t *testing.T) {
	year := int64(365 * 24 * 60 * 60)
	now := time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC).Unix()
	returns := []db.ArtistReturn{
		{ArtistID: 1, Listens: 10, FirstListen: now, LastBefore: 0},               // discovered, not back
		{ArtistID: 2, Listens: 10, FirstListen: now, LastBefore: now - year + 60}, // a break just under a year
		{ArtistID: 3, Listens: 2, FirstListen: now, LastBefore: now - 3*year},     // too few listens
		{ArtistID: 4, Listens: 5, FirstListen: now, LastBefore: now - year},
		{ArtistID: 5, Listens: 5, FirstListen: now, LastBefore: now - 2*year},
	}
	best, ok := bestComeback(returns)
	require.True(t, ok)
	// 4 and 5 have as many listens: the longest break wins.
	assert.Equal(t, int32(5), best.ArtistID)

	returns[3].Listens = 6
	best, _ = bestComeback(returns)
	assert.Equal(t, int32(4), best.ArtistID)

	_, ok = bestComeback(returns[:3])
	assert.False(t, ok)
}
