package playlist

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Client calls a Subsonic server with the authentication parameters Koito is configured with
// (KOITO_SUBSONIC_URL and KOITO_SUBSONIC_PARAMS). Requests are sent as form posts, so that a long
// list of songs isn't cut by limits on URL lengths.
type Client struct {
	baseURL   string
	auth      url.Values
	userAgent string
	http      *http.Client
}

// NewClient returns a client for the server at baseURL, authenticated with params in the
// "u=...&t=...&s=..." form.
func NewClient(baseURL, params, userAgent string) (*Client, error) {
	auth, err := url.ParseQuery(params)
	if err != nil {
		return nil, fmt.Errorf("NewClient: invalid Subsonic parameters: %w", err)
	}
	if auth.Get("u") == "" {
		return nil, errors.New("NewClient: the Subsonic parameters have no user (u=...)")
	}
	return &Client{
		baseURL:   strings.TrimRight(baseURL, "/"),
		auth:      auth,
		userAgent: userAgent,
		http:      &http.Client{Timeout: 60 * time.Second},
	}, nil
}

// User is the Subsonic user the client acts as, who owns the playlists it makes.
func (c *Client) User() string {
	return c.auth.Get("u")
}

// flexibleID is an ID some servers send as a string and others as a number.
type flexibleID string

func (id *flexibleID) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err == nil {
		*id = flexibleID(s)
		return nil
	}
	var n json.Number
	if err := json.Unmarshal(b, &n); err != nil {
		return fmt.Errorf("unexpected ID %s", b)
	}
	*id = flexibleID(n.String())
	return nil
}

type name struct {
	Name string `json:"name"`
}

type songJSON struct {
	ID                 flexibleID `json:"id"`
	Title              string     `json:"title"`
	Album              string     `json:"album"`
	Artist             string     `json:"artist"`
	Artists            []name     `json:"artists"`
	AlbumArtist        string     `json:"albumArtist"`
	DisplayAlbumArtist string     `json:"displayAlbumArtist"`
	AlbumArtists       []name     `json:"albumArtists"`
	PlayCount          int64      `json:"playCount"`
}

func (s songJSON) song() Song {
	song := Song{ID: string(s.ID), Title: s.Title, Album: s.Album, Plays: s.PlayCount}
	add := func(n string) {
		if n = strings.TrimSpace(n); n != "" {
			song.Artists = append(song.Artists, n)
		}
	}
	for _, a := range s.Artists {
		add(a.Name)
	}
	if len(s.Artists) == 0 {
		add(s.Artist)
	}
	for _, a := range s.AlbumArtists {
		add(a.Name)
	}
	add(s.AlbumArtist)
	add(s.DisplayAlbumArtist)
	return song
}

type playlistJSON struct {
	ID    flexibleID `json:"id"`
	Name  string     `json:"name"`
	Owner string     `json:"owner"`
	Entry []songJSON `json:"entry"`
}

// ServerError is a failed call to the Subsonic server; its message says why.
type ServerError struct {
	Endpoint string
	Message  string
}

func (e *ServerError) Error() string { return e.Endpoint + ": " + e.Message }

type subsonicResponse struct {
	Status string `json:"status"`
	Error  *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
	SearchResult3 *struct {
		Song []songJSON `json:"song"`
	} `json:"searchResult3"`
	Playlists *struct {
		Playlist []playlistJSON `json:"playlist"`
	} `json:"playlists"`
	Playlist *playlistJSON `json:"playlist"`
}

func (c *Client) call(ctx context.Context, endpoint string, params url.Values) (*subsonicResponse, error) {
	form := url.Values{}
	for k, v := range c.auth {
		form[k] = v
	}
	form.Set("v", "1.16.1")
	form.Set("c", "koito")
	form.Set("f", "json")
	for k, v := range params {
		form[k] = v
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/rest/"+endpoint,
		bytes.NewBufferString(form.Encode()))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", endpoint, err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", c.userAgent)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, &ServerError{Endpoint: endpoint, Message: "the server can't be reached (" + err.Error() + ")"}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, &ServerError{Endpoint: endpoint, Message: fmt.Sprintf("the server answered HTTP %d", resp.StatusCode)}
	}
	var body struct {
		Response subsonicResponse `json:"subsonic-response"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, &ServerError{Endpoint: endpoint, Message: "the server's answer can't be read"}
	}
	if body.Response.Status != "ok" {
		msg := "unknown error"
		if body.Response.Error != nil {
			msg = body.Response.Error.Message
		}
		return nil, &ServerError{Endpoint: endpoint, Message: msg}
	}
	return &body.Response, nil
}

// librarySongPage is the number of songs asked for at once.
const librarySongPage = 500

// Library returns every song of the library, through searches with an empty query, which
// Navidrome answers with the whole library, page by page.
func (c *Client) Library(ctx context.Context) ([]Song, error) {
	var songs []Song
	for offset := 0; ; offset += librarySongPage {
		r, err := c.call(ctx, "search3", url.Values{
			"query":       {""},
			"songCount":   {fmt.Sprint(librarySongPage)},
			"songOffset":  {fmt.Sprint(offset)},
			"artistCount": {"0"},
			"albumCount":  {"0"},
		})
		if err != nil {
			return nil, fmt.Errorf("Library: %w", err)
		}
		var page []songJSON
		if r.SearchResult3 != nil {
			page = r.SearchResult3.Song
		}
		for _, s := range page {
			songs = append(songs, s.song())
		}
		if len(page) < librarySongPage {
			return songs, nil
		}
	}
}

// PlaylistInfo is a playlist of the server.
type PlaylistInfo struct {
	ID    string
	Name  string
	Owner string
}

// Playlists returns the playlists the user can see: their own and those shared with them.
func (c *Client) Playlists(ctx context.Context) ([]PlaylistInfo, error) {
	r, err := c.call(ctx, "getPlaylists", nil)
	if err != nil {
		return nil, fmt.Errorf("Playlists: %w", err)
	}
	var out []PlaylistInfo
	if r.Playlists != nil {
		for _, p := range r.Playlists.Playlist {
			out = append(out, PlaylistInfo{ID: string(p.ID), Name: p.Name, Owner: p.Owner})
		}
	}
	return out, nil
}

// CreatePlaylist makes a playlist of the songs, in order, and returns its ID.
func (c *Client) CreatePlaylist(ctx context.Context, name string, songIDs []string) (string, error) {
	r, err := c.call(ctx, "createPlaylist", url.Values{"name": {name}, "songId": songIDs})
	if err != nil {
		return "", fmt.Errorf("CreatePlaylist: %w", err)
	}
	if r.Playlist != nil && r.Playlist.ID != "" {
		return string(r.Playlist.ID), nil
	}
	// Servers before API 1.14 don't return the playlist: find it by its name.
	lists, err := c.Playlists(ctx)
	if err != nil {
		return "", fmt.Errorf("CreatePlaylist: %w", err)
	}
	for _, p := range lists {
		if p.Name == name && p.Owner == c.User() {
			return p.ID, nil
		}
	}
	return "", errors.New("CreatePlaylist: the new playlist can't be found")
}

// ReplaceSongs sets the songs of a playlist, in order.
func (c *Client) ReplaceSongs(ctx context.Context, id string, songIDs []string) error {
	if _, err := c.call(ctx, "createPlaylist", url.Values{"playlistId": {id}, "songId": songIDs}); err != nil {
		return fmt.Errorf("ReplaceSongs: %w", err)
	}
	return nil
}

// SetComment sets a playlist's comment.
func (c *Client) SetComment(ctx context.Context, id, comment string) error {
	if _, err := c.call(ctx, "updatePlaylist", url.Values{"playlistId": {id}, "comment": {comment}}); err != nil {
		return fmt.Errorf("SetComment: %w", err)
	}
	return nil
}

// PlaylistSongs returns the IDs of a playlist's songs, in order.
func (c *Client) PlaylistSongs(ctx context.Context, id string) ([]string, error) {
	r, err := c.call(ctx, "getPlaylist", url.Values{"id": {id}})
	if err != nil {
		return nil, fmt.Errorf("PlaylistSongs: %w", err)
	}
	var ids []string
	if r.Playlist != nil {
		for _, s := range r.Playlist.Entry {
			ids = append(ids, string(s.ID))
		}
	}
	return ids, nil
}
