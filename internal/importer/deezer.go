package importer

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/gabehf/koito/internal/catalog"
	"github.com/gabehf/koito/internal/cfg"
	"github.com/gabehf/koito/internal/logger"
	mbz "github.com/gabehf/koito/internal/mbz"
	"github.com/xuri/excelize/v2"
)

const (
	// The sheet of Deezer's data export with the listening history.
	deezerHistorySheet = "10_listeningHistory"

	// Plays shorter than this are skipped: Deezer lists every track started, including the ones
	// skipped after a second or two. Last.fm and ListenBrainz don't count a track before 30 s
	// either. Plays of unknown length are kept.
	deezerMinListenSeconds = 30
)

// Deezer writes dates without a timezone, in UTC: in a real export, the daily routine (first and
// last play of weekdays) appears about an hour earlier in summer than in winter, as UTC times of a
// routine kept in a timezone with daylight saving time do.
var deezerDateLayouts = []string{"2006-01-02 15:04:05", "2006-01-02T15:04:05", "2006-01-02 15:04"}

// deezerColumns are the positions of the columns the importer reads, found by their header.
type deezerColumns struct {
	track, artist, album, date, listeningTime int // -1 when absent
}

func findDeezerColumns(header []string) (deezerColumns, error) {
	c := deezerColumns{track: -1, artist: -1, album: -1, date: -1, listeningTime: -1}
	for i, name := range header {
		switch strings.ToLower(strings.TrimSpace(name)) {
		case "song title":
			c.track = i
		case "artist", "artists":
			c.artist = i
		case "album title":
			c.album = i
		case "date":
			c.date = i
		case "listening time":
			c.listeningTime = i
		}
	}
	var missing []string
	if c.track == -1 {
		missing = append(missing, "Song Title")
	}
	if c.artist == -1 {
		missing = append(missing, "Artist")
	}
	if c.date == -1 {
		missing = append(missing, "Date")
	}
	if len(missing) > 0 {
		return c, fmt.Errorf("not a Deezer listening history: missing column(s) %s", strings.Join(missing, ", "))
	}
	return c, nil
}

// parseDeezerDate reads a date written by Deezer, or a real date cell from a workbook re-saved by a
// spreadsheet application, which comes as an Excel serial number.
func parseDeezerDate(value string) (time.Time, error) {
	value = strings.TrimSpace(value)
	for _, layout := range deezerDateLayouts {
		if t, err := time.ParseInLocation(layout, value, time.UTC); err == nil {
			return t, nil
		}
	}
	if serial, err := strconv.ParseFloat(value, 64); err == nil {
		return excelize.ExcelDateToTime(serial, false)
	}
	return time.Time{}, fmt.Errorf("unrecognized date %q", value)
}

// ImportDeezerFile imports the listens of a Deezer data export (.xlsx), from its
// "10_listeningHistory" sheet, or from the first sheet of a workbook with the same columns, such as
// the listening history copied on its own. Columns are found by their header: Song Title, Artist and
// Date are required, Album Title and Listening Time are used when present. No other sheet, such as
// the export's personal data, is read.
func ImportDeezerFile(ctx context.Context, store importStore, mbzc mbz.MusicBrainzCaller, filename string) error {
	l := logger.FromContext(ctx)
	l.Info().Msgf("Beginning Deezer import on file: %s", filename)

	f, err := excelize.OpenFile(path.Join(cfg.ConfigDir(), "import", filename))
	if err != nil {
		return fmt.Errorf("ImportDeezerFile: open: %w", err)
	}
	defer f.Close()

	sheet := deezerHistorySheet
	if index, err := f.GetSheetIndex(sheet); err != nil || index == -1 {
		sheet = f.GetSheetName(0)
	}
	rows, err := f.Rows(sheet)
	if err != nil {
		return fmt.Errorf("ImportDeezerFile: read sheet %q: %w", sheet, err)
	}
	defer rows.Close()

	if !rows.Next() {
		return errors.New("ImportDeezerFile: the file is empty")
	}
	header, err := rows.Columns()
	if err != nil {
		return fmt.Errorf("ImportDeezerFile: read header: %w", err)
	}
	cols, err := findDeezerColumns(header)
	if err != nil {
		return fmt.Errorf("ImportDeezerFile: sheet %q: %w", sheet, err)
	}

	var throttle = func() {}
	if ms := cfg.ThrottleImportMs(); ms > 0 {
		throttle = func() { time.Sleep(time.Duration(ms) * time.Millisecond) }
	}

	imported, skippedShort, invalid := 0, 0, 0
	for line := 2; rows.Next(); line++ {
		// Raw values: real date cells come as serial numbers rather than in a display format.
		row, err := rows.Columns(excelize.Options{RawCellValue: true})
		if err != nil {
			return fmt.Errorf("ImportDeezerFile: read row %d: %w", line, err)
		}
		get := func(i int) string {
			if i < 0 || i >= len(row) {
				return ""
			}
			return strings.TrimSpace(row[i])
		}

		track, artist := get(cols.track), get(cols.artist)
		if track == "" || artist == "" {
			continue // empty or non-track row
		}
		ts, err := parseDeezerDate(get(cols.date))
		if err != nil {
			l.Debug().Msgf("ImportDeezerFile: skipping row %d: %v", line, err)
			invalid++
			continue
		}
		if seconds, err := strconv.Atoi(get(cols.listeningTime)); err == nil && seconds >= 0 && seconds < deezerMinListenSeconds {
			skippedShort++
			continue
		}
		if !inImportTimeWindow(ts) {
			continue
		}

		err = catalog.SubmitListen(ctx, store, catalog.SubmitListenOpts{
			MbzCaller:    mbzc,
			Artist:       artist,
			TrackTitle:   track,
			ReleaseTitle: get(cols.album),
			// Listening Time is how long the track was played, not its length, so it isn't
			// passed as the duration; Koito gets track durations from MusicBrainz.
			Time:           ts,
			Client:         "deezer",
			UserID:         1,
			SkipCacheImage: !cfg.FetchImagesDuringImport(),
		})
		if err != nil {
			l.Err(err).Msgf("ImportDeezerFile: failed to import %q by %q", track, artist)
			continue
		}
		throttle()
		imported++
	}
	if err := rows.Error(); err != nil {
		return fmt.Errorf("ImportDeezerFile: read rows: %w", err)
	}

	l.Info().Msgf("Deezer import of %s: %d listens imported, %d plays under %d seconds skipped, %d rows with an unreadable date",
		filename, imported, skippedShort, deezerMinListenSeconds, invalid)
	return finishImport(ctx, filename, imported)
}
