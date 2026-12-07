package importer

import (
	"context"
	"errors"
	"fmt"
	"math"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gabehf/koito/internal/catalog"
	"github.com/gabehf/koito/internal/cfg"
	"github.com/gabehf/koito/internal/images"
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

	// The largest Excel date serial (9999-12-31); larger numbers are not dates.
	maxExcelDateSerial = 2958465

	// Plays within this many seconds of each other count as the same length when estimating a
	// track's length from its plays: Deezer's play times vary by a second or two for full plays.
	deezerLengthTolerance = 2

	// After this many failed Deezer lookups in a row, Deezer is taken as unreachable and the
	// remaining lengths are estimated from the plays.
	deezerMaxLookupFailures = 20
)

// isrcPattern is the form of an ISRC: country, registrant, year and designation.
var isrcPattern = regexp.MustCompile(`^[A-Z]{2}[A-Z0-9]{3}[0-9]{7}$`)

// Deezer writes dates without a timezone, in UTC: in a real export, the daily routine (first and
// last play of weekdays) appears about an hour earlier in summer than in winter, as UTC times of a
// routine kept in a timezone with daylight saving time do.
var deezerDateLayouts = []string{"2006-01-02 15:04:05", "2006-01-02T15:04:05", "2006-01-02 15:04"}

// deezerColumns are the positions of the columns the importer reads, found by their header.
type deezerColumns struct {
	track, artist, album, date, listeningTime, isrc int // -1 when absent
}

func findDeezerColumns(header []string) (deezerColumns, error) {
	c := deezerColumns{track: -1, artist: -1, album: -1, date: -1, listeningTime: -1, isrc: -1}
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
		case "isrc":
			c.isrc = i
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
// spreadsheet application, which comes as an Excel serial number (date1904: the workbook counts
// days from 1904, as older Mac spreadsheets do).
func parseDeezerDate(value string, date1904 bool) (time.Time, error) {
	value = strings.TrimSpace(value)
	for _, layout := range deezerDateLayouts {
		if t, err := time.ParseInLocation(layout, value, time.UTC); err == nil {
			return t, nil
		}
	}
	if serial, err := strconv.ParseFloat(value, 64); err == nil &&
		!math.IsNaN(serial) && serial >= 1 && serial <= maxExcelDateSerial {
		return excelize.ExcelDateToTime(serial, date1904)
	}
	return time.Time{}, fmt.Errorf("unrecognized date %q", value)
}

// parseListeningTime returns the seconds a play lasted, or -1 when unknown.
func parseListeningTime(value string) int {
	seconds, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	if err != nil || math.IsNaN(seconds) || seconds < 0 || seconds > math.MaxInt32 {
		return -1
	}
	return int(seconds)
}

type deezerPlay struct {
	track, artist, album string
	time                 time.Time
}

func (p deezerPlay) key() string {
	return strings.ToLower(p.artist + "\x00" + p.track + "\x00" + p.album)
}

// deezerTrack gathers what the export says about one track: how long each of its plays lasted,
// and its ISRCs.
type deezerTrack struct {
	plays []int          // seconds, plays of 30 s or more of known length
	isrcs map[string]int // number of plays with each ISRC
}

// estimateTrackLength estimates a track's length from how long its plays lasted: the length most
// plays end at, give or take deezerLengthTolerance seconds. The longest play is no measure:
// Deezer counts a track on repeat, or paused, as one long play, often two to four times the track.
// On a tie, as with two different plays, the shorter length wins: a repeat is at least twice as
// long, a stopped play shorter. Returns 0 without any play.
func estimateTrackLength(plays []int) int {
	best, bestCount := 0, 0
	for _, v := range plays {
		count := 0
		for _, w := range plays {
			if w >= v-deezerLengthTolerance && w <= v+deezerLengthTolerance {
				count++
			}
		}
		if count > bestCount || (count == bestCount && v < best) {
			best, bestCount = v, count
		}
	}
	return best
}

// deezerTrackLengths works out each track's length, in seconds: from Deezer, by ISRC, when it can be
// asked, which gives the exact length, and otherwise estimated from the track's plays. lookup asks
// Deezer; it is a parameter so that tests can do without the network. Returns the lengths by
// track key (0 when unknown), and how many came from Deezer.
//
// An estimate resting on a single play is that play's length, which may be a stopped play or a
// repeat. It is kept all the same: for the imported listen, it is the time actually listened,
// whereas an unknown length would count the listen as no time at all, with nothing to fill it in
// later (tracks from a Deezer export have no MusicBrainz ID).
func deezerTrackLengths(
	ctx context.Context,
	tracks map[string]*deezerTrack,
	lookup func(ctx context.Context, isrc string) (int, error),
) (map[string]int, int) {
	l := logger.FromContext(ctx)

	// The ISRC each track is looked up by: the one most of its plays have.
	isrcOf := make(map[string]string, len(tracks))
	distinct := map[string]bool{}
	for key, t := range tracks {
		isrc, n := "", 0
		for code, count := range t.isrcs {
			if count > n || (count == n && code < isrc) {
				isrc, n = code, count
			}
		}
		if isrc != "" {
			isrcOf[key] = isrc
			distinct[isrc] = true
		}
	}
	if len(distinct) > 0 {
		l.Info().Msgf("ImportDeezerFile: looking up the length of %d tracks on Deezer (about 5 per second)", len(distinct))
	}

	lengths := make(map[string]int, len(tracks))
	byISRC := map[string]int{} // Deezer's answers, as tracks can share an ISRC
	useDeezer, failures, fromDeezer, asked := true, 0, 0, 0

	for key, t := range tracks {
		if isrc := isrcOf[key]; isrc != "" && useDeezer {
			length, known := byISRC[isrc]
			if !known {
				var err error
				length, err = lookup(ctx, isrc)
				asked++
				switch {
				case err == nil:
					failures = 0
					byISRC[isrc] = length
				case errors.Is(err, images.ErrTrackNotFound):
					failures = 0
					byISRC[isrc] = 0
				case errors.Is(err, images.ErrDeezerDisabled):
					l.Info().Msg("ImportDeezerFile: Deezer is disabled; track lengths are estimated from the plays")
					useDeezer = false
				default:
					// Not remembered: another track with this ISRC asks again.
					failures++
					if failures >= deezerMaxLookupFailures {
						l.Warn().Err(err).Msg("ImportDeezerFile: Deezer can't be reached; the remaining track lengths are estimated from the plays")
						useDeezer = false
					}
				}
				if err != nil {
					length = 0
				}
				if asked%250 == 0 {
					l.Info().Msgf("ImportDeezerFile: %d Deezer lookups done, for %d tracks", asked, len(distinct))
				}
			}
			if length > 0 {
				lengths[key] = length
				fromDeezer++
				continue
			}
		}
		lengths[key] = estimateTrackLength(t.plays)
	}
	return lengths, fromDeezer
}

// ImportDeezerFile imports the listens of a Deezer data export (.xlsx), from its
// "10_listeningHistory" sheet, or from the first sheet of a workbook with the same columns, such as
// the listening history copied on its own. Columns are found by their header: Song Title, Artist and
// Date are required, Album Title and Listening Time are used when present. No other sheet, such as
// the export's personal data, is read.
//
// The export has no track lengths, which Koito needs for the time listened (Koito keeps a track's
// length once it has one, and only asks MusicBrainz for tracks with a MusicBrainz ID, which Deezer
// doesn't provide). They are asked from Deezer by ISRC, or estimated from the plays when Deezer
// can't be asked (see deezerTrackLengths).
func ImportDeezerFile(ctx context.Context, store importStore, mbzc mbz.MusicBrainzCaller, filename string) error {
	l := logger.FromContext(ctx)
	l.Info().Msgf("Beginning Deezer import on file: %s", filename)

	f, err := excelize.OpenFile(path.Join(cfg.ConfigDir(), "import", filename))
	if err != nil {
		return fmt.Errorf("ImportDeezerFile: open: %w", err)
	}
	defer f.Close()

	date1904 := false
	if props, err := f.GetWorkbookProps(); err == nil && props.Date1904 != nil {
		date1904 = *props.Date1904
	}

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

	// First pass: the plays to import, and what they say about each track.
	var plays []deezerPlay
	tracks := map[string]*deezerTrack{}
	skippedShort, invalid := 0, 0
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

		play := deezerPlay{track: get(cols.track), artist: get(cols.artist), album: get(cols.album)}
		if play.track == "" || play.artist == "" {
			continue // empty or non-track row
		}
		if play.time, err = parseDeezerDate(get(cols.date), date1904); err != nil {
			l.Debug().Msgf("ImportDeezerFile: skipping row %d: %v", line, err)
			invalid++
			continue
		}
		if !inImportTimeWindow(play.time) {
			continue
		}
		seconds := -1
		if cols.listeningTime != -1 {
			seconds = parseListeningTime(get(cols.listeningTime))
		}
		if seconds >= 0 && seconds < deezerMinListenSeconds {
			skippedShort++
			continue
		}
		t := tracks[play.key()]
		if t == nil {
			t = &deezerTrack{isrcs: map[string]int{}}
			tracks[play.key()] = t
		}
		if seconds >= 0 {
			t.plays = append(t.plays, seconds)
		}
		if isrc := strings.ToUpper(get(cols.isrc)); isrcPattern.MatchString(isrc) {
			t.isrcs[isrc]++
		}
		plays = append(plays, play)
	}
	if err := rows.Error(); err != nil {
		return fmt.Errorf("ImportDeezerFile: read rows: %w", err)
	}

	lengths, fromDeezer := deezerTrackLengths(ctx, tracks, images.DeezerTrackLength)
	unknown := 0
	for _, length := range lengths {
		if length == 0 {
			unknown++
		}
	}
	l.Info().Msgf("ImportDeezerFile: track lengths: %d from Deezer, %d estimated from the plays, %d unknown",
		fromDeezer, len(lengths)-fromDeezer-unknown, unknown)

	var throttle = func() {}
	if ms := cfg.ThrottleImportMs(); ms > 0 {
		throttle = func() { time.Sleep(time.Duration(ms) * time.Millisecond) }
	}

	// Second pass: import.
	imported, failed := 0, 0
	for _, play := range plays {
		err := catalog.SubmitListen(ctx, store, catalog.SubmitListenOpts{
			MbzCaller:      mbzc,
			Artist:         play.artist,
			TrackTitle:     play.track,
			ReleaseTitle:   play.album,
			Duration:       int32(lengths[play.key()]), // 0 when unknown
			Time:           play.time,
			Client:         "deezer",
			UserID:         1,
			SkipCacheImage: !cfg.FetchImagesDuringImport(),
		})
		if err != nil {
			l.Err(err).Msgf("ImportDeezerFile: failed to import %q by %q", play.track, play.artist)
			failed++
			continue
		}
		throttle()
		imported++
	}

	l.Info().Msgf("Deezer import of %s: %d listens imported, %d failed, %d plays under %d seconds skipped, %d rows with an unreadable date",
		filename, imported, failed, skippedShort, deezerMinListenSeconds, invalid)

	// The file stays in the import folder, to be retried at the next start, when more than 1 listen
	// in 100 failed to save, a sign that the database had a problem (importing again is safe: a
	// listen already saved is not saved twice), or when no date at all could be read, which means
	// the format isn't understood. A few rows failing among many would likely fail again: they are
	// reported, and the file is moved as imported, so that it isn't imported again at every start.
	if failed > 0 && failed*100 > imported+failed {
		return fmt.Errorf("ImportDeezerFile: %d listens could not be saved; the file stays in the import folder to be retried", failed)
	}
	if failed > 0 {
		l.Warn().Msgf("ImportDeezerFile: %d listens could not be saved (see the errors above); to try them again, move %s back from import_complete to import",
			failed, filename)
	}
	if imported == 0 && invalid > 0 {
		return fmt.Errorf("ImportDeezerFile: none of the %d dates could be read; the file stays in the import folder", invalid)
	}
	return finishImport(ctx, filename, imported)
}
