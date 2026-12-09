package engine_test

// Integration tests for the Rewind details: plays on repeat, streaks, climbs and drops, loyal
// artists, comebacks, first and last listens, milestones and the top artists' share.

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gabehf/koito/internal/summary"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// submitTrack submits one listen of a track by one artist, so that both exist, and returns their
// IDs.
func submitTrack(t *testing.T, artist, track string) (artistID, trackID int32) {
	t.Helper()
	body, err := json.Marshal(map[string]any{
		"listen_type": "single",
		"payload": []map[string]any{{
			"listened_at": time.Now().Add(-time.Hour).Unix(),
			"track_metadata": map[string]any{
				"artist_name":  artist,
				"release_name": track + " - Single",
				"track_name":   track,
			},
		}},
	})
	require.NoError(t, err)
	req, err := http.NewRequest("POST", host()+"/apis/listenbrainz/1/submit-listens", strings.NewReader(string(body)))
	require.NoError(t, err)
	req.Header.Add("Authorization", "Token "+apikey)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	respBytes, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.Equal(t, `{"status": "ok"}`, string(respBytes))

	require.NoError(t, store.QueryRow(`
		SELECT at2.artist_id, at2.track_id
		FROM artist_tracks at2
		JOIN artists_with_name a ON a.id = at2.artist_id
		WHERE a.name = ?`, artist).Scan(&artistID, &trackID))
	return artistID, trackID
}

func TestRewindDetails(t *testing.T) {
	truncateTestData(t)
	login(t)
	getApiKey(t, session)

	type artist struct{ id, track int32 }
	artists := map[string]artist{}
	for _, name := range []string{"A", "B", "C", "D", "E", "F", "G", "H", "I", "L", "M"} {
		id, track := submitTrack(t, "Rewind Artist "+name, "Rewind Song "+name)
		artists[name] = artist{id, track}
	}
	// M's song becomes a duet of I and A.
	duet := artists["M"].track
	require.NoError(t, store.Exec(`DELETE FROM artist_tracks WHERE track_id = ?`, duet))
	require.NoError(t, store.Exec(`INSERT INTO artist_tracks (artist_id, track_id, is_primary) VALUES (?, ?, 1), (?, ?, 0)`,
		artists["I"].id, duet, artists["A"].id, duet))
	require.NoError(t, store.Exec(`DELETE FROM listens`))
	require.NoError(t, store.Exec(`UPDATE tracks SET duration = 200`))

	listen := func(track int32, ts time.Time) {
		require.NoError(t, store.Exec(`INSERT INTO listens (track_id, listened_at, user_id) VALUES (?, ?, 1)`, track, ts.Unix()))
	}
	day := func(year int, month time.Month, d, hour, minute int) time.Time {
		return time.Date(year, month, d, hour, minute, 0, 0, time.UTC)
	}
	song := func(name string) int32 { return artists[name].track }

	// 2022: L only, once: the history starts on January 10th, 2022.
	listen(song("L"), day(2022, time.January, 10, 12, 0))
	// 2023: A every day from January 1st to February 9th (40 listens).
	for i := 0; i < 40; i++ {
		listen(song("A"), day(2023, time.January, 1+i, 12, 0))
	}
	// 2024: one listen a day from August 1st, ranking C 1st, D 2nd, E 3rd, F 4th, G 5th, H 6th,
	// A 7th, B 8th and I 9th (45 listens).
	start2024 := day(2024, time.August, 1, 12, 0)
	n := 0
	for _, plays := range []struct {
		name  string
		count int
	}{{"C", 9}, {"D", 8}, {"E", 7}, {"F", 6}, {"G", 5}, {"H", 4}, {"A", 3}, {"B", 2}, {"I", 1}} {
		for i := 0; i < plays.count; i++ {
			listen(song(plays.name), start2024.AddDate(0, 0, n))
			n++
		}
	}
	// 86 listens before 2025. In 2025:
	listen(song("A"), day(2025, time.January, 5, 10, 0)) // the first, 87th overall
	for i := 0; i < 4; i++ {
		listen(song("I"), day(2025, time.March, 1, 20, 4*i)) // four in a row
	}
	listen(song("D"), day(2025, time.March, 1, 20, 20))
	listen(song("I"), day(2025, time.March, 1, 21, 0)) // a fifth that day
	listen(song("I"), day(2025, time.March, 2, 12, 0))
	listen(song("I"), day(2025, time.March, 3, 12, 0))
	listen(duet, day(2025, time.April, 10, 12, 0))
	listen(duet, day(2025, time.April, 20, 12, 0))
	listen(song("L"), day(2025, time.May, 5, 12, 0))
	listen(song("L"), day(2025, time.May, 15, 12, 0))
	listen(song("L"), day(2025, time.May, 25, 12, 0)) // the 100th listen
	for _, d := range []int{1, 10, 20} {
		listen(song("A"), day(2025, time.June, d, 12, 0))
	}
	for _, d := range []int{1, 10, 20, 30} {
		listen(song("B"), day(2025, time.July, d, 12, 0))
	}
	listen(song("D"), day(2025, time.August, 15, 12, 0))
	listen(song("E"), day(2025, time.September, 1, 12, 0))
	listen(song("E"), day(2025, time.December, 20, 22, 0)) // the last
	// 2025 counts: I 9 (with the duet), A 6 (with the duet), B 4, L 3, D 2, E 2.

	t.Run("year", func(t *testing.T) {
		var s summary.Summary
		getJSON(t, "/apis/web/v1/summary?year=2025&tz=UTC", &s)
		require.Equal(t, 24, s.Plays)

		require.NotNil(t, s.OnRepeat)
		assert.Equal(t, song("I"), s.OnRepeat.Track.ID)
		assert.Equal(t, 4, s.OnRepeat.Plays)
		assert.Equal(t, "2025-03-01", s.OnRepeat.Date)
		require.NotNil(t, s.TrackDay)
		assert.Equal(t, song("I"), s.TrackDay.Track.ID)
		assert.Equal(t, 5, s.TrackDay.Plays)
		assert.Equal(t, "2025-03-01", s.TrackDay.Date)

		require.NotNil(t, s.Streak)
		assert.Equal(t, summary.Streak{Days: 3, From: "2025-03-01", To: "2025-03-03"}, *s.Streak)
		require.NotNil(t, s.ArtistStreak)
		assert.Equal(t, 3, s.ArtistStreak.Days)
		assert.Equal(t, "2025-03-01", s.ArtistStreak.From)
		require.NotNil(t, s.ArtistStreak.Artist)
		assert.Equal(t, artists["I"].id, s.ArtistStreak.Artist.ID)
		assert.EqualValues(t, 9, s.ArtistStreak.Artist.ListenCount)
		assert.EqualValues(t, 1800, s.ArtistStreak.Artist.TimeListened)

		// I went from 9th to 1st; C, 1st in 2024, wasn't played in 2025.
		require.NotNil(t, s.BiggestClimb)
		assert.Equal(t, artists["I"].id, s.BiggestClimb.Artist.ID)
		assert.Equal(t, 1, s.BiggestClimb.Rank)
		assert.Equal(t, 9, s.BiggestClimb.PreviousRank)
		assert.EqualValues(t, 1, s.BiggestClimb.PreviousPlays)
		require.NotNil(t, s.BiggestDrop)
		assert.Equal(t, artists["C"].id, s.BiggestDrop.Artist.ID)
		assert.Zero(t, s.BiggestDrop.Rank)
		assert.EqualValues(t, 0, s.BiggestDrop.Artist.ListenCount)
		assert.Equal(t, 1, s.BiggestDrop.PreviousRank)
		assert.EqualValues(t, 9, s.BiggestDrop.PreviousPlays)

		// The top 5 of 2025 beside those of 2024, each with its place in the other year.
		require.NotNil(t, s.TopArtistsShift)
		place := func(p summary.ArtistPlace) [3]int32 {
			return [3]int32{p.Artist.ID, int32(p.Rank), int32(p.PreviousRank)}
		}
		var now, before [][3]int32
		for _, p := range s.TopArtistsShift.Now {
			now = append(now, place(p))
		}
		for _, p := range s.TopArtistsShift.Before {
			before = append(before, place(p))
		}
		id := func(name string) int32 { return artists[name].id }
		assert.Equal(t, [][3]int32{{id("I"), 1, 9}, {id("A"), 2, 7}, {id("B"), 3, 8}, {id("L"), 4, 0}, {id("D"), 5, 2}}, now)
		assert.Equal(t, [][3]int32{{id("C"), 0, 1}, {id("D"), 5, 2}, {id("E"), 5, 3}, {id("F"), 0, 4}, {id("G"), 0, 5}}, before)
		assert.EqualValues(t, 9, s.TopArtistsShift.Before[0].Artist.ListenCount, "C's plays in 2024")

		// A is in the top 10 of 2023, 2024 and 2025; the others of 2025 for two years at most.
		require.Len(t, s.Loyal, 1)
		assert.Equal(t, artists["A"].id, s.Loyal[0].Artist.ID)
		assert.Equal(t, 3, s.Loyal[0].Years)
		assert.Equal(t, 2, s.Loyal[0].Rank)
		assert.EqualValues(t, 6, s.Loyal[0].Artist.ListenCount)

		// L was last played in January 2022. E was away longer than a year too, but with two plays.
		require.NotNil(t, s.Comeback)
		assert.Equal(t, artists["L"].id, s.Comeback.Artist.ID)
		assert.EqualValues(t, 3, s.Comeback.Artist.ListenCount)
		assert.Equal(t, day(2022, time.January, 10, 12, 0).Unix(), s.Comeback.LastBefore)
		assert.Equal(t, day(2025, time.May, 5, 12, 0).Unix(), s.Comeback.BackOn)

		require.NotNil(t, s.FirstListen)
		assert.Equal(t, song("A"), s.FirstListen.Track.ID)
		assert.Equal(t, day(2025, time.January, 5, 10, 0).Unix(), s.FirstListen.Time)
		assert.Equal(t, "2025-01-05", s.FirstListen.Date)
		require.NotNil(t, s.LastListen)
		assert.Equal(t, song("E"), s.LastListen.Track.ID)
		assert.Equal(t, "2025-12-20", s.LastListen.Date)

		require.NotNil(t, s.Milestone)
		assert.EqualValues(t, 100, s.Milestone.Number)
		assert.Equal(t, song("L"), s.Milestone.Track.ID)
		assert.Equal(t, day(2025, time.May, 25, 12, 0).Unix(), s.Milestone.Time)

		// The top 5 are I, A, B, L and D (tied with E, but created first). Only E's two listens
		// credit none of them, and the duet counts once.
		require.Len(t, s.TopArtists, 5)
		assert.Equal(t, 22, s.TopArtistsPlays)

		require.Len(t, s.FavouriteTracks, 5)
		assert.Equal(t, artists["I"].id, s.FavouriteTracks[0].ArtistID)
		assert.Equal(t, song("I"), s.FavouriteTracks[0].Track.ID)
		assert.EqualValues(t, 7, s.FavouriteTracks[0].Track.ListenCount)
		assert.Equal(t, artists["A"].id, s.FavouriteTracks[1].ArtistID)
		assert.Equal(t, song("A"), s.FavouriteTracks[1].Track.ID)
		assert.EqualValues(t, 4, s.FavouriteTracks[1].Track.ListenCount)
	})

	t.Run("a month listened to every day", func(t *testing.T) {
		var s summary.Summary
		getJSON(t, "/apis/web/v1/summary?year=2023&month=1&tz=UTC", &s)
		require.NotNil(t, s.Streak)
		assert.Equal(t, summary.Streak{Days: 31, From: "2023-01-01", To: "2023-01-31", EveryDay: true}, *s.Streak)
		require.NotNil(t, s.ArtistStreak)
		assert.Equal(t, artists["A"].id, s.ArtistStreak.Artist.ID)
		assert.Equal(t, 31, s.ArtistStreak.Days)
		assert.Nil(t, s.Loyal, "monthly summaries have no loyal artists")
		// Nothing was played in December 2022: no climb, no drop, nothing to set beside.
		assert.Nil(t, s.BiggestClimb)
		assert.Nil(t, s.BiggestDrop)
		assert.Nil(t, s.TopArtistsShift)
		// One listen a day: never twice in a row.
		assert.Nil(t, s.OnRepeat)
		assert.Nil(t, s.TrackDay)
	})

	t.Run("where the history starts", func(t *testing.T) {
		var s summary.Summary
		getJSON(t, "/apis/web/v1/summary?year=2022&tz=UTC", &s)
		assert.Equal(t, 1, s.Plays)
		// The first listen of the history isn't the year's opening.
		assert.Nil(t, s.FirstListen)
		require.NotNil(t, s.LastListen)
		assert.Nil(t, s.Streak, "a single day is no streak")
		assert.Nil(t, s.Comeback)
		assert.Nil(t, s.Loyal, "a year in the top 10 is not enough")
		assert.Nil(t, s.Milestone)
		assert.Equal(t, 1, s.TopArtistsPlays)
	})

	t.Run("period not over", func(t *testing.T) {
		now := time.Now().UTC()
		// A listen this month, even in its first seconds.
		ts := time.Date(now.Year(), now.Month(), 1, 0, 0, 1, 0, time.UTC)
		if ts.After(now) {
			ts = now
		}
		listen(song("B"), ts)
		var s summary.Summary
		getJSON(t, fmt.Sprintf("/apis/web/v1/summary?year=%d&month=%d&tz=UTC", now.Year(), int(now.Month())), &s)
		assert.NotNil(t, s.FirstListen)
		assert.Nil(t, s.LastListen, "the last listen so far isn't the month's ending")
		assert.Nil(t, s.BiggestClimb)
		assert.Nil(t, s.BiggestDrop)

		// A rolling period ends now: it isn't over either.
		var rolling summary.Summary
		getJSON(t, "/apis/web/v1/summary?period=month&tz=UTC", &rolling)
		require.Positive(t, rolling.Plays)
		assert.Nil(t, rolling.LastListen)
	})

	t.Run("a track without a name leaves its fact out", func(t *testing.T) {
		// L's song reached the 100th listen. Without its name, the milestone isn't shown, and the
		// rest of the Rewind still is.
		require.NoError(t, store.Exec(`UPDATE track_aliases SET is_primary = 0 WHERE track_id = ?`, song("L")))
		defer func() {
			require.NoError(t, store.Exec(`UPDATE track_aliases SET is_primary = 1 WHERE track_id = ?`, song("L")))
		}()
		var s summary.Summary
		getJSON(t, "/apis/web/v1/summary?year=2025&tz=UTC", &s)
		assert.Nil(t, s.Milestone)
		assert.NotNil(t, s.Comeback)
		assert.NotNil(t, s.OnRepeat)
	})
}

// The year going on, looked at early (in December, say), is compared with the same dates of the
// year before; the year before, being over, still is compared with the whole year before it.
func TestRewindYearSoFar(t *testing.T) {
	truncateTestData(t)
	login(t)
	getApiKey(t, session)

	artistA, trackA := submitTrack(t, "So Far Artist A", "So Far Song A")
	artistB, trackB := submitTrack(t, "So Far Artist B", "So Far Song B")
	require.NoError(t, store.Exec(`DELETE FROM listens`))
	require.NoError(t, store.Exec(`UPDATE tracks SET duration = 120`))
	listen := func(track int32, ts time.Time) {
		require.NoError(t, store.Exec(`INSERT INTO listens (track_id, listened_at, user_id) VALUES (?, ?, 1)`, track, ts.Unix()))
	}

	now := time.Now().UTC()
	yearStart := time.Date(now.Year(), 1, 1, 0, 0, 0, 0, time.UTC)
	if now.Sub(yearStart) < time.Minute {
		t.Skip("the year started less than a minute ago")
	}
	lastYearStart := yearStart.AddDate(-1, 0, 0)
	until := now.AddDate(-1, 0, 0) // the end of the same dates, last year

	// The history starts two years ago, so it covers last year.
	listen(trackA, lastYearStart.AddDate(-1, 0, 0).Add(time.Hour))
	// Last year, within the same dates, which are at least a minute long: A three times, B once.
	for i := 1; i <= 3; i++ {
		listen(trackA, lastYearStart.Add(time.Duration(i)*time.Second))
	}
	listen(trackB, lastYearStart.Add(10*time.Second))
	lastYearPlays := 4
	// Last year, after the same dates: B again, not part of the comparison (unless this runs in
	// the last seconds of the year, when there is no time left after them).
	if after := until.Add(yearStart.Sub(until) / 2); after.After(until.Add(time.Second)) {
		listen(trackB, after)
		listen(trackB, after.Add(time.Second))
		lastYearPlays += 2
	}
	// This year so far: B twice, A once.
	listen(trackB, yearStart.Add(time.Second))
	listen(trackB, yearStart.Add(2*time.Second))
	listen(trackA, yearStart.Add(3*time.Second))

	var s summary.Summary
	getJSON(t, fmt.Sprintf("/apis/web/v1/summary?year=%d&tz=UTC", now.Year()), &s)
	after := time.Now().UTC()
	assert.Equal(t, 3, s.Plays)
	// The server's day, between the test's before and after the request (midnight may pass).
	assert.Contains(t, []string{now.Format("2006-01-02"), after.Format("2006-01-02")}, s.Until)
	assert.Contains(t, []string{until.Format("2006-01-02"), after.AddDate(-1, 0, 0).Format("2006-01-02")}, s.PreviousUntil)
	require.NotNil(t, s.Previous, "compared with the same dates of last year")
	assert.Equal(t, 4, s.Previous.Plays, "the listens after the same dates aren't counted")
	assert.Nil(t, s.LastListen, "the year isn't over")

	// B was 2nd over the same dates last year and is 1st now; A went from 1st to 2nd.
	require.NotNil(t, s.TopArtistsShift)
	require.Len(t, s.TopArtistsShift.Now, 2)
	assert.Equal(t, artistB, s.TopArtistsShift.Now[0].Artist.ID)
	assert.Equal(t, 2, s.TopArtistsShift.Now[0].PreviousRank)
	assert.Equal(t, artistA, s.TopArtistsShift.Before[0].Artist.ID)
	assert.EqualValues(t, 3, s.TopArtistsShift.Before[0].Artist.ListenCount)

	// Last year is over: compared with the whole year before it, without dates.
	var last summary.Summary
	getJSON(t, fmt.Sprintf("/apis/web/v1/summary?year=%d&tz=UTC", now.Year()-1), &last)
	assert.Empty(t, last.Until)
	assert.Empty(t, last.PreviousUntil)
	assert.Equal(t, lastYearPlays, last.Plays)
}
