package images

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCleanAlbumTitle(t *testing.T) {
	cases := map[string]string{
		// qualifiers that are removed
		"Pure American Metal (EP)":                  "Pure American Metal",
		"Pure American Metal [EP]":                  "Pure American Metal",
		"Pure American Metal - EP":                  "Pure American Metal",
		"Get Lucky - Single":                        "Get Lucky",
		"Discovery (Deluxe Edition)":                "Discovery",
		"Abbey Road (Remastered 2019)":              "Abbey Road",
		"Abbey Road (2019 Remaster)":                "Abbey Road",
		"Nevermind (30th Anniversary Super Deluxe)": "Nevermind",
		"Rumours (Expanded Edition) [Remastered]":   "Rumours",
		"Thriller (Special Edition)":                "Thriller",
		"Hybrid Theory (Bonus Track Version)":       "Hybrid Theory",
		"Album (Explicit)":                          "Album",
		"  Spaced Out (Deluxe)  ":                   "Spaced Out",
		// titles that must stay as they are
		"Discovery":         "Discovery",
		"Alive 2007 (Live)": "Alive 2007 (Live)",
		"Deep Cuts":         "Deep Cuts",
		"The EP":            "The EP",
		"(EP)":              "(EP)",
		"Singles":           "Singles",
		"Version 2.0":       "Version 2.0",
		// "Version" can name a different recording, so it is not an edition qualifier.
		"Red (Taylor's Version)":                      "Red (Taylor's Version)",
		"Unplugged (Live Version)":                    "Unplugged (Live Version)",
		"Album (Deluxe Version)":                      "Album",
		"Random Access Memories (10th Anniversary) x": "Random Access Memories (10th Anniversary) x",
	}
	for in, want := range cases {
		assert.Equal(t, want, cleanAlbumTitle(in), "cleanAlbumTitle(%q)", in)
	}
}

func TestPickAlbumCover(t *testing.T) {
	results := []DeezerAlbum{
		{Title: "Abbey Road (Remastered 2009)", CoverXL: "https://cdn-images.dzcdn.net/images/cover/remaster/1.jpg"},
		{Title: "Abbey Road (Super Deluxe Edition)", CoverXL: "https://cdn-images.dzcdn.net/images/cover/deluxe/1.jpg"},
	}
	// Only Deezer's title has an edition qualifier: matched in an artist search...
	assert.Equal(t, "https://cdn-images.dzcdn.net/images/cover/remaster/1.jpg", pickAlbumCover(results, "Abbey Road", true))
	// ...but not in a search by title alone, whose results can belong to any artist.
	assert.Equal(t, "", pickAlbumCover(results, "Abbey Road", false))

	// An exact title wins over an edition match, even when it comes later in the results.
	withExact := append(results, DeezerAlbum{Title: "Abbey Road", CoverXL: "https://cdn-images.dzcdn.net/images/cover/exact/1.jpg"})
	assert.Equal(t, "https://cdn-images.dzcdn.net/images/cover/exact/1.jpg", pickAlbumCover(withExact, "Abbey Road", true))
	assert.Equal(t, "https://cdn-images.dzcdn.net/images/cover/exact/1.jpg", pickAlbumCover(withExact, "Abbey Road", false))

	// Both sides have a qualifier.
	assert.Equal(t, "https://cdn-images.dzcdn.net/images/cover/remaster/1.jpg", pickAlbumCover(results, "Abbey Road (EP)", true))
}

func TestDeezerAlbumQuery(t *testing.T) {
	// Deezer returns no results without the space between the fields.
	assert.Equal(t, `artist:"Daft Punk" album:"Discovery"`, deezerAlbumQuery("Daft Punk", "Discovery"))
	// A double quote in a value would end the field early.
	assert.Equal(t, `artist:"Bob Marley" album:"Live!  Version"`, deezerAlbumQuery(`Bob Marley`, `Live! "Version"`))
}

func TestIsDeezerPlaceholder(t *testing.T) {
	assert.True(t, isDeezerPlaceholder(""))
	assert.True(t, isDeezerPlaceholder("https://cdn-images.dzcdn.net/images/artist//1000x1000-000000-80-0-0.jpg"))
	assert.True(t, isDeezerPlaceholder("https://cdn-images.dzcdn.net/images/cover//1000x1000-000000-80-0-0.jpg"))
	assert.False(t, isDeezerPlaceholder("https://cdn-images.dzcdn.net/images/artist/581693b4724a7fcfa754455101e13a44/1000x1000-000000-80-0-0.jpg"))
	assert.False(t, isDeezerPlaceholder("https://cdn-images.dzcdn.net/images/cover/2e018122cb56986277102d2041a592c8/1000x1000-000000-80-0-0.jpg"))
}

func TestFindAlbumCover(t *testing.T) {
	albums := []DeezerAlbum{
		{Title: "Pure American Metal", CoverXL: "https://cdn-images.dzcdn.net/images/cover//1000x1000.jpg"},
		{Title: "Pure American Metal (Deluxe)", CoverXL: "https://cdn-images.dzcdn.net/images/cover/abc/1000x1000.jpg"},
		{Title: "Discovery", CoverXL: "https://cdn-images.dzcdn.net/images/cover/def/1000x1000.jpg"},
	}

	// exact match, case-insensitive
	assert.Equal(t, "https://cdn-images.dzcdn.net/images/cover/def/1000x1000.jpg", findAlbumCover(albums, "discovery", false))
	// exact matching does not ignore edition qualifiers
	assert.Equal(t, "", findAlbumCover(albums, "Discovery (Deluxe)", false))
	// placeholder covers are skipped; with ignoreEdition the deluxe edition matches instead
	assert.Equal(t, "", findAlbumCover(albums, "Pure American Metal", false))
	assert.Equal(t, "https://cdn-images.dzcdn.net/images/cover/abc/1000x1000.jpg", findAlbumCover(albums, "Pure American Metal", true))
	// no match at all
	assert.Equal(t, "", findAlbumCover(albums, "Homework", true))
	assert.Equal(t, "", findAlbumCover(nil, "Homework", true))
}
