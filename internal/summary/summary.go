package summary

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
)

type Summary struct {
	Title            string                          `json:"title,omitempty"`
	TopArtists       []db.RankedItem[*models.Artist] `json:"top_artists"` // ListenCount and TimeListened are overriden with stats from timeframe
	TopAlbums        []db.RankedItem[*models.Album]  `json:"top_albums"`  // ListenCount and TimeListened are overriden with stats from timeframe
	TopTracks        []db.RankedItem[*models.Track]  `json:"top_tracks"`  // ListenCount and TimeListened are overriden with stats from timeframe
	MinutesListened  int                             `json:"minutes_listened"`
	AvgMinutesPerDay int                             `json:"avg_minutes_listened_per_day"`
	Plays            int                             `json:"plays"`
	AvgPlaysPerDay   float32                         `json:"avg_plays_per_day"`
	UniqueTracks     int                             `json:"unique_tracks"`
	UniqueAlbums     int                             `json:"unique_albums"`
	UniqueArtists    int                             `json:"unique_artists"`
	NewTracks        int                             `json:"new_tracks"`
	NewAlbums        int                             `json:"new_albums"`
	NewArtists       int                             `json:"new_artists"`

	// Highlights; omitted when there is nothing to show.
	Habits        *db.ListeningHabits `json:"habits,omitempty"`
	BiggestDay    *db.DayListening    `json:"biggest_day,omitempty"`
	BestDiscovery *models.Artist      `json:"best_discovery,omitempty"` // ListenCount and TimeListened are for the timeframe
	Previous      *PeriodTotals       `json:"previous,omitempty"`       // the month or year before, for comparison (see comparedPeriod)
	Months        []MonthListening    `json:"months,omitempty"`         // yearly summaries only

	// For a period not over: the last day covered so far and, for a year compared with the same
	// dates of the year before, the last of those dates (YYYY-MM-DD, see comparedPeriod).
	Until         string `json:"until,omitempty"`
	PreviousUntil string `json:"previous_until,omitempty"`

	// More facts (see details.go); omitted when there is nothing to show.
	OnRepeat        *TrackPlays      `json:"on_repeat,omitempty"`         // the most plays of a track in a row
	TrackDay        *TrackPlays      `json:"track_day,omitempty"`         // the most plays of a track in one day
	Streak          *Streak          `json:"streak,omitempty"`            // the longest run of days with music
	ArtistStreak    *Streak          `json:"artist_streak,omitempty"`     // the longest run of days with one artist
	BiggestClimb    *RankChange      `json:"biggest_climb,omitempty"`     // since the month or year before
	BiggestDrop     *RankChange      `json:"biggest_drop,omitempty"`      // since the month or year before
	TopArtistsShift *TopArtistsShift `json:"top_artists_shift,omitempty"` // the top artists beside the month or year before
	Loyal           []LoyalArtist    `json:"loyal,omitempty"`             // yearly summaries only
	Comeback        *Comeback        `json:"comeback,omitempty"`
	FirstListen     *ListenMoment    `json:"first_listen,omitempty"`
	LastListen      *ListenMoment    `json:"last_listen,omitempty"`
	Milestone       *Milestone       `json:"milestone,omitempty"`
	TopArtistsPlays int              `json:"top_artists_plays"`          // listens crediting at least one of TopArtists
	FavouriteTracks []ArtistTrack    `json:"favourite_tracks,omitempty"` // each top artist's most played track
}

// PeriodTotals is how much was listened to in a period.
type PeriodTotals struct {
	MinutesListened int `json:"minutes_listened"`
	Plays           int `json:"plays"`
}

// isCalendarSummary reports whether tf is a calendar year or month: a Year, with or without a Month,
// and no range or period, which would take precedence over them (see TimeframeToTimeRange).
func isCalendarSummary(tf db.Timeframe) bool {
	return tf.Year != 0 && tf.Week == 0 && tf.From.IsZero() && tf.FromUnix == 0 && tf.Period.IsZero()
}

// previousTimeframe returns the month or year before a summary of a calendar month or year.
func previousTimeframe(tf db.Timeframe) (db.Timeframe, bool) {
	if !isCalendarSummary(tf) {
		return db.Timeframe{}, false
	}
	switch {
	case tf.Month != 0:
		prev := time.Date(tf.Year, time.Month(tf.Month)-1, 1, 0, 0, 0, 0, time.UTC)
		return db.Timeframe{Year: prev.Year(), Month: int(prev.Month()), Timezone: tf.Timezone}, true
	default:
		return db.Timeframe{Year: tf.Year - 1, Timezone: tf.Timezone}, true
	}
}

type summaryStore interface {
	db.ArtistStore
	db.AlbumStore
	db.TrackStore
	db.ListenStore
}

func GenerateSummary(ctx context.Context, store summaryStore, userId int32, timeframe db.Timeframe, title string) (summary *Summary, err error) {
	// l := logger.FromContext(ctx)

	summary = new(Summary)
	at, err := newSummaryTime(ctx, store)
	if err != nil {
		return nil, fmt.Errorf("GenerateSummary: %w", err)
	}

	topArtists, err := store.GetTopArtistsPaginated(ctx, db.GetItemsOpts{Page: 1, Limit: 5, Timeframe: timeframe})
	if err != nil {
		return nil, fmt.Errorf("GenerateSummary: %w", err)
	}
	summary.TopArtists = topArtists.Items
	// replace ListenCount and TimeListened with stats from timeframe
	for i, artist := range summary.TopArtists {
		timelistened, err := store.CountTimeListenedToItem(ctx, db.TimeListenedOpts{ArtistID: artist.Item.ID, Timeframe: timeframe})
		if err != nil {
			return nil, fmt.Errorf("GenerateSummary: %w", err)
		}
		listens, err := store.CountListensToItem(ctx, db.TimeListenedOpts{ArtistID: artist.Item.ID, Timeframe: timeframe})
		if err != nil {
			return nil, fmt.Errorf("GenerateSummary: %w", err)
		}
		summary.TopArtists[i].Item.TimeListened = timelistened
		summary.TopArtists[i].Item.ListenCount = listens
	}

	topAlbums, err := store.GetTopAlbumsPaginated(ctx, db.GetItemsOpts{Page: 1, Limit: 5, Timeframe: timeframe})
	if err != nil {
		return nil, fmt.Errorf("GenerateSummary: %w", err)
	}
	summary.TopAlbums = topAlbums.Items
	// replace ListenCount and TimeListened with stats from timeframe
	for i, album := range summary.TopAlbums {
		timelistened, err := store.CountTimeListenedToItem(ctx, db.TimeListenedOpts{AlbumID: album.Item.ID, Timeframe: timeframe})
		if err != nil {
			return nil, fmt.Errorf("GenerateSummary: %w", err)
		}
		listens, err := store.CountListensToItem(ctx, db.TimeListenedOpts{AlbumID: album.Item.ID, Timeframe: timeframe})
		if err != nil {
			return nil, fmt.Errorf("GenerateSummary: %w", err)
		}
		summary.TopAlbums[i].Item.TimeListened = timelistened
		summary.TopAlbums[i].Item.ListenCount = listens
	}

	topTracks, err := store.GetTopTracksPaginated(ctx, db.GetItemsOpts{Page: 1, Limit: 5, Timeframe: timeframe})
	if err != nil {
		return nil, fmt.Errorf("GenerateSummary: %w", err)
	}
	summary.TopTracks = topTracks.Items
	// replace ListenCount and TimeListened with stats from timeframe
	for i, track := range summary.TopTracks {
		timelistened, err := store.CountTimeListenedToItem(ctx, db.TimeListenedOpts{TrackID: track.Item.ID, Timeframe: timeframe})
		if err != nil {
			return nil, fmt.Errorf("GenerateSummary: %w", err)
		}
		listens, err := store.CountListensToItem(ctx, db.TimeListenedOpts{TrackID: track.Item.ID, Timeframe: timeframe})
		if err != nil {
			return nil, fmt.Errorf("GenerateSummary: %w", err)
		}
		summary.TopTracks[i].Item.TimeListened = timelistened
		summary.TopTracks[i].Item.ListenCount = listens
	}

	t1, t2 := db.TimeframeToTimeRange(timeframe)
	// A month or year ends one second before the next one starts, so the duration is rounded:
	// truncating it counted a 31-day month as 30 days. Rounding also absorbs the hour gained or
	// lost with daylight saving time. A period that isn't over only counts the days so far.
	end := t2
	if end.After(at.now) {
		end = at.now
	}
	daycount := int(math.Round(end.Sub(t1).Hours() / 24))
	// bandaid
	if daycount == 0 {
		daycount = 1
	}

	tmp, err := store.CountTimeListened(ctx, timeframe)
	if err != nil {
		return nil, fmt.Errorf("GenerateSummary: %w", err)
	}
	summary.MinutesListened = int(tmp) / 60
	summary.AvgMinutesPerDay = summary.MinutesListened / daycount
	tmp, err = store.CountListens(ctx, timeframe)
	if err != nil {
		return nil, fmt.Errorf("GenerateSummary: %w", err)
	}
	summary.Plays = int(tmp)
	summary.AvgPlaysPerDay = float32(summary.Plays) / float32(daycount)
	tmp, err = store.CountTracks(ctx, timeframe)
	if err != nil {
		return nil, fmt.Errorf("GenerateSummary: %w", err)
	}
	summary.UniqueTracks = int(tmp)
	tmp, err = store.CountAlbums(ctx, timeframe)
	if err != nil {
		return nil, fmt.Errorf("GenerateSummary: %w", err)
	}
	summary.UniqueAlbums = int(tmp)
	tmp, err = store.CountArtists(ctx, timeframe)
	if err != nil {
		return nil, fmt.Errorf("GenerateSummary: %w", err)
	}
	summary.UniqueArtists = int(tmp)
	tmp, err = store.CountNewTracks(ctx, timeframe)
	if err != nil {
		return nil, fmt.Errorf("GenerateSummary: %w", err)
	}
	summary.NewTracks = int(tmp)
	tmp, err = store.CountNewAlbums(ctx, timeframe)
	if err != nil {
		return nil, fmt.Errorf("GenerateSummary: %w", err)
	}
	summary.NewAlbums = int(tmp)
	tmp, err = store.CountNewArtists(ctx, timeframe)
	if err != nil {
		return nil, fmt.Errorf("GenerateSummary: %w", err)
	}
	summary.NewArtists = int(tmp)

	if err := addHighlights(ctx, store, timeframe, summary, at); err != nil {
		return nil, fmt.Errorf("GenerateSummary: %w", err)
	}
	if err := addMonths(ctx, store, timeframe, summary); err != nil {
		return nil, fmt.Errorf("GenerateSummary: %w", err)
	}
	if err := addDetails(ctx, store, timeframe, summary, at); err != nil {
		return nil, fmt.Errorf("GenerateSummary: %w", err)
	}
	if err := addPeriodDates(timeframe, summary, at); err != nil {
		return nil, fmt.Errorf("GenerateSummary: %w", err)
	}

	return summary, nil
}

// minPreviousCoverage is the share of the previous period that must have been tracked for the
// comparison with it to be shown.
const minPreviousCoverage = 0.9

// canCompare reports whether a period can be compared with the previous one (see comparedPeriod):
// the listening history, which starts at firstListen, must cover most of the previous period.
// Otherwise the change would compare a full period with a partial one, e.g. a whole January with
// the last days of a December in which history began.
func canCompare(previous db.Timeframe, firstListen time.Time) bool {
	start, end := db.TimeframeToTimeRange(previous)
	trackedFrom := start
	if firstListen.After(trackedFrom) {
		trackedFrom = firstListen
	}
	return end.Sub(trackedFrom).Seconds() >= minPreviousCoverage*end.Sub(start).Seconds()
}

// addHighlights fills in the listening habits, the biggest day, the best discovery and the totals
// of the previous period.
func addHighlights(ctx context.Context, store summaryStore, timeframe db.Timeframe, summary *Summary, at summaryTime) error {
	var err error
	if summary.Habits, err = store.GetListeningHabits(ctx, timeframe); err != nil {
		return fmt.Errorf("addHighlights: %w", err)
	}
	if summary.BiggestDay, err = store.GetBiggestDay(ctx, timeframe); err != nil {
		return fmt.Errorf("addHighlights: %w", err)
	}

	// The discovery and the comparison need history from before the period. Without any dated
	// listen, neither is shown.
	firstListen, hasHistory := at.first, at.hasHistory
	periodStart, _ := db.TimeframeToTimeRange(timeframe)

	// In the period where the listening history starts, every artist is new, so the best discovery
	// would only repeat the top artist: it is shown only when the history began before the period.
	if hasHistory && firstListen.Before(periodStart) {
		artistID, listens, err := store.GetBestDiscovery(ctx, timeframe)
		if err != nil {
			return fmt.Errorf("addHighlights: %w", err)
		}
		if artistID != 0 {
			artist, err := store.GetArtist(ctx, db.GetArtistOpts{ID: artistID})
			if err != nil {
				return fmt.Errorf("addHighlights: discovery: %w", err)
			}
			timeListened, err := store.CountTimeListenedToItem(ctx, db.TimeListenedOpts{ArtistID: artistID, Timeframe: timeframe})
			if err != nil {
				return fmt.Errorf("addHighlights: discovery: %w", err)
			}
			artist.ListenCount = listens
			artist.TimeListened = timeListened
			summary.BestDiscovery = artist
		}
	}

	if cmp, ok := comparedPeriod(timeframe, at.now); ok && hasHistory && canCompare(cmp.previous, firstListen) {
		plays, err := store.CountListens(ctx, cmp.previous)
		if err != nil {
			return fmt.Errorf("addHighlights: previous: %w", err)
		}
		seconds, err := store.CountTimeListened(ctx, cmp.previous)
		if err != nil {
			return fmt.Errorf("addHighlights: previous: %w", err)
		}
		if plays > 0 {
			summary.Previous = &PeriodTotals{MinutesListened: int(seconds) / 60, Plays: int(plays)}
		}
	}
	return nil
}
