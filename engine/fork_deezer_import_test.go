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
			{"Skipped", "Deezer Fork Artist", "ISRC2", "Fork Album", "1.2.3.4", "5", "android", "None", "2024-01-15 12:05:00"},
			{"Unknown Length", "Deezer Fork Artist", "ISRC3", "Fork Album", "1.2.3.4", "-1", "web", "None", "2024-01-15 12:10:00"},
			{"No Artist", "", "ISRC4", "Fork Album", "1.2.3.4", "200", "web", "None", "2024-01-15 12:15:00"},
			{"Bad Date", "Deezer Fork Artist", "ISRC5", "Fork Album", "1.2.3.4", "200", "web", "None", "yesterday"},
		},
	})
	engine.RunImporter(logger.Get(), store, &mbz.MbzErrorCaller{})

	// The long play and the play of unknown length; not the skip, nor the invalid rows.
	assert.EqualValues(t, 2, countAllListens(t, store))
	tracks, err := store.CountTracks(ctx, db.Timeframe{Period: db.PeriodAllTime})
	require.NoError(t, err)
	assert.EqualValues(t, 2, tracks)

	// The time played is not the track's length. (Tracks are looked up by artist, album and title:
	// the in-memory test database has a single connection, on which the top tracks query, which
	// runs a query per track, would wait forever.)
	artist, err := store.GetArtist(ctx, db.GetArtistOpts{Name: "Deezer Fork Artist"})
	require.NoError(t, err)
	album, err := store.GetAlbum(ctx, db.GetAlbumOpts{ArtistID: artist.ID, Title: "Fork Album"})
	require.NoError(t, err)
	track, err := store.GetTrack(ctx, db.GetTrackOpts{Title: "Long Play", ArtistIDs: []int32{artist.ID}, ReleaseID: album.ID})
	require.NoError(t, err)
	assert.Zero(t, track.Duration)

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
