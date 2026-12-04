package engine_test

// Integration tests for the fork's cover-art features. Fork tests live in their own files so that
// upstream changes to long_test.go merge without conflicts.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/gabehf/koito/engine/handlers"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func getMissingImages(t *testing.T, itemType string) handlers.MissingImagesResponse {
	t.Helper()
	resp, err := makeAuthRequest(t, session, "GET", "/apis/web/v1/images/missing?type="+itemType, nil)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var out handlers.MissingImagesResponse
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&out))
	return out
}

func TestMissingImages(t *testing.T) {
	truncateTestData(t)
	t.Run("Submit Listens", doSubmitListens)

	// Image sources are disabled in tests, so every album and artist lacks an image.
	albums := getMissingImages(t, "album")
	assert.Equal(t, "album", albums.Type)
	assert.EqualValues(t, 3, albums.Total)
	require.Len(t, albums.Items, 3)
	for _, item := range albums.Items {
		assert.NotEmpty(t, item.Name)
		assert.NotEmpty(t, item.Artists, "album %q should list its artists", item.Name)
		assert.EqualValues(t, 1, item.ListenCount)
	}

	artists := getMissingImages(t, "artist")
	assert.EqualValues(t, 3, artists.Total)
	require.Len(t, artists.Items, 3)
	assert.Empty(t, artists.Items[0].Artists)

	// Give the last-listed album two more plays: it must move to the top.
	last := albums.Items[2]
	require.NoError(t, store.Exec(`
		INSERT INTO listens (track_id, listened_at, user_id)
		SELECT id, 1000000 + id, 1 FROM tracks WHERE release_id = ?`, last.ID))
	require.NoError(t, store.Exec(`
		INSERT INTO listens (track_id, listened_at, user_id)
		SELECT id, 2000000 + id, 1 FROM tracks WHERE release_id = ?`, last.ID))
	albums = getMissingImages(t, "album")
	require.Len(t, albums.Items, 3)
	assert.Equal(t, last.ID, albums.Items[0].ID)
	assert.EqualValues(t, 3, albums.Items[0].ListenCount)

	// An album with an image is no longer listed.
	require.NoError(t, store.Exec(`UPDATE releases SET image = '11111111-1111-1111-1111-111111111111' WHERE id = ?`, last.ID))
	albums = getMissingImages(t, "album")
	assert.EqualValues(t, 2, albums.Total)
	for _, item := range albums.Items {
		assert.NotEqual(t, last.ID, item.ID)
	}

	t.Run("bad type", func(t *testing.T) {
		resp, err := makeAuthRequest(t, session, "GET", "/apis/web/v1/images/missing?type=track", nil)
		require.NoError(t, err)
		resp.Body.Close()
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	})
	t.Run("requires login", func(t *testing.T) {
		resp, err := http.Get(host() + "/apis/web/v1/images/missing?type=album")
		require.NoError(t, err)
		resp.Body.Close()
		assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	})
}

func TestRefetchImage(t *testing.T) {
	truncateTestData(t)
	t.Run("Submit Listens", doSubmitListens)

	album := getMissingImages(t, "album").Items[0]
	artist := getMissingImages(t, "artist").Items[0]

	post := func(t *testing.T, endpoint string, authenticated bool) *http.Response {
		t.Helper()
		var resp *http.Response
		var err error
		if authenticated {
			resp, err = makeAuthRequest(t, session, "POST", endpoint, nil)
		} else {
			resp, err = http.Post(host()+endpoint, "application/json", nil)
		}
		require.NoError(t, err)
		return resp
	}

	// Image sources are disabled in tests, so nothing can be found.
	for _, endpoint := range []string{
		fmt.Sprintf("/apis/web/v1/album/%d/image/refetch", album.ID),
		fmt.Sprintf("/apis/web/v1/artist/%d/image/refetch", artist.ID),
	} {
		resp := post(t, endpoint, true)
		var body map[string]string
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
		resp.Body.Close()
		assert.Equal(t, http.StatusNotFound, resp.StatusCode, endpoint)
		assert.Contains(t, body["error"], "no image was found", endpoint)

		resp = post(t, endpoint, false)
		resp.Body.Close()
		assert.Equal(t, http.StatusUnauthorized, resp.StatusCode, endpoint)
	}

	// The image stays missing after a failed search.
	assert.EqualValues(t, 3, getMissingImages(t, "album").Total)

	for endpoint, want := range map[string]int{
		"/apis/web/v1/album/999999/image/refetch":  http.StatusNotFound,
		"/apis/web/v1/artist/999999/image/refetch": http.StatusNotFound,
		"/apis/web/v1/album/abc/image/refetch":     http.StatusBadRequest,
	} {
		resp := post(t, endpoint, true)
		resp.Body.Close()
		assert.Equal(t, want, resp.StatusCode, endpoint)
	}
}
