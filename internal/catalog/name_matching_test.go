package catalog_test

// Tests of how listens find their artist, album and track when names change: capitals,
// MusicBrainz spellings, merges and featured artists.

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/gabehf/koito/internal/catalog"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/db/sqlite"
	"github.com/gabehf/koito/internal/mbz"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var nextListenTime = time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)

// submitTestListen submits a listen like a scrobbler would; each call is a minute after the previous.
func submitTestListen(t *testing.T, store *sqlite.Sqlite, mbzc mbz.MusicBrainzCaller, opts catalog.SubmitListenOpts) {
	t.Helper()
	nextListenTime = nextListenTime.Add(time.Minute)
	if opts.MbzCaller == nil {
		opts.MbzCaller = mbzc
	}
	if opts.Artist == "" && len(opts.ArtistNames) > 0 {
		opts.Artist = opts.ArtistNames[0]
	}
	opts.Time = nextListenTime
	opts.UserID = 1
	require.NoError(t, catalog.SubmitListen(context.Background(), store, opts))
}

func countRows(t *testing.T, store *sqlite.Sqlite, query string, args ...any) int {
	t.Helper()
	n, err := store.Count(query, args...)
	require.NoError(t, err)
	return n
}

// trackIDByName returns the ID of the track with this name.
func trackIDByName(t *testing.T, store *sqlite.Sqlite, alias string) int32 {
	t.Helper()
	return int32(countRows(t, store, `SELECT track_id FROM track_aliases WHERE alias = ?`, alias))
}

func TestNameMatching_NamesIgnoreCase(t *testing.T) {
	store := newTestDB()
	mbzc := &mbz.MbzMockCaller{}
	submitTestListen(t, store, mbzc, catalog.SubmitListenOpts{ArtistNames: []string{"Rise To Fall"}, ReleaseTitle: "Into Zero", TrackTitle: "The Empress"})
	submitTestListen(t, store, mbzc, catalog.SubmitListenOpts{ArtistNames: []string{"Rise to Fall"}, ReleaseTitle: "into zero", TrackTitle: "THE EMPRESS"})

	assert.Equal(t, 1, countRows(t, store, `SELECT COUNT(*) FROM artists`))
	assert.Equal(t, 1, countRows(t, store, `SELECT COUNT(*) FROM releases`))
	assert.Equal(t, 1, countRows(t, store, `SELECT COUNT(*) FROM tracks`))
	assert.Equal(t, 2, countRows(t, store, `SELECT COUNT(*) FROM listens`))
	assert.Equal(t, 1, countRows(t, store, `SELECT COUNT(*) FROM artists_with_name WHERE name = 'Rise To Fall'`), "the first spelling stays")
}

func TestNameMatching_MusicBrainzSpellsTheArtistDifferently(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct{ name, mbName string }{
		{"by case", "Rise to Fall"},
		{"beyond case", "Of Mice & Men"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := newTestDB()
			id := uuid.New()
			mbzc := &mbz.MbzMockCaller{Artists: map[uuid.UUID]*mbz.MusicBrainzArtist{id: {Name: tc.mbName}}}
			tagName := "Rise To Fall"
			if tc.mbName == "Of Mice & Men" {
				tagName = "Of Mice And Men"
			}
			// Listened to before the library had MusicBrainz IDs, then with one.
			submitTestListen(t, store, mbzc, catalog.SubmitListenOpts{ArtistNames: []string{tagName}, ReleaseTitle: "Album", TrackTitle: "Song"})
			submitTestListen(t, store, mbzc, catalog.SubmitListenOpts{ArtistNames: []string{tagName}, ArtistMbzIDs: []uuid.UUID{id}, ReleaseTitle: "Album", TrackTitle: "Song"})

			assert.Equal(t, 1, countRows(t, store, `SELECT COUNT(*) FROM artists`), "no second artist")
			assert.Equal(t, 1, countRows(t, store, `SELECT COUNT(*) FROM tracks`))
			artist, err := store.GetArtist(ctx, db.GetArtistOpts{MusicBrainzID: id})
			require.NoError(t, err, "the existing artist gets the MusicBrainz ID")
			assert.Equal(t, tagName, artist.Name)
		})
	}
}

func TestNameMatching_NewArtistKeepsTheTagsSpelling(t *testing.T) {
	store := newTestDB()
	id := uuid.New()
	mbzc := &mbz.MbzMockCaller{Artists: map[uuid.UUID]*mbz.MusicBrainzArtist{id: {Name: "Rise to Fall"}}}
	submitTestListen(t, store, mbzc, catalog.SubmitListenOpts{ArtistNames: []string{"Rise To Fall"}, ArtistMbzIDs: []uuid.UUID{id}, ReleaseTitle: "Into Zero", TrackTitle: "The Empress"})

	artist, err := store.GetArtist(context.Background(), db.GetArtistOpts{MusicBrainzID: id})
	require.NoError(t, err)
	assert.Equal(t, "Rise To Fall", artist.Name)
}

func TestNameMatching_MergesKeepTheMergedNames(t *testing.T) {
	ctx := context.Background()
	store := newTestDB()
	mbzc := &mbz.MbzMockCaller{}
	submitTestListen(t, store, mbzc, catalog.SubmitListenOpts{ArtistNames: []string{"Artist One"}, ReleaseTitle: "First Album", TrackTitle: "Old Title"})
	submitTestListen(t, store, mbzc, catalog.SubmitListenOpts{ArtistNames: []string{"Artist One"}, ReleaseTitle: "First Album", TrackTitle: "New Title"})
	submitTestListen(t, store, mbzc, catalog.SubmitListenOpts{ArtistNames: []string{"Artist One"}, ReleaseTitle: "Old Album Name", TrackTitle: "Other Song"})
	submitTestListen(t, store, mbzc, catalog.SubmitListenOpts{ArtistNames: []string{"Artist 1"}, ReleaseTitle: "Third Album", TrackTitle: "Third Song"})

	// Track.
	require.NoError(t, store.MergeTracks(ctx, trackIDByName(t, store, "Old Title"), trackIDByName(t, store, "New Title")))
	submitTestListen(t, store, mbzc, catalog.SubmitListenOpts{ArtistNames: []string{"Artist One"}, ReleaseTitle: "First Album", TrackTitle: "Old Title"})
	assert.Equal(t, 0, countRows(t, store, `SELECT COUNT(*) FROM tracks_with_title WHERE title = 'Old Title'`), "no track brought back under the old name")
	assert.Equal(t, 3, countRows(t, store, `SELECT COUNT(*) FROM listens WHERE track_id = ?`, trackIDByName(t, store, "New Title")))

	// Album.
	artist, err := store.GetArtist(ctx, db.GetArtistOpts{Name: "Artist One"})
	require.NoError(t, err)
	oldAlbum, err := store.GetAlbum(ctx, db.GetAlbumOpts{ArtistID: artist.ID, Title: "Old Album Name"})
	require.NoError(t, err)
	firstAlbum, err := store.GetAlbum(ctx, db.GetAlbumOpts{ArtistID: artist.ID, Title: "First Album"})
	require.NoError(t, err)
	require.NoError(t, store.MergeAlbums(ctx, oldAlbum.ID, firstAlbum.ID, false))
	releases := countRows(t, store, `SELECT COUNT(*) FROM releases`)
	submitTestListen(t, store, mbzc, catalog.SubmitListenOpts{ArtistNames: []string{"Artist One"}, ReleaseTitle: "Old Album Name", TrackTitle: "Other Song"})
	assert.Equal(t, releases, countRows(t, store, `SELECT COUNT(*) FROM releases`), "no album brought back under the old name")

	// Artist.
	other, err := store.GetArtist(ctx, db.GetArtistOpts{Name: "Artist 1"})
	require.NoError(t, err)
	require.NoError(t, store.MergeArtists(ctx, other.ID, artist.ID, false))
	submitTestListen(t, store, mbzc, catalog.SubmitListenOpts{ArtistNames: []string{"Artist 1"}, ReleaseTitle: "Third Album", TrackTitle: "Third Song"})
	assert.Equal(t, 1, countRows(t, store, `SELECT COUNT(*) FROM artists`), "no artist brought back under the old name")
}

func TestNameMatching_FeaturedArtistAddedToTheTitle(t *testing.T) {
	store := newTestDB()
	mbzc := &mbz.MbzMockCaller{}
	// Before a re-tag: the featured artist credited as an artist. After: in the title.
	submitTestListen(t, store, mbzc, catalog.SubmitListenOpts{ArtistNames: []string{"Deadlands", "The Pretty Wild"}, ReleaseTitle: "SEVEN.", TrackTitle: "Kundalini"})
	submitTestListen(t, store, mbzc, catalog.SubmitListenOpts{ArtistNames: []string{"Deadlands"}, ReleaseTitle: "SEVEN.", TrackTitle: "Kundalini (Ft. The Pretty Wild)"})
	// And the old way again, such as from an import.
	submitTestListen(t, store, mbzc, catalog.SubmitListenOpts{ArtistNames: []string{"Deadlands", "The Pretty Wild"}, ReleaseTitle: "SEVEN.", TrackTitle: "Kundalini"})

	assert.Equal(t, 1, countRows(t, store, `SELECT COUNT(*) FROM tracks`))
	assert.Equal(t, 3, countRows(t, store, `SELECT COUNT(*) FROM listens`))
	assert.Equal(t, 1, countRows(t, store, `SELECT COUNT(*) FROM tracks_with_title WHERE title = 'Kundalini (Ft. The Pretty Wild)'`), "the newer, complete name is shown")
	assert.Equal(t, 1, countRows(t, store, `SELECT COUNT(*) FROM track_aliases WHERE alias = 'Kundalini' AND is_primary = 0`), "the old name is kept")
}

func TestNameMatching_FeaturedArtistRemovedFromTheTitle(t *testing.T) {
	store := newTestDB()
	mbzc := &mbz.MbzMockCaller{}
	submitTestListen(t, store, mbzc, catalog.SubmitListenOpts{ArtistNames: []string{"Deadlands"}, ReleaseTitle: "SEVEN.", TrackTitle: "Kundalini (Ft. The Pretty Wild)"})
	submitTestListen(t, store, mbzc, catalog.SubmitListenOpts{ArtistNames: []string{"Deadlands", "The Pretty Wild"}, ReleaseTitle: "SEVEN.", TrackTitle: "Kundalini"})

	assert.Equal(t, 1, countRows(t, store, `SELECT COUNT(*) FROM tracks`))
	assert.Equal(t, 1, countRows(t, store, `SELECT COUNT(*) FROM tracks_with_title WHERE title = 'Kundalini (Ft. The Pretty Wild)'`), "the complete name stays")
}

func TestNameMatching_DifferentFeaturedArtistsAreDifferentVersions(t *testing.T) {
	store := newTestDB()
	mbzc := &mbz.MbzMockCaller{}
	submitTestListen(t, store, mbzc, catalog.SubmitListenOpts{ArtistNames: []string{"Simple Plan"}, ReleaseTitle: "Get Your Heart On!", TrackTitle: "Jet Lag (Ft. Marie-Mai)"})
	submitTestListen(t, store, mbzc, catalog.SubmitListenOpts{ArtistNames: []string{"Simple Plan"}, ReleaseTitle: "Get Your Heart On!", TrackTitle: "Jet Lag (Ft. Natasha Bedingfield)"})
	assert.Equal(t, 2, countRows(t, store, `SELECT COUNT(*) FROM tracks`))

	// Without a credit, either version could be meant: neither is chosen.
	submitTestListen(t, store, mbzc, catalog.SubmitListenOpts{ArtistNames: []string{"Simple Plan"}, ReleaseTitle: "Get Your Heart On!", TrackTitle: "Jet Lag"})
	assert.Equal(t, 3, countRows(t, store, `SELECT COUNT(*) FROM tracks`))
}

func TestNameMatching_OtherRecordingsStayApart(t *testing.T) {
	store := newTestDB()
	first, second := uuid.New(), uuid.New()
	mbzc := &mbz.MbzMockCaller{Tracks: map[uuid.UUID]*mbz.MusicBrainzTrack{}}
	submitTestListen(t, store, mbzc, catalog.SubmitListenOpts{ArtistNames: []string{"Deadlands"}, ReleaseTitle: "SEVEN.", TrackTitle: "Kundalini", RecordingMbzID: first})
	submitTestListen(t, store, mbzc, catalog.SubmitListenOpts{ArtistNames: []string{"Deadlands"}, ReleaseTitle: "SEVEN.", TrackTitle: "Kundalini (Ft. The Pretty Wild)", RecordingMbzID: second})
	assert.Equal(t, 2, countRows(t, store, `SELECT COUNT(*) FROM tracks`), "two MusicBrainz recordings are two tracks")
}

func TestNameMatching_EditionsStaySeparate(t *testing.T) {
	ctx := context.Background()
	store := newTestDB()
	mbzc := &mbz.MbzMockCaller{}
	submitTestListen(t, store, mbzc, catalog.SubmitListenOpts{ArtistNames: []string{"Imminence"}, ReleaseTitle: "Heaven In Hiding", TrackTitle: "Temptation"})
	artist, err := store.GetArtist(ctx, db.GetArtistOpts{Name: "Imminence"})
	require.NoError(t, err)
	album, err := store.GetAlbum(ctx, db.GetAlbumOpts{ArtistID: artist.ID, Title: "Heaven In Hiding"})
	require.NoError(t, err)
	// MusicBrainz gives an album the titles of all its editions.
	require.NoError(t, store.SaveAlbumAliases(ctx, album.ID, []string{"Heaven In Hiding (Deluxe Edition)"}, "MusicBrainz"))

	submitTestListen(t, store, mbzc, catalog.SubmitListenOpts{ArtistNames: []string{"Imminence"}, ReleaseTitle: "Heaven In Hiding (Deluxe Edition)", TrackTitle: "Temptation"})
	assert.Equal(t, 2, countRows(t, store, `SELECT COUNT(*) FROM releases`), "the deluxe edition is an album of its own")
}

func TestNameMatching_TrackLookupStaysStrict(t *testing.T) {
	// The Koito import looks tracks up directly, to rebuild an export as it was: the featured
	// artist rule doesn't apply there.
	ctx := context.Background()
	store := newTestDB()
	mbzc := &mbz.MbzMockCaller{}
	submitTestListen(t, store, mbzc, catalog.SubmitListenOpts{ArtistNames: []string{"Deadlands"}, ReleaseTitle: "SEVEN.", TrackTitle: "Kundalini"})
	artist, err := store.GetArtist(ctx, db.GetArtistOpts{Name: "Deadlands"})
	require.NoError(t, err)
	album, err := store.GetAlbum(ctx, db.GetAlbumOpts{ArtistID: artist.ID, Title: "SEVEN."})
	require.NoError(t, err)

	_, err = store.GetTrack(ctx, db.GetTrackOpts{Title: "Kundalini (Ft. The Pretty Wild)", ReleaseID: album.ID, ArtistIDs: []int32{artist.ID}})
	assert.True(t, errors.Is(err, db.ErrNotFound))
	_, err = store.GetTrack(ctx, db.GetTrackOpts{Title: "kundalini", ReleaseID: album.ID, ArtistIDs: []int32{artist.ID}})
	assert.NoError(t, err, "capitals aside, it is the same name")
}

func TestNameMatching_SameCreditSpelledDifferently(t *testing.T) {
	store := newTestDB()
	mbzc := &mbz.MbzMockCaller{}
	submitTestListen(t, store, mbzc, catalog.SubmitListenOpts{ArtistNames: []string{"Balance Breach"}, ReleaseTitle: "Save Our Souls", TrackTitle: "Strangers In Crime (feat. Hand Of Juno)"})
	submitTestListen(t, store, mbzc, catalog.SubmitListenOpts{ArtistNames: []string{"Balance Breach"}, ReleaseTitle: "Save Our Souls", TrackTitle: "Strangers In Crime (Ft. Hand Of Juno)"})
	assert.Equal(t, 1, countRows(t, store, `SELECT COUNT(*) FROM tracks`))
}

func TestNameMatching_TitleWithStraySpaces(t *testing.T) {
	store := newTestDB()
	mbzc := &mbz.MbzMockCaller{}
	submitTestListen(t, store, mbzc, catalog.SubmitListenOpts{ArtistNames: []string{"Deadlands", "The Pretty Wild"}, ReleaseTitle: "SEVEN.", TrackTitle: "Kundalini"})
	submitTestListen(t, store, mbzc, catalog.SubmitListenOpts{ArtistNames: []string{"Deadlands"}, ReleaseTitle: "SEVEN.", TrackTitle: "Kundalini (Ft. The Pretty Wild) "})
	assert.Equal(t, 1, countRows(t, store, `SELECT COUNT(*) FROM tracks`))
	assert.Equal(t, 2, countRows(t, store, `SELECT COUNT(*) FROM listens`), "the listen is saved")
	assert.Equal(t, 1, countRows(t, store, `SELECT COUNT(*) FROM tracks_with_title WHERE title = 'Kundalini (Ft. The Pretty Wild)'`))
}

func TestNameMatching_DifferentFeaturedArtistsAmongTheArtists(t *testing.T) {
	store := newTestDB()
	mbzc := &mbz.MbzMockCaller{}
	album := "Get Your Heart On!"
	// The English version, with the featured artist credited as an artist, then the French one.
	submitTestListen(t, store, mbzc, catalog.SubmitListenOpts{ArtistNames: []string{"Simple Plan", "Natasha Bedingfield"}, ReleaseTitle: album, TrackTitle: "Jet Lag"})
	submitTestListen(t, store, mbzc, catalog.SubmitListenOpts{ArtistNames: []string{"Simple Plan", "Marie-Mai"}, ReleaseTitle: album, TrackTitle: "Jet Lag"})
	assert.Equal(t, 2, countRows(t, store, `SELECT COUNT(*) FROM tracks`))

	// Each credited title goes to its own version.
	submitTestListen(t, store, mbzc, catalog.SubmitListenOpts{ArtistNames: []string{"Simple Plan"}, ReleaseTitle: album, TrackTitle: "Jet Lag (Ft. Natasha Bedingfield)"})
	submitTestListen(t, store, mbzc, catalog.SubmitListenOpts{ArtistNames: []string{"Simple Plan"}, ReleaseTitle: album, TrackTitle: "Jet Lag (Ft. Marie-Mai)"})
	assert.Equal(t, 2, countRows(t, store, `SELECT COUNT(*) FROM tracks`))
	assert.Equal(t, 2, countRows(t, store, `SELECT COUNT(*) FROM listens WHERE track_id = ?`, trackIDByName(t, store, "Jet Lag (Ft. Natasha Bedingfield)")))
	assert.Equal(t, 2, countRows(t, store, `SELECT COUNT(*) FROM listens WHERE track_id = ?`, trackIDByName(t, store, "Jet Lag (Ft. Marie-Mai)")))
}

func TestNameMatching_ListenArtistsAddedToTheTrack(t *testing.T) {
	store := newTestDB()
	mbzc := &mbz.MbzMockCaller{}
	submitTestListen(t, store, mbzc, catalog.SubmitListenOpts{ArtistNames: []string{"Deadlands"}, ReleaseTitle: "SEVEN.", TrackTitle: "Kundalini (Ft. The Pretty Wild)"})
	submitTestListen(t, store, mbzc, catalog.SubmitListenOpts{ArtistNames: []string{"Deadlands", "The Pretty Wild"}, ReleaseTitle: "SEVEN.", TrackTitle: "Kundalini"})
	assert.Equal(t, 1, countRows(t, store, `SELECT COUNT(*) FROM tracks`))
	assert.Equal(t, 2, countRows(t, store, `SELECT COUNT(*) FROM artist_tracks WHERE track_id = ?`, trackIDByName(t, store, "Kundalini (Ft. The Pretty Wild)")),
		"The Pretty Wild is credited on the track, not only on the album")
}

func TestNameMatching_ExactArtistNameFirst(t *testing.T) {
	// Two bands whose names differ only by case: once both exist, each keeps its listens.
	ctx := context.Background()
	store := newTestDB()
	mbzc := &mbz.MbzMockCaller{}
	submitTestListen(t, store, mbzc, catalog.SubmitListenOpts{ArtistNames: []string{"Him"}, ReleaseTitle: "Japan", TrackTitle: "Song"})
	him, err := store.GetArtist(ctx, db.GetArtistOpts{Name: "Him"})
	require.NoError(t, err)
	upper, err := store.SaveArtist(ctx, db.SaveArtistOpts{Name: "HIM"})
	require.NoError(t, err)

	got, err := store.GetArtist(ctx, db.GetArtistOpts{Name: "HIM"})
	require.NoError(t, err)
	assert.Equal(t, upper.ID, got.ID)
	got, err = store.GetArtist(ctx, db.GetArtistOpts{Name: "Him"})
	require.NoError(t, err)
	assert.Equal(t, him.ID, got.ID)
}

// albumAndArtist returns the IDs of an album and its artist, after a listen created them.
func albumAndArtist(t *testing.T, store *sqlite.Sqlite, artistName, albumTitle string) (int32, int32) {
	t.Helper()
	ctx := context.Background()
	artist, err := store.GetArtist(ctx, db.GetArtistOpts{Name: artistName})
	require.NoError(t, err)
	album, err := store.GetAlbum(ctx, db.GetAlbumOpts{ArtistID: artist.ID, Title: albumTitle})
	require.NoError(t, err)
	return album.ID, artist.ID
}

func TestNameMatching_ExactCreditsPreferred(t *testing.T) {
	ctx := context.Background()
	store := newTestDB()
	mbzc := &mbz.MbzMockCaller{}
	album := "Get Your Heart On!"
	submitTestListen(t, store, mbzc, catalog.SubmitListenOpts{ArtistNames: []string{"Simple Plan"}, ReleaseTitle: album, TrackTitle: "Jet Lag"})
	albumID, artistID := albumAndArtist(t, store, "Simple Plan", album)
	// A solo version and a version with Marie-Mai on the same album.
	_, err := store.SaveTrack(ctx, db.SaveTrackOpts{Title: "Jet Lag (Ft. Marie-Mai)", AlbumID: albumID, ArtistIDs: []int32{artistID}})
	require.NoError(t, err)

	submitTestListen(t, store, mbzc, catalog.SubmitListenOpts{ArtistNames: []string{"Simple Plan", "Marie-Mai"}, ReleaseTitle: album, TrackTitle: "Jet Lag"})
	assert.Equal(t, 2, countRows(t, store, `SELECT COUNT(*) FROM tracks`))
	assert.Equal(t, 1, countRows(t, store, `SELECT COUNT(*) FROM listens WHERE track_id = ?`, trackIDByName(t, store, "Jet Lag (Ft. Marie-Mai)")), "the version naming Marie-Mai")
	assert.Equal(t, 1, countRows(t, store, `SELECT COUNT(*) FROM artist_tracks WHERE track_id = ?`, trackIDByName(t, store, "Jet Lag")), "the solo version gets no new artist")
}

func TestNameMatching_ArtistNotAddedWithoutCredit(t *testing.T) {
	store := newTestDB()
	mbzc := &mbz.MbzMockCaller{}
	submitTestListen(t, store, mbzc, catalog.SubmitListenOpts{ArtistNames: []string{"Simple Plan"}, ReleaseTitle: "Album", TrackTitle: "Jet Lag"})
	submitTestListen(t, store, mbzc, catalog.SubmitListenOpts{ArtistNames: []string{"Simple Plan", "Marie-Mai"}, ReleaseTitle: "Album", TrackTitle: "Jet Lag"})
	assert.Equal(t, 1, countRows(t, store, `SELECT COUNT(*) FROM tracks`))
	assert.Equal(t, 1, countRows(t, store, `SELECT COUNT(*) FROM artist_tracks WHERE track_id = ?`, trackIDByName(t, store, "Jet Lag")),
		"Marie-Mai, credited by no title, isn't added to the track")
}

func TestNameMatching_BareTitleNotKeptAsAName(t *testing.T) {
	ctx := context.Background()
	store := newTestDB()
	mbzc := &mbz.MbzMockCaller{}
	album := "Get Your Heart On!"
	submitTestListen(t, store, mbzc, catalog.SubmitListenOpts{ArtistNames: []string{"Simple Plan"}, ReleaseTitle: album, TrackTitle: "Jet Lag (Ft. Natasha Bedingfield)"})
	submitTestListen(t, store, mbzc, catalog.SubmitListenOpts{ArtistNames: []string{"Simple Plan"}, ReleaseTitle: album, TrackTitle: "Jet Lag"})
	assert.Equal(t, 1, countRows(t, store, `SELECT COUNT(*) FROM tracks`), "the only version")
	assert.Equal(t, 0, countRows(t, store, `SELECT COUNT(*) FROM track_aliases WHERE alias = 'Jet Lag'`), "the bare title isn't kept")

	// Once another version exists, a bare title could be either: neither is chosen.
	albumID, artistID := albumAndArtist(t, store, "Simple Plan", album)
	_, err := store.SaveTrack(ctx, db.SaveTrackOpts{Title: "Jet Lag (Ft. Marie-Mai)", AlbumID: albumID, ArtistIDs: []int32{artistID}})
	require.NoError(t, err)
	submitTestListen(t, store, mbzc, catalog.SubmitListenOpts{ArtistNames: []string{"Simple Plan"}, ReleaseTitle: album, TrackTitle: "Jet Lag"})
	assert.Equal(t, 3, countRows(t, store, `SELECT COUNT(*) FROM tracks`))
}

func TestNameMatching_ExactLookupsForTheKoitoImport(t *testing.T) {
	ctx := context.Background()
	store := newTestDB()
	mbzc := &mbz.MbzMockCaller{}
	submitTestListen(t, store, mbzc, catalog.SubmitListenOpts{ArtistNames: []string{"Him"}, ReleaseTitle: "Foo", TrackTitle: "Old Name"})
	submitTestListen(t, store, mbzc, catalog.SubmitListenOpts{ArtistNames: []string{"Him"}, ReleaseTitle: "Foo", TrackTitle: "New Name"})
	require.NoError(t, store.MergeTracks(ctx, trackIDByName(t, store, "Old Name"), trackIDByName(t, store, "New Name")))
	albumID, artistID := albumAndArtist(t, store, "Him", "Foo")

	_, err := store.GetArtist(ctx, db.GetArtistOpts{Name: "HIM", Exact: true})
	assert.True(t, errors.Is(err, db.ErrNotFound), "artist: case counts")
	_, err = store.GetAlbum(ctx, db.GetAlbumOpts{ArtistID: artistID, Title: "FOO", Exact: true})
	assert.True(t, errors.Is(err, db.ErrNotFound), "album: case counts")
	_, err = store.GetTrack(ctx, db.GetTrackOpts{Title: "new name", ReleaseID: albumID, ArtistIDs: []int32{artistID}, Exact: true})
	assert.True(t, errors.Is(err, db.ErrNotFound), "track: case counts")
	_, err = store.GetTrack(ctx, db.GetTrackOpts{Title: "Old Name", ReleaseID: albumID, ArtistIDs: []int32{artistID}, Exact: true})
	assert.True(t, errors.Is(err, db.ErrNotFound), "track: only the main name")
	_, err = store.GetTrack(ctx, db.GetTrackOpts{Title: "New Name", ReleaseID: albumID, ArtistIDs: []int32{artistID}, Exact: true})
	assert.NoError(t, err)
}

func TestNameMatching_MusicBrainzIDNotOverwritten(t *testing.T) {
	// Two bands whose names differ only by case, each with its MusicBrainz ID.
	ctx := context.Background()
	store := newTestDB()
	x, y := uuid.New(), uuid.New()
	mbzc := &mbz.MbzMockCaller{Artists: map[uuid.UUID]*mbz.MusicBrainzArtist{y: {Name: "Him"}}}
	_, err := store.SaveArtist(ctx, db.SaveArtistOpts{Name: "HIM", MusicBrainzID: x})
	require.NoError(t, err)

	submitTestListen(t, store, mbzc, catalog.SubmitListenOpts{ArtistNames: []string{"Him"}, ArtistMbidMappings: []catalog.ArtistMbidMap{{Artist: "Him", Mbid: y}}, ReleaseTitle: "Album", TrackTitle: "Song"})
	upper, err := store.GetArtist(ctx, db.GetArtistOpts{MusicBrainzID: x})
	require.NoError(t, err)
	assert.Equal(t, "HIM", upper.Name, "HIM keeps its MusicBrainz ID")
	other, err := store.GetArtist(ctx, db.GetArtistOpts{MusicBrainzID: y})
	require.NoError(t, err)
	assert.NotEqual(t, upper.ID, other.ID, "the other band is another artist")
}

func TestNameMatching_MergesKeepMusicBrainzIDs(t *testing.T) {
	ctx := context.Background()
	store := newTestDB()
	mbzc := &mbz.MbzMockCaller{}
	r := uuid.New()
	submitTestListen(t, store, mbzc, catalog.SubmitListenOpts{ArtistNames: []string{"Band"}, ReleaseTitle: "Album", TrackTitle: "Song"})
	submitTestListen(t, store, mbzc, catalog.SubmitListenOpts{ArtistNames: []string{"Band"}, ReleaseTitle: "Album (Old)", TrackTitle: "Song"})
	kept, _ := albumAndArtist(t, store, "Band", "Album")
	merged, _ := albumAndArtist(t, store, "Band", "Album (Old)")
	require.NoError(t, store.UpdateAlbum(ctx, db.UpdateAlbumOpts{ID: merged, MusicBrainzID: r}))

	require.NoError(t, store.MergeAlbums(ctx, merged, kept, false))
	got, err := store.GetAlbum(ctx, db.GetAlbumOpts{MusicBrainzID: r})
	require.NoError(t, err, "the merged album's MusicBrainz ID now finds the album kept")
	assert.Equal(t, kept, got.ID)
}

func TestNameMatching_AddedArtistCreditedOnTheAlbum(t *testing.T) {
	store := newTestDB()
	mbzc := &mbz.MbzMockCaller{}
	submitTestListen(t, store, mbzc, catalog.SubmitListenOpts{ArtistNames: []string{"Deadlands"}, ReleaseTitle: "SEVEN.", TrackTitle: "Kundalini (Ft. The Pretty Wild)"})
	submitTestListen(t, store, mbzc, catalog.SubmitListenOpts{ArtistNames: []string{"Deadlands", "The Pretty Wild"}, ReleaseTitle: "SEVEN.", TrackTitle: "Kundalini"})
	albumID, _ := albumAndArtist(t, store, "Deadlands", "SEVEN.")
	tpw, err := store.GetArtist(context.Background(), db.GetArtistOpts{Name: "The Pretty Wild"})
	require.NoError(t, err)
	assert.Equal(t, 1, countRows(t, store, `SELECT COUNT(*) FROM artist_releases WHERE artist_id = ? AND release_id = ?`, tpw.ID, albumID))
}
