package engine_test

// Integration tests for the duplicates list.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gabehf/koito/engine/handlers"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func getDuplicates(t *testing.T) handlers.DuplicatesResponse {
	t.Helper()
	resp, err := makeAuthRequest(t, session, "GET", "/apis/web/v1/duplicates", nil)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var d handlers.DuplicatesResponse
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&d))
	return d
}

func TestDuplicates(t *testing.T) {
	truncateTestData(t)
	login(t)
	getApiKey(t, session)

	// Two artists whose names differ by punctuation only; Koito matches names without case when
	// listens come in, but not without punctuation.
	artistA, trackA := submitTrack(t, "Dupe Artist", "First Song")
	artistB, trackB := submitTrack(t, "Dupe-Artist", "Second Song")
	// Their albums and songs renamed so that they differ by capitals and punctuation only.
	var albumA, albumB int32
	require.NoError(t, store.QueryRow(`SELECT release_id FROM tracks WHERE id = ?`, trackA).Scan(&albumA))
	require.NoError(t, store.QueryRow(`SELECT release_id FROM tracks WHERE id = ?`, trackB).Scan(&albumB))
	require.NoError(t, store.Exec(`UPDATE release_aliases SET alias = 'Shared Album' WHERE release_id = ? AND is_primary = 1`, albumA))
	require.NoError(t, store.Exec(`UPDATE release_aliases SET alias = 'Shared album!' WHERE release_id = ? AND is_primary = 1`, albumB))
	require.NoError(t, store.Exec(`UPDATE track_aliases SET alias = 'Same Song' WHERE track_id = ? AND is_primary = 1`, trackA))
	require.NoError(t, store.Exec(`UPDATE track_aliases SET alias = 'Same song' WHERE track_id = ? AND is_primary = 1`, trackB))

	// Listens: A gets more, so it's suggested first everywhere.
	base := time.Date(2025, 5, 20, 20, 0, 0, 0, time.UTC)
	listen := func(track int32, ts time.Time) {
		require.NoError(t, store.Exec(`INSERT INTO listens (track_id, listened_at, user_id) VALUES (?, ?, 1)`, track, ts.Unix()))
	}
	listen(trackA, base)
	listen(trackA, base.Add(5*time.Second))   // logged again 5 s later: a repeat
	listen(trackA, base.Add(9*time.Second))   // and again, 4 s after that one
	listen(trackA, base.Add(200*time.Second)) // a play later on
	listen(trackB, base.Add(1000*time.Second))
	listen(trackA, base.Add(1005*time.Second)) // another track just before: no repeat
	listen(trackB, base.Add(2000*time.Second))
	listen(trackB, base.Add(2010*time.Second)) // 10 s later: not under 10 s
	listen(trackA, base.Add(3000*time.Second))
	// Undated listens are left out of repeats.
	require.NoError(t, store.Exec(`INSERT INTO listens (track_id, listened_at, user_id) VALUES (?, 100, 1), (?, 102, 1)`, trackB, trackB))

	t.Run("needs a login", func(t *testing.T) {
		resp, err := http.Get(host() + "/apis/web/v1/duplicates")
		require.NoError(t, err)
		resp.Body.Close()
		assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	})

	t.Run("lists them", func(t *testing.T) {
		d := getDuplicates(t)
		require.Len(t, d.Artists, 1)
		assert.Equal(t, artistA, d.Artists[0][0].ID)
		assert.Equal(t, artistB, d.Artists[0][1].ID)
		// Each submitted listen and the inserted ones: A 7, B 6.
		assert.EqualValues(t, 7, d.Artists[0][0].Listens)
		assert.EqualValues(t, 6, d.Artists[0][1].Listens)

		// The albums have different main artists ("Dupe Artist" and "Dupe-Artist"), which compare
		// the same: they are duplicates too, and so are their tracks.
		require.Len(t, d.Albums, 1)
		assert.Equal(t, albumA, d.Albums[0][0].ID)
		assert.Equal(t, []string{"Dupe Artist"}, d.Albums[0][0].Artists)
		require.Len(t, d.Tracks, 1)
		assert.Equal(t, trackA, d.Tracks[0][0].ID)
		assert.Equal(t, "Same Song", d.Tracks[0][0].Name)
		assert.Equal(t, "Shared Album", d.Tracks[0][0].Album)
		assert.Equal(t, albumA, d.Tracks[0][0].AlbumID)
		assert.Equal(t, []string{"Dupe Artist"}, d.Tracks[0][0].Artists)

		assert.Equal(t, 2, d.RepeatsTotal)
		require.Len(t, d.Repeats, 2)
		assert.Equal(t, trackA, d.Repeats[0].TrackID)
		assert.Equal(t, base.Add(5*time.Second).Unix(), d.Repeats[0].ListenedAt)
		assert.EqualValues(t, 5, d.Repeats[0].Gap)
		assert.Equal(t, "Same Song", d.Repeats[0].Title)
		assert.Equal(t, []string{"Dupe Artist"}, d.Repeats[0].Artists)
		assert.Equal(t, base.Add(9*time.Second).Unix(), d.Repeats[1].ListenedAt)
		assert.EqualValues(t, 4, d.Repeats[1].Gap)
	})

	t.Run("a merge and a deletion clear them", func(t *testing.T) {
		resp, err := makeAuthRequest(t, session, "POST", fmt.Sprintf("/apis/web/v1/artist/%d/merge", artistA),
			strings.NewReader(fmt.Sprintf(`{"merge_from_id": %d}`, artistB)))
		require.NoError(t, err)
		resp.Body.Close()
		require.Equal(t, http.StatusNoContent, resp.StatusCode)

		for _, ts := range []time.Time{base.Add(5 * time.Second), base.Add(9 * time.Second)} {
			resp, err := makeAuthRequest(t, session, "DELETE", fmt.Sprintf("/apis/web/v1/listens?track_id=%d&unix=%d", trackA, ts.Unix()), nil)
			require.NoError(t, err)
			resp.Body.Close()
			require.Equal(t, http.StatusNoContent, resp.StatusCode)
		}

		d := getDuplicates(t)
		assert.Empty(t, d.Artists)
		assert.Empty(t, d.Repeats)
		assert.Zero(t, d.RepeatsTotal)
		assert.NotNil(t, d.Artists, "empty lists, not null")
		assert.NotNil(t, d.Repeats, "empty lists, not null")
	})
}
