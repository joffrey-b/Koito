package engine_test

// Tests of the Deezer import with spreadsheets written by the tests themselves. Fork tests live in
// their own files so that upstream changes to the other test files merge without conflicts.

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gabehf/koito/engine"
	"github.com/gabehf/koito/internal/cfg"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/mbz"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/xuri/excelize/v2"
)

var deezerExportHeader = []any{"Song Title", "Artist", "ISRC", "Album Title", "IP Address",
	"Listening Time", "Platform Name", "Platform Model", "Date"}

// writeXLSX writes the given sheets, in order, to the import directory.
func writeXLSX(t *testing.T, name string, sheets []string, rows map[string][][]any) string {
	t.Helper()
	f := excelize.NewFile()
	defer f.Close()
	for i, sheet := range sheets {
		if i == 0 {
			require.NoError(t, f.SetSheetName("Sheet1", sheet))
		} else {
			_, err := f.NewSheet(sheet)
			require.NoError(t, err)
		}
		for r, row := range rows[sheet] {
			cell, err := excelize.CoordinatesToCellName(1, r+1)
			require.NoError(t, err)
			require.NoError(t, f.SetSheetRow(sheet, cell, &row))
		}
	}
	dest := filepath.Join(cfg.ConfigDir(), "import", name)
	require.NoError(t, f.SaveAs(dest))
	return dest
}

func countAllListens(t *testing.T, store interface {
	CountListens(context.Context, db.Timeframe) (int64, error)
}) int64 {
	t.Helper()
	n, err := store.CountListens(context.Background(), db.Timeframe{Period: db.PeriodAllTime})
	require.NoError(t, err)
	return n
}

func TestDeezerImportExport(t *testing.T) {
	store := newTestDB()
	ctx := context.Background()
	at := time.Date(2024, 1, 15, 12, 0, 0, 0, time.UTC)

	writeXLSX(t, "deezer-data_123.xlsx", []string{"1_creationData", "10_listeningHistory"}, map[string][][]any{
		// The export's personal data comes first; it must not be read.
		"1_creationData": {{"User id", "Email address"}, {"1", "someone@example.com"}},
		"10_listeningHistory": {
			deezerExportHeader,
			{"Long Play", "Deezer Fork Artist", "ISRC1", "Fork Album", "1.2.3.4", "200", "android", "None", "2024-01-15 12:00:00"},
			{"Long Play", "Deezer Fork Artist", "ISRC1", "Fork Album", "1.2.3.4", "201", "android", "None", "2024-01-16 12:00:00"},
			{"Long Play", "Deezer Fork Artist", "ISRC1", "Fork Album", "1.2.3.4", "120", "android", "None", "2024-01-17 12:00:00"},
			{"Long Play", "Deezer Fork Artist", "ISRC1", "Fork Album", "1.2.3.4", "600", "android", "None", "2024-01-18 12:00:00"},
			{"Long Play", "Deezer Fork Artist", "ISRC1", "Fork Album", "1.2.3.4", "10", "android", "None", "2024-01-19 12:00:00"},
			{"Decimal", "Deezer Fork Artist", "ISRC6", "Fork Album", "1.2.3.4", "45.0", "android", "None", "2024-01-15 13:00:00"},
			{"Decimal Skip", "Deezer Fork Artist", "ISRC7", "Fork Album", "1.2.3.4", "5.0", "android", "None", "2024-01-15 13:05:00"},
			{"Skipped", "Deezer Fork Artist", "ISRC2", "Fork Album", "1.2.3.4", "5", "android", "None", "2024-01-15 12:05:00"},
			{"Unknown Length", "Deezer Fork Artist", "ISRC3", "Fork Album", "1.2.3.4", "-1", "web", "None", "2024-01-15 12:10:00"},
			{"No Artist", "", "ISRC4", "Fork Album", "1.2.3.4", "200", "web", "None", "2024-01-15 12:15:00"},
			{"Bad Date", "Deezer Fork Artist", "ISRC5", "Fork Album", "1.2.3.4", "200", "web", "None", "yesterday"},
		},
	})
	engine.RunImporter(logger.Get(), store, &mbz.MbzErrorCaller{})

	// Long Play four times (its 10-second skip is left out), Decimal (45.0 s) and Unknown Length;
	// not the skips, nor the invalid rows.
	assert.EqualValues(t, 6, countAllListens(t, store))
	tracks, err := store.CountTracks(ctx, db.Timeframe{Period: db.PeriodAllTime})
	require.NoError(t, err)
	assert.EqualValues(t, 3, tracks)

	// Deezer is disabled in tests (and these ISRCs aren't real), so a track's length is estimated
	// from its plays: the length most plays end at, not a stopped play nor a repeat; unknown when no
	// play has a length. (Tracks are looked up by artist, album and title: the in-memory test
	// database has a single connection, on which the top tracks query, which runs a query per track,
	// would wait forever.)
	artist, err := store.GetArtist(ctx, db.GetArtistOpts{Name: "Deezer Fork Artist"})
	require.NoError(t, err)
	album, err := store.GetAlbum(ctx, db.GetAlbumOpts{ArtistID: artist.ID, Title: "Fork Album"})
	require.NoError(t, err)
	length := func(title string) int32 {
		track, err := store.GetTrack(ctx, db.GetTrackOpts{Title: title, ArtistIDs: []int32{artist.ID}, ReleaseID: album.ID})
		require.NoError(t, err, title)
		return track.Duration
	}
	assert.EqualValues(t, 200, length("Long Play"))
	assert.EqualValues(t, 45, length("Decimal"))
	assert.Zero(t, length("Unknown Length"))

	// Deezer's dates are UTC.
	n, err := store.CountListens(ctx, db.Timeframe{FromUnix: at.Unix(), ToUnix: at.Unix()})
	require.NoError(t, err)
	assert.EqualValues(t, 1, n)

	// The file is moved out of the import directory once imported.
	_, err = os.Stat(filepath.Join(cfg.ConfigDir(), "import_complete", "deezer-data_123.xlsx"))
	assert.NoError(t, err)
}

func TestDeezerImportListeningHistoryOnly(t *testing.T) {
	store := newTestDB()
	// The listening history copied on its own: no Listening Time column, so nothing is skipped, and
	// the columns in another order.
	writeXLSX(t, "deezer_listen_history.xlsx", []string{"Sheet1"}, map[string][][]any{
		"Sheet1": {
			{"Date", "Artist", "Song Title", "Album Title"},
			{"2024-02-01 08:00:00", "Deezer Fork Artist B", "First", "Album B"},
			{"2024-02-01 08:03:00", "Deezer Fork Artist B", "Second", ""},
		},
	})
	engine.RunImporter(logger.Get(), store, &mbz.MbzErrorCaller{})
	assert.EqualValues(t, 2, countAllListens(t, store))
}

func TestDeezerImportDateCells(t *testing.T) {
	store := newTestDB()
	// A workbook re-saved by a spreadsheet application stores dates as date cells.
	at := time.Date(2024, 3, 2, 18, 30, 0, 0, time.UTC)
	writeXLSX(t, "deezer_dates.xlsx", []string{"Sheet1"}, map[string][][]any{
		"Sheet1": {
			{"Song Title", "Artist", "Album Title", "Date"},
			{"Dated", "Deezer Fork Artist C", "Album C", at},
		},
	})
	engine.RunImporter(logger.Get(), store, &mbz.MbzErrorCaller{})
	n, err := store.CountListens(context.Background(), db.Timeframe{FromUnix: at.Unix(), ToUnix: at.Unix()})
	require.NoError(t, err)
	assert.EqualValues(t, 1, n)
}

func TestDeezerImportNotAHistory(t *testing.T) {
	store := newTestDB()
	dest := writeXLSX(t, "deezer_favourites.xlsx", []string{"Sheet1"}, map[string][][]any{
		"Sheet1": {{"Artist", "Link"}, {"Someone", "www.deezer.com/artist/1"}},
	})
	// A failed import stays in the import directory; remove it so later tests don't retry it.
	t.Cleanup(func() { os.Remove(dest) })

	engine.RunImporter(logger.Get(), store, &mbz.MbzErrorCaller{})
	assert.Zero(t, countAllListens(t, store))
	_, err := os.Stat(dest)
	assert.NoError(t, err, "a file that isn't a listening history is left where it is")
}

func TestDeezerImportUnreadableDates(t *testing.T) {
	store := newTestDB()
	dest := writeXLSX(t, "deezer_bad_dates.xlsx", []string{"Sheet1"}, map[string][][]any{
		"Sheet1": {
			{"Song Title", "Artist", "Date"},
			{"A", "Deezer Fork Artist D", "15/01/2024 12:00"},
			{"B", "Deezer Fork Artist D", "someday"},
		},
	})
	t.Cleanup(func() { os.Remove(dest) })

	engine.RunImporter(logger.Get(), store, &mbz.MbzErrorCaller{})
	assert.Zero(t, countAllListens(t, store))
	_, err := os.Stat(dest)
	assert.NoError(t, err, "a file whose dates can't be read stays in the import folder")
}

func TestDeezerImportNameMentioningKoito(t *testing.T) {
	store := newTestDB()
	// "koito" in the name must not send a Deezer export to the Koito importer.
	writeXLSX(t, "koito-deezer.xlsx", []string{"Sheet1"}, map[string][][]any{
		"Sheet1": {{"Song Title", "Artist", "Date"}, {"A", "Deezer Fork Artist E", "2024-04-01 10:00:00"}},
	})
	engine.RunImporter(logger.Get(), store, &mbz.MbzErrorCaller{})
	assert.EqualValues(t, 1, countAllListens(t, store))
}

func TestDeezerImportDate1904(t *testing.T) {
	store := newTestDB()
	at := time.Date(2024, 3, 2, 18, 30, 0, 0, time.UTC)
	f := excelize.NewFile()
	defer f.Close()
	on := true
	require.NoError(t, f.SetWorkbookProps(&excelize.WorkbookPropsOptions{Date1904: &on}))
	row := []any{"Song Title", "Artist", "Date"}
	require.NoError(t, f.SetSheetRow("Sheet1", "A1", &row))
	row = []any{"Dated 1904", "Deezer Fork Artist F", at}
	require.NoError(t, f.SetSheetRow("Sheet1", "A2", &row))
	require.NoError(t, f.SaveAs(filepath.Join(cfg.ConfigDir(), "import", "deezer_1904.xlsx")))

	engine.RunImporter(logger.Get(), store, &mbz.MbzErrorCaller{})
	n, err := store.CountListens(context.Background(), db.Timeframe{FromUnix: at.Unix(), ToUnix: at.Unix()})
	require.NoError(t, err)
	assert.EqualValues(t, 1, n)
}
