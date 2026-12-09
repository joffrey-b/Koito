// Package playlist makes playlists on a Subsonic server, such as Navidrome, from Koito's top
// tracks of a year or a month.
package playlist

import (
	"regexp"
	"sort"
	"strings"

	"github.com/gabehf/koito/internal/catalog"
	"github.com/gabehf/koito/internal/utils"
)

// How a Koito track is found in the Subsonic library: by one of its artists (or an album artist
// of the song) and its title, once case, accents, punctuation and featured-artist credits are set
// aside; then, among the songs found, on the same album, else on the same album once edition or
// disc suffixes are set aside ("- Tour Edition", "(Deluxe)", "CD1", but not "(Live)" or "- Vol. 2",
// which are other recordings), else the only version, else the version played the most on the
// server.

// Rule tells how a track's song was chosen.
type Rule string

const (
	SameAlbum    Rule = "same_album"
	EditionAside Rule = "edition_aside"
	OnlyVersion  Rule = "only_version"
	MostPlayed   Rule = "most_played"
)

// Song is a song of the Subsonic library.
type Song struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Album   string   `json:"album"`
	Artists []string `json:"artists"` // its artists, then its album artists
	Plays   int64    `json:"-"`       // the server's play count

	// names are the artist names the song is found by: Artists, and the names in an artist
	// given as one text, such as "A & B" or "A feat. B". Artists when empty.
	names []string
}

// Track is a track to find in the library.
type Track struct {
	Title   string
	Album   string
	Artists []string
}

// editionSuffix matches one trailing edition or disc qualifier: "(Deluxe Edition)", "[Remastered
// 2011]", " - Single", " - Tour Edition", "CD1", "(Disc 2)". The words are those Koito sets aside
// when it looks for album covers on Deezer.
var editionSuffix = regexp.MustCompile(`(?i)\s*(?:` +
	`[(\[][^()\[\]]*\b(?:ep|single|deluxe|edition|remaster|remastered|anniversary|expanded|bonus|reissue|explicit|disc|cd)\b[^()\[\]]*[)\]]` +
	`|-\s+[^-()\[\]]*\b(?:ep|single|deluxe|edition|remaster|remastered|anniversary|expanded|bonus|reissue|explicit)\b[^-()\[\]]*` +
	`|(?:cd|disc)\s*\d+` +
	`)\s*$`)

// baseTitle is a title without its featured-artist credits, as compared.
func baseTitle(title string) string {
	base, _ := utils.SplitFeaturing(title)
	return catalog.ComparableName(base)
}

// albumRoot is an album title without its edition or disc suffixes, as compared.
func albumRoot(album string) string {
	a := strings.TrimSpace(album)
	for {
		b := strings.TrimSpace(editionSuffix.ReplaceAllString(a, ""))
		if b == a || b == "" {
			return catalog.ComparableName(a)
		}
		a = b
	}
}

type songKey struct {
	artist, title string
}

// Library is the Subsonic library, indexed for Find.
type Library struct {
	byKey map[songKey][]*Song
}

// NewLibrary indexes songs by each of their artist names and their base title.
func NewLibrary(songs []Song) *Library {
	l := &Library{byKey: make(map[songKey][]*Song)}
	for i := range songs {
		s := &songs[i]
		names := s.names
		if len(names) == 0 {
			names = s.Artists
		}
		seen := make(map[string]bool)
		for _, artist := range names {
			a := catalog.ComparableName(artist)
			if artist == "" || seen[a] {
				continue
			}
			seen[a] = true
			k := songKey{a, baseTitle(s.Title)}
			l.byKey[k] = append(l.byKey[k], s)
		}
	}
	return l
}

// Find returns the library's song for a track and how it was chosen, or nil when the library
// has none.
func (l *Library) Find(t Track) (*Song, Rule) {
	var candidates []*Song
	seen := make(map[string]bool)
	for _, artist := range t.Artists {
		for _, s := range l.byKey[songKey{catalog.ComparableName(artist), baseTitle(t.Title)}] {
			if !seen[s.ID] {
				seen[s.ID] = true
				candidates = append(candidates, s)
			}
		}
	}
	if len(candidates) == 0 {
		return nil, ""
	}

	var found []*Song
	var rule Rule
	album, root := catalog.ComparableName(t.Album), albumRoot(t.Album)
	for _, try := range []struct {
		rule Rule
		ok   func(*Song) bool
	}{
		{SameAlbum, func(s *Song) bool { return catalog.ComparableName(s.Album) == album }},
		{EditionAside, func(s *Song) bool { return albumRoot(s.Album) == root }},
	} {
		for _, s := range candidates {
			if try.ok(s) {
				found = append(found, s)
			}
		}
		if len(found) > 0 {
			rule = try.rule
			break
		}
	}
	if len(found) == 0 {
		versions := make(map[[2]string]bool)
		for _, s := range candidates {
			versions[[2]string{catalog.ComparableName(s.Album), baseTitle(s.Title)}] = true
		}
		if len(versions) == 1 {
			// The same song, several times (duplicate files).
			found, rule = candidates, OnlyVersion
		} else {
			best := candidates[0]
			for _, s := range candidates[1:] {
				if s.Plays > best.Plays || (s.Plays == best.Plays && s.ID < best.ID) {
					best = s
				}
			}
			found, rule = []*Song{best}, MostPlayed
		}
	}

	// Among copies of the song, the exact title first, then a stable choice.
	title := catalog.ComparableName(t.Title)
	sort.SliceStable(found, func(i, j int) bool {
		ei, ej := catalog.ComparableName(found[i].Title) == title, catalog.ComparableName(found[j].Title) == title
		if ei != ej {
			return ei
		}
		return found[i].ID < found[j].ID
	})
	return found[0], rule
}
