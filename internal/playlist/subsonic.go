package playlist

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gabehf/koito/internal/utils"
)

// Client calls a Subsonic server with the authentication parameters Koito is configured with
// (KOITO_SUBSONIC_URL and KOITO_SUBSONIC_PARAMS). Requests are plain GET requests, which every
// Subsonic server accepts; songs are sent songsPerRequest at a time, so that URLs stay short
// enough for reverse proxies.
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
	// A name from a list of artists.
	add := func(n string) {
		if n = strings.TrimSpace(n); n != "" {
			song.Artists = append(song.Artists, n)
			song.names = append(song.names, n)
		}
	}
	// Artists given as one text: the text, and the names in it ("A & B", "A feat. B").
	addText := func(n string) {
		if n = strings.TrimSpace(n); n == "" {
			return
		}
		add(n)
		base, featured := utils.SplitFeaturing(n)
		song.names = append(song.names, base)
		song.names = append(song.names, utils.SplitCreditNames(base)...)
		song.names = append(song.names, featured...)
	}
	for _, a := range s.Artists {
		add(a.Name)
	}
	if len(s.Artists) == 0 {
		addText(s.Artist)
	}
	for _, a := range s.AlbumArtists {
		add(a.Name)
	}
	if len(s.AlbumArtists) == 0 {
		addText(s.AlbumArtist)
		addText(s.DisplayAlbumArtist)
	}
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
	query := url.Values{}
	for k, v := range c.auth {
		query[k] = v
	}
	query.Set("v", "1.16.1")
	query.Set("c", "koito")
	query.Set("f", "json")
	for k, v := range params {
		query[k] = v
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/rest/"+endpoint+"?"+query.Encode(), nil)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", endpoint, err)
	}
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

const (
	// librarySongPage is the number of songs asked for at once; servers may send fewer.
	librarySongPage = 500
	// maxLibraryPages stops the reading of a server that would never send an empty page.
	maxLibraryPages = 2000
	// songsPerRequest is the most songs sent in one request.
	songsPerRequest = 100
)

// Library returns every song of the library, through searches with an empty query, which
// Navidrome answers with the whole library, page by page, until a page comes back empty.
func (c *Client) Library(ctx context.Context) ([]Song, error) {
	var songs []Song
	var previousFirst flexibleID
	offset := 0
	for page := 0; page < maxLibraryPages; page++ {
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
		var found []songJSON
		if r.SearchResult3 != nil {
			found = r.SearchResult3.Song
		}
		// An empty page is the end; the same page again means the server ignores the offset.
		if len(found) == 0 || (page > 0 && found[0].ID == previousFirst) {
			return songs, nil
		}
		previousFirst = found[0].ID
		for _, s := range found {
			songs = append(songs, s.song())
		}
		offset += len(found)
	}
	return nil, errors.New("Library: the server keeps sending songs")
}

// chunks splits ids into groups of songsPerRequest.
func chunks(ids []string) [][]string {
	var out [][]string
	for len(ids) > songsPerRequest {
		out = append(out, ids[:songsPerRequest])
		ids = ids[songsPerRequest:]
	}
	return append(out, ids)
}

// addSongs adds songs at the end of a playlist, in order.
func (c *Client) addSongs(ctx context.Context, id string, ids [][]string) error {
	for _, chunk := range ids {
		if _, err := c.call(ctx, "updatePlaylist", url.Values{"playlistId": {id}, "songIdToAdd": chunk}); err != nil {
			return err
		}
	}
	return nil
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
	parts := chunks(songIDs)
	r, err := c.call(ctx, "createPlaylist", url.Values{"name": {name}, "songId": parts[0]})
	if err != nil {
		return "", fmt.Errorf("CreatePlaylist: %w", err)
	}
	id := ""
	if r.Playlist != nil {
		id = string(r.Playlist.ID)
	}
	if id == "" {
		// Servers before API 1.14 don't return the playlist: find it by its name.
		lists, err := c.Playlists(ctx)
		if err != nil {
			return "", fmt.Errorf("CreatePlaylist: %w", err)
		}
		for _, p := range lists {
			if p.Name == name && (p.Owner == c.User() || p.Owner == "") {
				id = p.ID
			}
		}
		if id == "" {
			return "", errors.New("CreatePlaylist: the new playlist can't be found")
		}
	}
	if err := c.addSongs(ctx, id, parts[1:]); err != nil {
		return "", fmt.Errorf("CreatePlaylist: %w", err)
	}
	return id, nil
}

// ReplaceSongs sets the songs of a playlist, in order: createPlaylist with a playlist's ID
// replaces its songs.
func (c *Client) ReplaceSongs(ctx context.Context, id string, songIDs []string) error {
	parts := chunks(songIDs)
	if _, err := c.call(ctx, "createPlaylist", url.Values{"playlistId": {id}, "songId": parts[0]}); err != nil {
		return fmt.Errorf("ReplaceSongs: %w", err)
	}
	if err := c.addSongs(ctx, id, parts[1:]); err != nil {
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
