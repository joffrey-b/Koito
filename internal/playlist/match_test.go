package playlist

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFind(t *testing.T) {
	lib := NewLibrary([]Song{
		{ID: "a", Title: "Song A", Album: "Album One", Artists: []string{"Artist One"}},
		{ID: "b", Title: "Song B (Ft. Guest Star)", Album: "Album One", Artists: []string{"Artist One"}},
		{ID: "c", Title: "Song C", Album: "Album Two (Deluxe Edition)", Artists: []string{"Artist Two"}},
		{ID: "d1", Title: "Song D", Album: "Album Three", Artists: []string{"Artist Two"}, Plays: 1},
		{ID: "d2", Title: "Song D", Album: "Greatest Hits", Artists: []string{"Artist Two"}, Plays: 2},
		{ID: "e", Title: "Rise & Fall", Album: "Greatest Hits", Artists: []string{"Currents", "Artist Two"}},
		// The same song twice on an album, with and without its credit: the same title first.
		{ID: "f1", Title: "Song F", Album: "Copies", Artists: []string{"Artist Four"}},
		{ID: "f2", Title: "Song F (Ft. Guest)", Album: "Copies", Artists: []string{"Artist Four"}},
		// Accents and punctuation aside.
		{ID: "h", Title: "Beyoncé Song!", Album: "Lemon", Artists: []string{"Beyoncé"}},
		// Found through its album artist.
		{ID: "g", Title: "Guest Track", Album: "Compilation", Artists: []string{"Someone", "Various Artists"}},
	})

	cases := []struct {
		track Track
		id    string
		rule  Rule
	}{
		{Track{"Song A", "Album One", []string{"Artist One"}}, "a", SameAlbum},
		{Track{"song a", "ALBUM ONE", []string{"artist one"}}, "a", SameAlbum},
		// The featured artist as an artist in Koito, in the title in the library.
		{Track{"Song B", "Album One", []string{"Artist One", "Guest Star"}}, "b", SameAlbum},
		{Track{"Song C", "Album Two", []string{"Artist Two"}}, "c", EditionAside},
		{Track{"Song C", "Album Two - Single", []string{"Artist Two"}}, "c", EditionAside},
		// On another album: the version played the most on the server.
		{Track{"Song D", "Some Single", []string{"Artist Two"}}, "d2", MostPlayed},
		{Track{"Song D", "Album Three", []string{"Artist Two"}}, "d1", SameAlbum},
		{Track{"Rise & Fall", "Somewhere", []string{"Currents"}}, "e", OnlyVersion},
		{Track{"Song F (Ft. Guest)", "Copies", []string{"Artist Four"}}, "f2", SameAlbum},
		{Track{"Song F", "Copies", []string{"Artist Four", "Guest"}}, "f1", SameAlbum},
		{Track{"Beyonce Song", "Lemon", []string{"Beyonce"}}, "h", SameAlbum},
		{Track{"Guest Track", "Compilation", []string{"Various Artists"}}, "g", SameAlbum},
	}
	for _, c := range cases {
		song, rule := lib.Find(c.track)
		require.NotNil(t, song, c.track.Title)
		assert.Equal(t, c.id, song.ID, c.track.Title)
		assert.Equal(t, c.rule, rule, c.track.Title)
	}

	for _, missing := range []Track{
		{"Missing Song", "Nowhere", []string{"Artist Three"}},
		{"Song A", "Album One", []string{"Another Artist"}}, // the right title by another artist
		{"Song B (Live)", "Album One", []string{"Artist One"}},
	} {
		song, _ := lib.Find(missing)
		assert.Nil(t, song, missing.Title)
	}
}

func TestAlbumRoot(t *testing.T) {
	for _, album := range []string{"Only Inhuman - Tour Edition", "Only Inhuman (Deluxe)", "Only Inhuman [Remastered] CD1", "only inhuman"} {
		assert.Equal(t, "onlyinhuman", albumRoot(album), album)
	}
	// A title that is nothing but brackets is kept.
	assert.Equal(t, "intro", albumRoot("(Intro)"))
	// Other recordings and other volumes aren't editions.
	assert.NotEqual(t, albumRoot("Greatest Hits - Vol. 1"), albumRoot("Greatest Hits - Vol. 2"))
	assert.NotEqual(t, albumRoot("Dark Sun"), albumRoot("Dark Sun (Live)"))
	assert.NotEqual(t, albumRoot("Greatest Hits (Vol. 1)"), albumRoot("Greatest Hits (Vol. 2)"))
	assert.Equal(t, albumRoot("Dark Sun"), albumRoot("Dark Sun (Disc 2)"))
	assert.Equal(t, albumRoot("Dark Sun"), albumRoot("Dark Sun - Single"))
}
