package playlist

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeSubsonic is a Subsonic server with a library and playlists.
type fakeSubsonic struct {
	mu        sync.Mutex
	songs     []map[string]any
	playlists []*fakePlaylist
	searches  int
	// pageCap is the most songs a search sends, however many are asked for; 0 for no cap.
	pageCap int
	// ignoreOffset sends the first page again and again.
	ignoreOffset bool
	// mostSongIDs is the most songs a request carried.
	mostSongIDs int
	// dropLast saves playlists without their last song.
	dropLast bool
}

type fakePlaylist struct {
	ID, Name, Owner, Comment string
	Songs                    []string
}

func (f *fakeSubsonic) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.Method != http.MethodGet || r.ParseForm() != nil {
		http.Error(w, "GET only", http.StatusBadRequest)
		return
	}
	form := r.Form
	reply := func(body map[string]any) {
		body["status"] = "ok"
		json.NewEncoder(w).Encode(map[string]any{"subsonic-response": body})
	}
	f.mostSongIDs = max(f.mostSongIDs, len(form["songId"]), len(form["songIdToAdd"]))
	if form.Get("u") != "koito" || form.Get("t") != "token" || form.Get("s") != "salt" || form.Get("f") != "json" {
		json.NewEncoder(w).Encode(map[string]any{"subsonic-response": map[string]any{
			"status": "failed", "error": map[string]any{"code": 40, "message": "Wrong username or password"}}})
		return
	}
	user := form.Get("u")
	save := func(ids []string) []string {
		if f.dropLast && len(ids) > 0 {
			return ids[:len(ids)-1]
		}
		return ids
	}
	find := func(id string) *fakePlaylist {
		for _, p := range f.playlists {
			if p.ID == id {
				return p
			}
		}
		return nil
	}
	entries := func(p *fakePlaylist) []map[string]any {
		var out []map[string]any
		for _, id := range p.Songs {
			out = append(out, map[string]any{"id": id})
		}
		return out
	}
	switch r.URL.Path {
	case "/rest/search3":
		f.searches++
		offset, _ := strconv.Atoi(form.Get("songOffset"))
		count, _ := strconv.Atoi(form.Get("songCount"))
		if f.pageCap > 0 {
			count = min(count, f.pageCap)
		}
		if f.ignoreOffset {
			offset = 0
		}
		end := min(offset+count, len(f.songs))
		reply(map[string]any{"searchResult3": map[string]any{"song": f.songs[min(offset, end):end]}})
	case "/rest/getPlaylists":
		var list []map[string]any
		for _, p := range f.playlists {
			list = append(list, map[string]any{"id": p.ID, "name": p.Name, "owner": p.Owner})
		}
		reply(map[string]any{"playlists": map[string]any{"playlist": list}})
	case "/rest/createPlaylist":
		if id := form.Get("playlistId"); id != "" {
			find(id).Songs = save(form["songId"])
			reply(map[string]any{})
			return
		}
		p := &fakePlaylist{ID: fmt.Sprintf("pl-%d", len(f.playlists)+1), Name: form.Get("name"), Owner: user, Songs: save(form["songId"])}
		f.playlists = append(f.playlists, p)
		reply(map[string]any{"playlist": map[string]any{"id": p.ID, "name": p.Name, "owner": p.Owner, "entry": entries(p)}})
	case "/rest/updatePlaylist":
		p := find(form.Get("playlistId"))
		if c, ok := form["comment"]; ok {
			p.Comment = c[0]
		}
		p.Songs = append(p.Songs, form["songIdToAdd"]...)
		reply(map[string]any{})
	case "/rest/getPlaylist":
		p := find(form.Get("id"))
		reply(map[string]any{"playlist": map[string]any{"id": p.ID, "name": p.Name, "owner": p.Owner, "entry": entries(p)}})
	default:
		http.NotFound(w, r)
	}
}

// fakeStore returns its tracks as the top tracks, in order, page by page.
type fakeStore struct {
	tracks []*models.Track
	albums map[int32]string
	asked  int // the size of the pages asked for
	pages  int // the number of pages asked for
}

func (s *fakeStore) GetTopTracksPaginated(_ context.Context, opts db.GetItemsOpts) (*db.PaginatedResponse[db.RankedItem[*models.Track]], error) {
	s.asked = opts.Limit
	s.pages++
	resp := &db.PaginatedResponse[db.RankedItem[*models.Track]]{}
	start := (opts.Page - 1) * opts.Limit
	for i := start; i < len(s.tracks) && i < start+opts.Limit; i++ {
		resp.Items = append(resp.Items, db.RankedItem[*models.Track]{Item: s.tracks[i], Rank: int64(i + 1)})
	}
	resp.HasNextPage = start+opts.Limit < len(s.tracks)
	return resp, nil
}

func (s *fakeStore) GetAlbumTitles(_ context.Context, ids []int32) (map[int32]string, error) {
	out := make(map[int32]string)
	for _, id := range ids {
		out[id] = s.albums[id]
	}
	return out, nil
}

func track(id int32, title string, albumID int32, listens int64, artists ...string) *models.Track {
	t := &models.Track{ID: id, Title: title, AlbumID: albumID, ListenCount: listens}
	for _, a := range artists {
		t.Artists = append(t.Artists, models.SimpleArtist{Name: a})
	}
	return t
}

func newTestService(t *testing.T, songs []map[string]any) (*Service, *fakeSubsonic) {
	fake := &fakeSubsonic{songs: songs, playlists: []*fakePlaylist{{ID: "theirs", Name: "Taken", Owner: "someone else"}}}
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	client, err := NewClient(srv.URL+"/", "u=koito&t=token&s=salt", "koito-test")
	require.NoError(t, err)
	return NewService(client), fake
}

func TestPlaylist(t *testing.T) {
	ctx := context.Background()
	svc, fake := newTestService(t, []map[string]any{
		{"id": "s1", "title": "Calamity", "album": "Abyss Pt I", "artist": "Annisokay"},
		{"id": "s2", "title": "Deep Blue (Ft. Amariah Michelle Cook)", "album": "Deep Blue", "artists": []map[string]any{{"name": "Echoveil"}}},
		{"id": "s3", "title": "Halo", "album": "Halo", "artist": "Poppy", "playCount": 3},
	})
	store := &fakeStore{
		tracks: []*models.Track{
			track(1, "Calamity", 10, 609, "Annisokay"),
			track(2, "Not In The Library", 20, 600, "Someone"),
			track(3, "Deep Blue", 30, 556, "Echoveil", "Amariah Michelle Cook"),
			track(4, "Calamity", 40, 500, "Annisokay"), // a copy of 1 in Koito, on another album
			track(5, "Halo", 50, 530, "Poppy"),
			track(6, "Later", 60, 10, "Poppy"),
		},
		albums: map[int32]string{10: "Abyss Pt I", 20: "Nowhere", 30: "Deep Blue", 40: "Abyss Pt I (Deluxe)", 50: "Halo", 60: "Halo"},
	}
	year := Request{Timeframe: db.Timeframe{Year: 2025}, Period: "2025", Songs: 3}

	t.Run("plan", func(t *testing.T) {
		plan, err := svc.Plan(ctx, store, year)
		require.NoError(t, err)
		assert.Equal(t, 6, store.asked, "twice as many top tracks as songs")
		assert.Equal(t, "Your Top Songs 2025", plan.Name)
		assert.False(t, plan.Replaces)
		var songs, skipped []string
		for _, e := range plan.Songs {
			songs = append(songs, e.Song.ID)
		}
		for _, e := range plan.Skipped {
			skipped = append(skipped, fmt.Sprintf("%d:%s", e.TrackID, e.Skipped))
		}
		// The skipped tracks' places are filled by the next ones; "Later" isn't needed.
		assert.Equal(t, []string{"s1", "s2", "s3"}, songs)
		assert.Equal(t, []string{"2:not_found", "4:same_song"}, skipped)
		assert.Equal(t, int64(1), plan.Songs[0].Rank)
		assert.Equal(t, "Abyss Pt I", plan.Songs[0].Album)
		assert.Equal(t, SameAlbum, plan.Songs[0].Rule)
		assert.Equal(t, []string{"Echoveil", "Amariah Michelle Cook"}, plan.Songs[1].Artists)
		assert.Empty(t, fake.playlists[1:], "a plan changes nothing")
	})

	t.Run("create, then replace", func(t *testing.T) {
		searches := fake.searches
		res, err := svc.Create(ctx, store, year)
		require.NoError(t, err)
		assert.Equal(t, searches, fake.searches, "the library is read once, then kept for a while")
		require.Len(t, fake.playlists, 2)
		created := fake.playlists[1]
		assert.Equal(t, "Your Top Songs 2025", created.Name)
		assert.Equal(t, "koito", created.Owner)
		assert.Equal(t, []string{"s1", "s2", "s3"}, created.Songs)
		assert.Equal(t, "Top songs of 2025, from Koito", created.Comment)
		assert.Equal(t, created.ID, res.PlaylistID)
		assert.False(t, res.Replaces)

		// The user writes their own comment; making the playlist again keeps it.
		created.Comment = "My year"
		year.Songs = 1
		res, err = svc.Create(ctx, store, year)
		require.NoError(t, err)
		require.Len(t, fake.playlists, 2, "the same playlist")
		assert.Equal(t, []string{"s1"}, created.Songs)
		assert.True(t, res.Replaces)
		assert.Equal(t, created.ID, res.PlaylistID)
		assert.Equal(t, "My year", created.Comment)
	})

	t.Run("only the previewed songs", func(t *testing.T) {
		req := year
		req.Songs = 2
		req.Expect = []string{"s1", "s3"} // the preview had other songs
		_, err := svc.Create(ctx, store, req)
		assert.ErrorIs(t, err, ErrInvalid)
		assert.Equal(t, []string{"s1"}, fake.playlists[1].Songs, "nothing changed")
		req.Expect = []string{"s1", "s2"}
		_, err = svc.Create(ctx, store, req)
		require.NoError(t, err)
		assert.Equal(t, []string{"s1", "s2"}, fake.playlists[1].Songs)
	})

	t.Run("a saved playlist that differs", func(t *testing.T) {
		fake.dropLast = true
		defer func() { fake.dropLast = false }()
		_, err := svc.Create(ctx, store, Request{Timeframe: db.Timeframe{Year: 2025}, Period: "2025", Songs: 3, Name: "Other"})
		var server *ServerError
		require.ErrorAs(t, err, &server)
		assert.Equal(t, "the playlist was saved, but it holds 2 songs instead of 3", server.Message)
	})

	t.Run("refused", func(t *testing.T) {
		for _, req := range []Request{
			{Period: "2025", Songs: 0},
			{Period: "2025", Songs: MaxSongs + 1},
			{Period: "2025", Songs: 5, Name: "Taken"},
		} {
			_, err := svc.Plan(ctx, store, req)
			assert.ErrorIs(t, err, ErrInvalid, req)
		}
		_, err := svc.Create(ctx, &fakeStore{}, Request{Period: "2025", Songs: 5, Name: "Empty"})
		assert.ErrorIs(t, err, ErrInvalid, "no song to put in it")
	})
}

func TestPlaylistBeyondTheFirstPage(t *testing.T) {
	// The first three top tracks aren't in the library: with pages of two tracks (twice the one
	// song asked for), the song is on the second page.
	svc, _ := newTestService(t, []map[string]any{{"id": "s4", "title": "Four", "album": "A", "artist": "X"}})
	store := &fakeStore{
		tracks: []*models.Track{track(1, "One", 1, 9, "X"), track(2, "Two", 1, 8, "X"), track(3, "Three", 1, 7, "X"), track(4, "Four", 1, 6, "X")},
		albums: map[int32]string{1: "A"},
	}
	plan, err := svc.Plan(context.Background(), store, Request{Period: "2025", Songs: 1})
	require.NoError(t, err)
	require.Len(t, plan.Songs, 1)
	assert.Equal(t, "s4", plan.Songs[0].Song.ID)
	assert.Len(t, plan.Skipped, 3)
	assert.Equal(t, 2, store.asked)
	assert.Equal(t, 2, store.pages)

	// When the top tracks run out, the playlist is shorter.
	plan, err = svc.Plan(context.Background(), store, Request{Period: "2025", Songs: 3})
	require.NoError(t, err)
	assert.Len(t, plan.Songs, 1)
	assert.Equal(t, 3, plan.Asked)
}

func TestLongPlaylists(t *testing.T) {
	var songs []map[string]any
	var tracks []*models.Track
	for i := 1; i <= 250; i++ {
		songs = append(songs, map[string]any{"id": fmt.Sprintf("s%d", i), "title": fmt.Sprintf("Song %d", i), "album": "A", "artist": "X"})
		tracks = append(tracks, track(int32(i), fmt.Sprintf("Song %d", i), 1, int64(1000-i), "X"))
	}
	svc, fake := newTestService(t, songs)
	store := &fakeStore{tracks: tracks, albums: map[int32]string{1: "A"}}
	req := Request{Period: "2025", Songs: 250}
	for i := 0; i < 2; i++ { // made, then replaced
		res, err := svc.Create(context.Background(), store, req)
		require.NoError(t, err)
		require.Len(t, fake.playlists, 2)
		require.Len(t, fake.playlists[1].Songs, 250)
		assert.Equal(t, "s1", fake.playlists[1].Songs[0])
		assert.Equal(t, "s250", fake.playlists[1].Songs[249], "in order")
		assert.Equal(t, i == 1, res.Replaces)
	}
	assert.Equal(t, songsPerRequest, fake.mostSongIDs, "at most 100 songs per request")
}

func TestLibraryPages(t *testing.T) {
	var songs []map[string]any
	for i := 0; i < 2*librarySongPage+1; i++ {
		songs = append(songs, map[string]any{"id": i, "title": fmt.Sprintf("Song %d", i), "album": "A", "artist": "B"})
	}
	svc, fake := newTestService(t, songs)
	got, err := svc.client.Library(context.Background())
	require.NoError(t, err)
	require.Len(t, got, len(songs))
	assert.Equal(t, "1000", got[1000].ID, "numeric IDs are read as text")
	assert.Equal(t, 4, fake.searches, "until an empty page")

	// A server sending fewer songs than asked for is read to the end.
	fake.searches, fake.pageCap = 0, 100
	got, err = svc.client.Library(context.Background())
	require.NoError(t, err)
	assert.Len(t, got, len(songs))
	assert.Equal(t, 12, fake.searches)

	// A server ignoring the offset isn't read forever.
	fake.searches, fake.pageCap, fake.ignoreOffset = 0, 0, true
	got, err = svc.client.Library(context.Background())
	require.NoError(t, err)
	assert.Len(t, got, librarySongPage)
	assert.Equal(t, 2, fake.searches)
}

func TestArtistsAsOneText(t *testing.T) {
	svc, _ := newTestService(t, []map[string]any{
		{"id": "s1", "title": "Duet", "album": "A", "artist": "Artist A & Artist B"},
		{"id": "s2", "title": "Guest", "album": "A", "artist": "Artist C feat. Artist D"},
	})
	lib, err := svc.library(context.Background())
	require.NoError(t, err)
	for _, c := range []struct {
		track Track
		id    string
	}{
		{Track{"Duet", "A", []string{"Artist A", "Artist B"}}, "s1"},
		{Track{"Duet", "A", []string{"Artist B"}}, "s1"},
		{Track{"Duet", "A", []string{"Artist A & Artist B"}}, "s1"},
		{Track{"Guest", "A", []string{"Artist C"}}, "s2"},
	} {
		song, _ := lib.Find(c.track)
		require.NotNil(t, song, c.track.Artists)
		assert.Equal(t, c.id, song.ID)
	}
	song, _ := lib.Find(Track{"Duet", "A", []string{"Artist E"}})
	assert.Nil(t, song)
}

func TestWrongCredentials(t *testing.T) {
	fake := &fakeSubsonic{}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	client, err := NewClient(srv.URL, "u=koito&t=wrong&s=salt", "koito-test")
	require.NoError(t, err)
	_, err = client.Library(context.Background())
	assert.ErrorContains(t, err, "Wrong username or password")

	_, err = NewClient(srv.URL, "t=token&s=salt", "koito-test")
	assert.Error(t, err, "no user")
}
