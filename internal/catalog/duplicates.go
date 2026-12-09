package catalog

import (
	"sort"
	"strings"
	"unicode"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/utils"
	"golang.org/x/text/unicode/norm"
)

// Finding artists, albums and tracks that are most likely the same under slightly different names,
// the kind of split a re-tag or an import leaves behind:
//
//   - artists with the same name once capitals, accents, spaces and punctuation are set aside
//     ("Rise To Fall" and "Rise to Fall"; "&" and "and" still count as different);
//   - albums with the same title by the same main artist, compared the same way;
//   - tracks with the same title on albums with the same title by the same main artist, compared
//     the same way with their featured-artist credits set aside, when the featured artists agree
//     ("Kundalini" by Deadlands and The Pretty Wild, and "Kundalini (Ft. The Pretty Wild)" by
//     Deadlands). Albums are compared by title, so that the tracks of an album split in two are
//     found too.
//
// Editions and versions have different titles and stay apart ("(Deluxe Edition)", "(Live)",
// "- Single"), and so do tracks crediting different featured artists ("Jet Lag (Ft. Marie-Mai)" and
// "Jet Lag (Ft. Natasha Bedingfield)").

// Duplicate is an entry of a group of possible duplicates.
type Duplicate struct {
	ID      int32    `json:"id"`
	Name    string   `json:"name"`
	Artists []string `json:"artists,omitempty"`  // an album's main artist; a track's artists
	Album   string   `json:"album,omitempty"`    // a track's album
	AlbumID int32    `json:"album_id,omitempty"` // a track's album
	Listens int64    `json:"listens"`
}

// Duplicates are groups of possible duplicates. Each group starts with the entry suggested to
// keep: for tracks, the one with the most featured artists, then the one crediting the most in its
// title, then the most played; for artists and albums, the most played. Groups with the most
// listens come first.
type Duplicates struct {
	Artists [][]Duplicate `json:"artists"`
	Albums  [][]Duplicate `json:"albums"`
	Tracks  [][]Duplicate `json:"tracks"`
}

// comparableName is a name without case, accents, spaces or punctuation: only its letters and
// digits, in any script, in lower case and without their accent marks ("Beyoncé" and "Beyonce"
// compare the same; "MØ" and "M", or "Røyksopp" and "Royksopp", don't, as "ø" is a letter of its
// own). A name without any letter or digit, such as "!!!", is kept as it is, in lower case and
// with single spaces.
func comparableName(name string) string {
	var b strings.Builder
	for _, r := range norm.NFKD.String(name) {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			b.WriteRune(unicode.ToLower(r))
		}
	}
	if b.Len() > 0 {
		return b.String()
	}
	return strings.ToLower(strings.Join(strings.Fields(name), " "))
}

// groupBy returns the groups of entries sharing a key, of two entries or more, each sorted with
// less.
func groupBy[T any](entries []T, key func(T) string, less func(a, b T) bool) [][]T {
	byKey := make(map[string][]T)
	var keys []string
	for _, e := range entries {
		k := key(e)
		if _, ok := byKey[k]; !ok {
			keys = append(keys, k)
		}
		byKey[k] = append(byKey[k], e)
	}
	var groups [][]T
	for _, k := range keys {
		if g := byKey[k]; len(g) > 1 {
			sort.SliceStable(g, func(i, j int) bool { return less(g[i], g[j]) })
			groups = append(groups, g)
		}
	}
	return groups
}

// mostPlayed orders entries by listens, the most first, then by ID.
func mostPlayed(a, b Duplicate) bool {
	if a.Listens != b.Listens {
		return a.Listens > b.Listens
	}
	return a.ID < b.ID
}

// sortGroups puts the groups with the most listens first, then by their first entry's ID.
func sortGroups(groups [][]Duplicate) [][]Duplicate {
	total := func(g []Duplicate) (n int64) {
		for _, d := range g {
			n += d.Listens
		}
		return n
	}
	sort.SliceStable(groups, func(i, j int) bool {
		if ti, tj := total(groups[i]), total(groups[j]); ti != tj {
			return ti > tj
		}
		return groups[i][0].ID < groups[j][0].ID
	})
	if groups == nil {
		groups = [][]Duplicate{}
	}
	return groups
}

// FindDuplicates groups the artists, albums and tracks that are most likely duplicates.
func FindDuplicates(artists []db.ListenedArtist, albums []db.ListenedAlbum, tracks []db.ListenedTrack) Duplicates {
	var out Duplicates

	artistEntries := make([]Duplicate, 0, len(artists))
	for _, a := range artists {
		artistEntries = append(artistEntries, Duplicate{ID: a.ID, Name: a.Name, Listens: a.Listens})
	}
	out.Artists = sortGroups(groupBy(artistEntries, func(d Duplicate) string {
		return comparableName(d.Name)
	}, mostPlayed))

	albumEntries := make([]Duplicate, 0, len(albums))
	for _, a := range albums {
		d := Duplicate{ID: a.ID, Name: a.Title, Listens: a.Listens}
		if a.Artist != "" {
			d.Artists = []string{a.Artist}
		}
		albumEntries = append(albumEntries, d)
	}
	out.Albums = sortGroups(groupBy(albumEntries, func(d Duplicate) string {
		return comparableName(d.Name) + "\x00" + comparableName(mainArtist(d))
	}, mostPlayed))

	out.Tracks = sortGroups(trackDuplicates(tracks))
	return out
}

func mainArtist(d Duplicate) string {
	if len(d.Artists) == 0 {
		return ""
	}
	return d.Artists[0]
}

// trackVariant is a track with its title without featuring credits, the featured artists its
// title credits, and all its featured artists: those of its title and its artists other than the
// main one. Featured artists are compared by comparableName.
type trackVariant struct {
	Duplicate
	base     string
	credited map[string]bool
	featured map[string]bool
}

func includes(a, b map[string]bool) bool {
	for name := range b {
		if !a[name] {
			return false
		}
	}
	return true
}

// trackDuplicates groups the tracks of albums with the same title by the same main artist with the
// same title, featuring credits aside, then splits each group into versions whose featured artists
// agree. Tracks with the most featured artists come first, and a track joins the version whose
// every track has featured artists that include its own, or are included in them. A track that
// several versions would fit, such as one without featured artists next to versions featuring
// different artists, is left out, as it can't be told which it belongs to.
func trackDuplicates(tracks []db.ListenedTrack) [][]Duplicate {
	variants := make([]trackVariant, 0, len(tracks))
	for _, t := range tracks {
		base, credited := utils.SplitFeaturing(t.Title)
		v := trackVariant{
			Duplicate: Duplicate{ID: t.ID, Name: t.Title, Artists: t.Artists, Album: t.Album, AlbumID: t.AlbumID, Listens: t.Listens},
			base:      base,
			credited:  make(map[string]bool),
			featured:  make(map[string]bool),
		}
		for _, name := range credited {
			v.credited[comparableName(name)] = true
			v.featured[comparableName(name)] = true
		}
		for i, artist := range t.Artists {
			if i == 0 {
				continue
			}
			for _, name := range utils.SplitCreditNames(artist) {
				v.featured[comparableName(name)] = true
			}
		}
		variants = append(variants, v)
	}

	groups := groupBy(variants, func(v trackVariant) string {
		return comparableName(v.Album) + "\x00" + comparableName(mainArtist(v.Duplicate)) + "\x00" + comparableName(v.base)
	}, func(a, b trackVariant) bool {
		if len(a.featured) != len(b.featured) {
			return len(a.featured) > len(b.featured)
		}
		if len(a.credited) != len(b.credited) {
			return len(a.credited) > len(b.credited)
		}
		return mostPlayed(a.Duplicate, b.Duplicate)
	})

	var out [][]Duplicate
	for _, g := range groups {
		var versions [][]trackVariant
		for _, v := range g {
			var fits []int
			for i, version := range versions {
				agree := true
				for _, other := range version {
					if !includes(other.featured, v.featured) && !includes(v.featured, other.featured) {
						agree = false
						break
					}
				}
				if agree {
					fits = append(fits, i)
				}
			}
			switch len(fits) {
			case 0:
				versions = append(versions, []trackVariant{v})
			case 1:
				versions[fits[0]] = append(versions[fits[0]], v)
			}
		}
		for _, version := range versions {
			if len(version) < 2 {
				continue
			}
			entries := make([]Duplicate, 0, len(version))
			for _, v := range version {
				entries = append(entries, v.Duplicate)
			}
			out = append(out, entries)
		}
	}
	return out
}
