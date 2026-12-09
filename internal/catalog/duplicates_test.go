package catalog_test

// Tests of the duplicate finder's rules.

import (
	"testing"

	"github.com/gabehf/koito/internal/catalog"
	"github.com/gabehf/koito/internal/db"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func ids(groups [][]catalog.Duplicate) [][]int32 {
	out := [][]int32{}
	for _, g := range groups {
		var group []int32
		for _, d := range g {
			group = append(group, d.ID)
		}
		out = append(out, group)
	}
	return out
}

func TestFindDuplicateArtists(t *testing.T) {
	d := catalog.FindDuplicates([]db.ListenedArtist{
		{ID: 1, Name: "Rise To Fall", Listens: 3},
		{ID: 2, Name: "Rise to Fall", Listens: 40},
		{ID: 3, Name: "Rise-To-Fall", Listens: 1},
		{ID: 4, Name: "Beyoncé", Listens: 5},
		{ID: 5, Name: "Beyonce", Listens: 5},
		{ID: 6, Name: "Simon & Garfunkel", Listens: 9},
		{ID: 7, Name: "Simon and Garfunkel", Listens: 9},
		{ID: 8, Name: "ずっと真夜中でいいのに。", Listens: 2},
		{ID: 9, Name: "ずっと真夜中でいいのに。 ", Listens: 1},
		{ID: 10, Name: "ヨルシカ", Listens: 2},
	}, nil, nil)
	// The most played first in each group, the groups with the most listens first. "&" and "and"
	// differ; names without Latin letters compare without case and extra spaces only.
	assert.Equal(t, [][]int32{{2, 1, 3}, {4, 5}, {8, 9}}, ids(d.Artists))
	assert.Equal(t, [][]int32{}, ids(d.Albums))
	assert.Equal(t, [][]int32{}, ids(d.Tracks))
}

func TestFindDuplicateAlbums(t *testing.T) {
	d := catalog.FindDuplicates(nil, []db.ListenedAlbum{
		{ID: 1, Title: "Sleepwalking", Artist: "YAGKI", Listens: 100},
		{ID: 2, Title: "SleepWalking", Artist: "Yagki", Listens: 2},
		{ID: 3, Title: "Sleepwalking", Artist: "Someone Else", Listens: 7},
		{ID: 4, Title: "Sleepwalking (Deluxe Edition)", Artist: "YAGKI", Listens: 5},
		{ID: 5, Title: "Sleepwalking - Single", Artist: "YAGKI", Listens: 5},
	}, nil)
	// Another artist's album and other editions stay apart.
	assert.Equal(t, [][]int32{{1, 2}}, ids(d.Albums))
	require.Len(t, d.Albums, 1)
	assert.Equal(t, []string{"YAGKI"}, d.Albums[0][0].Artists)
}

func TestFindDuplicateTracks(t *testing.T) {
	track := func(id int32, title string, artists []string, album string, listens int64) db.ListenedTrack {
		return db.ListenedTrack{ID: id, Title: title, AlbumID: id * 10, Album: album, Artists: artists, Listens: listens}
	}
	d := catalog.FindDuplicates(nil, nil, []db.ListenedTrack{
		// The same song, with the featured artist in the title or as an artist: the title crediting
		// them is suggested, even with fewer listens.
		track(1, "Kundalini", []string{"Deadlands", "The Pretty Wild"}, "Kundalini", 50),
		track(2, "Kundalini (Ft. The Pretty Wild)", []string{"Deadlands"}, "Kundalini", 3),
		// Different featured artists: different versions.
		track(3, "Jet Lag (Ft. Marie-Mai)", []string{"Simple Plan"}, "Get Your Heart On!", 9),
		track(4, "Jet Lag (Ft. Natasha Bedingfield)", []string{"Simple Plan"}, "Get Your Heart On!", 8),
		// A live version and the same title on another album stay apart.
		track(5, "Paper Heart", []string{"Dayseeker"}, "Dark Sun", 4),
		track(6, "Paper Heart (Live)", []string{"Dayseeker"}, "Dark Sun", 4),
		track(7, "Paper Heart", []string{"Dayseeker"}, "Another Album", 4),
		// Capitals and punctuation in the title.
		track(8, "Rise & Fall", []string{"Currents"}, "The Way It Ends", 30),
		track(9, "Rise & fall", []string{"Currents"}, "The Way It Ends", 2),
		// Bare title with two compatible but different credits: it fits both, so it's left out.
		track(10, "Duo (Ft. A)", []string{"X"}, "Duo", 5),
		track(11, "Duo (Ft. B)", []string{"X"}, "Duo", 5),
		track(12, "Duo", []string{"X"}, "Duo", 5),
	})
	assert.Equal(t, [][]int32{{2, 1}, {8, 9}}, ids(d.Tracks), "the credited title is suggested first")
}
