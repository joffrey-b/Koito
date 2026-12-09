package engine_test

// Integration tests for playlists of top tracks without a Subsonic server; making them on a
// server is tested in the playlist package.

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTopPlaylistWithoutSubsonic(t *testing.T) {
	login(t)

	var cfg struct {
		PlaylistsEnabled *bool `json:"playlists_enabled"`
	}
	getJSON(t, "/apis/web/v1/config", &cfg)
	require.NotNil(t, cfg.PlaylistsEnabled)
	assert.False(t, *cfg.PlaylistsEnabled)

	resp, err := http.Get(host() + "/apis/web/v1/playlists/top?year=2025&songs=50")
	require.NoError(t, err)
	resp.Body.Close()
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode, "needs a login")

	for _, req := range []struct{ method, path, body string }{
		{"GET", "/apis/web/v1/playlists/top?year=2025&songs=50", ""},
		{"POST", "/apis/web/v1/playlists/top", `{"year": 2025, "songs": 50}`},
	} {
		resp, err := makeAuthRequest(t, session, req.method, req.path, strings.NewReader(req.body))
		require.NoError(t, err)
		var body map[string]string
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
		resp.Body.Close()
		assert.Equal(t, http.StatusServiceUnavailable, resp.StatusCode, req.method)
		assert.Contains(t, body["error"], "KOITO_SUBSONIC_URL", req.method)
	}
}
