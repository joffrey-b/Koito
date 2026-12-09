package playlist

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
)

const (
	// MaxSongs is the most songs a playlist can be made of.
	MaxSongs = 500
	// libraryTTL is how long the library is kept between a preview and the playlist's creation.
	libraryTTL = 5 * time.Minute
)

// ErrInvalid is returned for a request that can't be planned, such as a number of songs out of
// range or a name taken by another user's playlist, as an *InvalidError.
var ErrInvalid = errors.New("invalid playlist request")

// InvalidError is a request that can't be planned; its message is meant for the user.
type InvalidError struct {
	Message string
}

func (e *InvalidError) Error() string        { return e.Message }
func (e *InvalidError) Is(target error) bool { return target == ErrInvalid }

func invalid(format string, args ...any) error {
	return &InvalidError{Message: fmt.Sprintf(format, args...)}
}

// Store is what a playlist needs from Koito's database.
type Store interface {
	GetTopTracksPaginated(ctx context.Context, opts db.GetItemsOpts) (*db.PaginatedResponse[db.RankedItem[*models.Track]], error)
	GetAlbumTitles(ctx context.Context, ids []int32) (map[int32]string, error)
}

// Request asks for a playlist of the top tracks of a period.
type Request struct {
	Timeframe db.Timeframe
	Period    string // the period's name, e.g. "2025" or "November 2026"
	Songs     int    // how many songs, 1 to MaxSongs
	Name      string // "Your Top Songs <period>" when empty
	// The songs of the preview, by ID, in order: when given, the playlist is made only if its
	// songs are still those, so that it is the one the user saw.
	Expect []string
}

// Entry is one of the top tracks, with the library's song for it.
type Entry struct {
	Rank    int64    `json:"rank"`
	TrackID int32    `json:"track_id"`
	Title   string   `json:"title"`
	Artists []string `json:"artists"`
	Album   string   `json:"album"`
	Listens int64    `json:"listens"`
	Song    *Song    `json:"song,omitempty"`    // the library's song; none when skipped
	Rule    Rule     `json:"rule,omitempty"`    // how the song was chosen
	Skipped string   `json:"skipped,omitempty"` // why the track was left out: "not_found" or "same_song"
}

// Plan is a playlist to make: its songs, in order, and the top tracks left out on the way, whose
// places the next tracks fill.
type Plan struct {
	Name     string  `json:"name"`
	Asked    int     `json:"asked"`
	Songs    []Entry `json:"songs"`
	Skipped  []Entry `json:"skipped"`
	Replaces bool    `json:"replaces"` // the user's playlist with that name gets these songs instead

	playlistID string // the user's playlist with that name, if any
}

// Result is the playlist made.
type Result struct {
	Plan
	PlaylistID string `json:"playlist_id"`
}

// Service makes playlists on one Subsonic server.
type Service struct {
	client *Client

	mu     sync.Mutex
	cached *Library
	loaded time.Time
}

func NewService(client *Client) *Service {
	return &Service{client: client}
}

// library returns the server's library, indexed, read again once it is older than libraryTTL.
// Requests arriving while it is read wait for it rather than reading it again.
func (s *Service) library(ctx context.Context) (*Library, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cached == nil || time.Since(s.loaded) > libraryTTL {
		songs, err := s.client.Library(ctx)
		if err != nil {
			return nil, err
		}
		s.cached, s.loaded = NewLibrary(songs), time.Now()
	}
	return s.cached, nil
}

// existing returns the ID of the user's playlist with that name, or "" when there is none.
func (s *Service) existing(ctx context.Context, name string) (string, error) {
	lists, err := s.client.Playlists(ctx)
	if err != nil {
		return "", err
	}
	var mine []string
	others := false
	for _, p := range lists {
		if p.Name != name {
			continue
		}
		if p.Owner == s.client.User() || p.Owner == "" {
			mine = append(mine, p.ID)
		} else {
			others = true
		}
	}
	switch {
	case len(mine) > 1:
		return "", invalid("There are several playlists named %q: rename or delete all but one.", name)
	case len(mine) == 1:
		return mine[0], nil
	case others:
		return "", invalid("A playlist named %q belongs to another user: choose another name.", name)
	}
	return "", nil
}

// Plan finds the songs of the playlist: the period's top tracks, in Koito's order, that the
// library has, each once. It doesn't change anything on the server.
func (s *Service) Plan(ctx context.Context, store Store, req Request) (*Plan, error) {
	if req.Songs < 1 || req.Songs > MaxSongs {
		return nil, invalid("The number of songs must be between 1 and %d.", MaxSongs)
	}
	name := req.Name
	if name == "" {
		name = "Your Top Songs " + req.Period
	}
	plan := &Plan{Name: name, Asked: req.Songs, Songs: []Entry{}, Skipped: []Entry{}}

	lib, err := s.library(ctx)
	if err != nil {
		return nil, fmt.Errorf("Plan: %w", err)
	}

	// The top tracks, page by page, until the playlist is full or the top tracks run out: twice
	// as many per page as songs asked for, as some may not be in the library.
	used := make(map[string]bool)
	for page := 1; len(plan.Songs) < req.Songs; page++ {
		top, err := store.GetTopTracksPaginated(ctx, db.GetItemsOpts{Page: page, Limit: 2 * req.Songs, Timeframe: req.Timeframe})
		if err != nil {
			return nil, fmt.Errorf("Plan: %w", err)
		}
		var albumIDs []int32
		for _, it := range top.Items {
			if !slices.Contains(albumIDs, it.Item.AlbumID) {
				albumIDs = append(albumIDs, it.Item.AlbumID)
			}
		}
		albums, err := store.GetAlbumTitles(ctx, albumIDs)
		if err != nil {
			return nil, fmt.Errorf("Plan: %w", err)
		}

		for _, it := range top.Items {
			if len(plan.Songs) == req.Songs {
				break
			}
			t := it.Item
			e := Entry{Rank: it.Rank, TrackID: t.ID, Title: t.Title, Album: albums[t.AlbumID], Listens: t.ListenCount, Artists: []string{}}
			for _, a := range t.Artists {
				e.Artists = append(e.Artists, a.Name)
			}
			song, rule := lib.Find(Track{Title: e.Title, Album: e.Album, Artists: e.Artists})
			switch {
			case song == nil:
				e.Skipped = "not_found"
				plan.Skipped = append(plan.Skipped, e)
			case used[song.ID]:
				e.Skipped = "same_song"
				plan.Skipped = append(plan.Skipped, e)
			default:
				used[song.ID] = true
				found := *song
				e.Song, e.Rule = &found, rule
				plan.Songs = append(plan.Songs, e)
			}
		}
		if len(top.Items) == 0 || !top.HasNextPage {
			break
		}
	}

	if plan.playlistID, err = s.existing(ctx, name); err != nil {
		return nil, fmt.Errorf("Plan: %w", err)
	}
	plan.Replaces = plan.playlistID != ""
	return plan, nil
}

// Create makes the playlist planned for the request, or gives the user's playlist with that name
// its songs instead, then checks that the server holds them in order.
func (s *Service) Create(ctx context.Context, store Store, req Request) (*Result, error) {
	plan, err := s.Plan(ctx, store, req)
	if err != nil {
		return nil, fmt.Errorf("Create: %w", err)
	}
	if len(plan.Songs) == 0 {
		return nil, invalid("None of the top tracks is in the library.")
	}
	ids := make([]string, 0, len(plan.Songs))
	for _, e := range plan.Songs {
		ids = append(ids, e.Song.ID)
	}
	if req.Expect != nil && !slices.Equal(ids, req.Expect) {
		return nil, invalid("Your top songs or your library changed since the preview: preview again.")
	}

	id := plan.playlistID
	if id != "" {
		err = s.client.ReplaceSongs(ctx, id, ids)
	} else {
		id, err = s.client.CreatePlaylist(ctx, plan.Name, ids)
		if err == nil {
			// Only a new playlist gets a comment: the user's own stays as they wrote it.
			err = s.client.SetComment(ctx, id, fmt.Sprintf("Top songs of %s, from Koito", req.Period))
		}
	}
	if err != nil {
		return nil, fmt.Errorf("Create: %w", err)
	}

	got, err := s.client.PlaylistSongs(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("Create: %w", err)
	}
	if !slices.Equal(got, ids) {
		msg := fmt.Sprintf("the playlist was saved, but it holds %d songs instead of %d", len(got), len(ids))
		if len(got) == len(ids) {
			msg = "the playlist was saved, but its songs aren't the expected ones, in the expected order"
		}
		return nil, &ServerError{Endpoint: "getPlaylist", Message: msg}
	}
	return &Result{Plan: *plan, PlaylistID: id}, nil
}
