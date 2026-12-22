package engine_test

// Integration tests for the cover-art features.

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"testing"

	"github.com/gabehf/koito/engine/handlers"
	"github.com/google/uuid"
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

// getPlaceholder asks for an image and checks that the placeholder came back, returning its
// Cache-Control header.
func getPlaceholder(t *testing.T, id string) string {
	t.Helper()
	resp, err := http.Get(host() + "/image/" + id + "/128x128.webp")
	require.NoError(t, err)
	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode, id)
	assert.Equal(t, "image/svg+xml", resp.Header.Get("Content-Type"), id)
	assert.Contains(t, string(body), "<svg", id)
	return resp.Header.Get("Cache-Control")
}

// Items without an image point to the zero UUID's picture, which has no source to download: the
// placeholder is served, which the browser may keep. An unknown image gets it too, not kept.
func TestImagePlaceholder(t *testing.T) {
	assert.Equal(t, "public, max-age=86400", getPlaceholder(t, "00000000-0000-0000-0000-000000000000"))
	assert.Equal(t, "no-store", getPlaceholder(t, "11111111-2222-3333-4444-555555555555"))
}

// An image whose download fails gives the placeholder to every request waiting for it, not only
// to the first one; and its source is found even when another item has the image without one.
func TestImageFailedDownload(t *testing.T) {
	truncateTestData(t)
	login(t)
	getApiKey(t, session)
	artistID, trackID := submitTrack(t, "Image Test Artist", "Image Test Song")
	var albumID int32
	require.NoError(t, store.QueryRow(`SELECT release_id FROM tracks WHERE id = ?`, trackID).Scan(&albumID))

	const img = "22222222-3333-4444-5555-666666666666"
	const src = "http://127.0.0.1:1/missing.jpg" // nothing answers there
	require.NoError(t, store.Exec(`UPDATE artists SET image = ?, image_source = NULL WHERE id = ?`, img, artistID))
	require.NoError(t, store.Exec(`UPDATE releases SET image = ?, image_source = ? WHERE id = ?`, img, src, albumID))
	got, err := store.GetImageSource(context.Background(), uuid.MustParse(img))
	require.NoError(t, err)
	assert.Equal(t, src, got, "the album's source, not the artist's empty one")

	// Five requests at once; the checks run on the test's goroutine once they are all answered.
	type answer struct {
		status      int
		contentType string
		body        string
		err         error
	}
	answers := make([]answer, 5)
	var wg sync.WaitGroup
	for i := range answers {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			resp, err := http.Get(host() + "/image/" + img + "/128x128.webp")
			if err != nil {
				answers[i].err = err
				return
			}
			defer resp.Body.Close()
			body, err := io.ReadAll(resp.Body)
			answers[i] = answer{resp.StatusCode, resp.Header.Get("Content-Type"), string(body), err}
		}(i)
	}
	wg.Wait()
	for i, a := range answers {
		require.NoError(t, a.err, i)
		assert.Equal(t, http.StatusOK, a.status, i)
		assert.Equal(t, "image/svg+xml", a.contentType, i)
		assert.Contains(t, a.body, "<svg", i)
	}
}
