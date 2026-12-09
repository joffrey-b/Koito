package summary

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
)

// More facts about a period: the tracks played on repeat, runs of days with music, how the top
// artists changed, loyal artists, comebacks, the first and last listens, a milestone, how much the
// top artists took up and each top artist's favourite track.

const (
	// minRepeatPlays is the fewest plays of a track, in a row or in one day, worth showing.
	minRepeatPlays = 3
	// minStreakDays and minArtistStreakDays are the shortest runs of days worth showing, with any
	// music and with one artist.
	minStreakDays       = 2
	minArtistStreakDays = 3
	// minLoyalYears is the fewest years in a row in the top artists worth showing, and
	// maxLoyalArtists the most loyal artists shown.
	minLoyalYears   = 3
	maxLoyalArtists = 3
)

// TrackPlays is a number of plays of one track, in a row or on one day.
type TrackPlays struct {
	Track *models.Track `json:"track"` // without listen counts
	Plays int           `json:"plays"`
	Date  string        `json:"date"` // YYYY-MM-DD: the day of the first of these plays
}

// Streak is a run of consecutive days with at least one listen, of anything or of one artist.
type Streak struct {
	Days     int            `json:"days"`
	From     string         `json:"from"`                // YYYY-MM-DD
	To       string         `json:"to"`                  // YYYY-MM-DD
	EveryDay bool           `json:"every_day,omitempty"` // every day of the period, so far
	Artist   *models.Artist `json:"artist,omitempty"`    // for one artist; ListenCount and TimeListened are for the period
}

// ListenMoment is one listen.
type ListenMoment struct {
	Track *models.Track `json:"track"` // without listen counts
	Time  int64         `json:"time"`  // Unix time
	Date  string        `json:"date"`  // YYYY-MM-DD
}

// Milestone is the listen that reached a round number of listens, counting every listen ever,
// undated ones included, as the total number of listens does.
type Milestone struct {
	ListenMoment
	Number int64 `json:"number"`
}

// RankChange is an artist's place among the artists of the period and of the previous period.
type RankChange struct {
	Artist        *models.Artist `json:"artist"` // ListenCount and TimeListened are for the period
	Rank          int            `json:"rank"`   // 0 when not played in the period
	PreviousRank  int            `json:"previous_rank"`
	PreviousPlays int64          `json:"previous_plays"`
}

// TopArtistsShift sets the top artists beside those of the previous period, with the place each
// one has in the other period.
type TopArtistsShift struct {
	Now    []ArtistPlace `json:"now"`    // the period's top artists; ListenCount is for the period
	Before []ArtistPlace `json:"before"` // the previous period's; ListenCount is for that period
}

// ArtistPlace is an artist's rank in a period and in the previous one, 0 where it wasn't played.
type ArtistPlace struct {
	Artist       *models.Artist `json:"artist"`
	Rank         int            `json:"rank"`
	PreviousRank int            `json:"previous_rank"`
}

// LoyalArtist is an artist in the top 10 artists of several years in a row.
type LoyalArtist struct {
	Artist *models.Artist `json:"artist"` // ListenCount and TimeListened are for the period
	Years  int            `json:"years"`  // years in a row, up to and including the summary's
	Rank   int            `json:"rank"`   // in the summary's year
}

// Comeback is an artist played again after a break of at least a year.
type Comeback struct {
	Artist     *models.Artist `json:"artist"`      // ListenCount and TimeListened are for the period
	LastBefore int64          `json:"last_before"` // Unix time of the last listen before the break
	BackOn     int64          `json:"back_on"`     // Unix time of the first listen after it
}

// ArtistTrack is a top artist's most played track in the period.
type ArtistTrack struct {
	ArtistID int32         `json:"artist_id"`
	Track    *models.Track `json:"track"` // ListenCount is for the period
}

// historyStart returns the time of the first dated listen; ok is false when there is none.
func historyStart(ctx context.Context, store summaryStore) (first time.Time, ok bool, err error) {
	unix, err := store.GetFirstListenUnix(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, fmt.Errorf("historyStart: %w", err)
	}
	return time.Unix(unix, 0), true, nil
}

// The lookups below return nil when the artist or track can't be found, e.g. without a name: the
// fact about it is then left out, rather than the whole summary failing.

// periodArtist returns an artist with its listens and time listened in the timeframe.
func periodArtist(ctx context.Context, store summaryStore, id int32, tf db.Timeframe) (*models.Artist, error) {
	artist, err := store.GetArtistBasics(ctx, id)
	if errors.Is(err, db.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("periodArtist: %w", err)
	}
	opts := db.TimeListenedOpts{ArtistID: id, Timeframe: tf}
	if artist.ListenCount, err = store.CountListensToItem(ctx, opts); err != nil {
		return nil, fmt.Errorf("periodArtist: %w", err)
	}
	if artist.TimeListened, err = store.CountTimeListenedToItem(ctx, opts); err != nil {
		return nil, fmt.Errorf("periodArtist: %w", err)
	}
	return artist, nil
}

// basicTrack returns a track without its listen counts.
func basicTrack(ctx context.Context, store summaryStore, id int32) (*models.Track, error) {
	track, err := store.GetTrackBasics(ctx, id)
	if errors.Is(err, db.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("basicTrack: %w", err)
	}
	return track, nil
}

func listenMoment(ctx context.Context, store summaryStore, l db.TimedListen, loc *time.Location) (*ListenMoment, error) {
	track, err := basicTrack(ctx, store, l.TrackID)
	if err != nil || track == nil {
		return nil, err
	}
	return &ListenMoment{Track: track, Time: l.ListenedAt, Date: dayString(dayNumber(l.ListenedAt, loc))}, nil
}

// addDetails fills in the facts of details.go.
func addDetails(ctx context.Context, store summaryStore, tf db.Timeframe, s *Summary) error {
	if err := addListenMoments(ctx, store, tf, s); err != nil {
		return fmt.Errorf("addDetails: %w", err)
	}
	if err := addArtistTrends(ctx, store, tf, s); err != nil {
		return fmt.Errorf("addDetails: %w", err)
	}
	if err := addTopArtistDetails(ctx, store, tf, s); err != nil {
		return fmt.Errorf("addDetails: %w", err)
	}
	return nil
}

// addListenMoments fills in the plays on repeat, the streaks, the first and last listens and the
// milestone, from the period's dated listens.
func addListenMoments(ctx context.Context, store summaryStore, tf db.Timeframe, s *Summary) error {
	listens, err := store.GetTimedListens(ctx, tf)
	if err != nil {
		return fmt.Errorf("addListenMoments: %w", err)
	}
	if len(listens) == 0 {
		return nil
	}
	loc := db.DayLocation(tf.Timezone)
	// Read before the period's range: a range that ends now (a rolling period, or a start with no
	// end) then ends after it, and isn't over.
	now := time.Now()
	periodStart, periodEnd := db.TimeframeToTimeRange(tf)
	from := time.Unix(max(periodStart.Unix(), db.UndatedListenCutoff), 0)

	if run := longestRepeat(listens); run.plays >= minRepeatPlays {
		track, err := basicTrack(ctx, store, run.trackID)
		if err != nil {
			return fmt.Errorf("addListenMoments: on repeat: %w", err)
		}
		if track != nil {
			s.OnRepeat = &TrackPlays{Track: track, Plays: run.plays, Date: dayString(dayNumber(run.start, loc))}
		}
	}
	if run, day := busiestTrackDay(listens, loc); run.plays >= minRepeatPlays {
		track, err := basicTrack(ctx, store, run.trackID)
		if err != nil {
			return fmt.Errorf("addListenMoments: track day: %w", err)
		}
		if track != nil {
			s.TrackDay = &TrackPlays{Track: track, Plays: run.plays, Date: dayString(day)}
		}
	}

	if run := listeningStreak(listens, loc); run.days >= minStreakDays {
		// The days of the period so far.
		end := periodEnd
		if end.After(now) {
			end = now
		}
		periodDays := int(dayNumber(end.Unix(), loc)-dayNumber(from.Unix(), loc)) + 1
		s.Streak = &Streak{
			Days:     run.days,
			From:     dayString(run.start),
			To:       dayString(run.start + int64(run.days) - 1),
			EveryDay: run.days >= periodDays,
		}
	}
	artistsByTrack, err := store.GetArtistsOfListenedTracks(ctx, tf)
	if err != nil {
		return fmt.Errorf("addListenMoments: %w", err)
	}
	if artistID, run := artistStreak(listens, artistsByTrack, loc); artistID != 0 && run.days >= minArtistStreakDays {
		artist, err := periodArtist(ctx, store, artistID, tf)
		if err != nil {
			return fmt.Errorf("addListenMoments: artist streak: %w", err)
		}
		if artist != nil {
			s.ArtistStreak = &Streak{
				Days:   run.days,
				From:   dayString(run.start),
				To:     dayString(run.start + int64(run.days) - 1),
				Artist: artist,
			}
		}
	}

	// The period's first listen is only its opening when listening was already tracked before it,
	// and its last listen only its ending once the period is over.
	first, hasHistory, err := historyStart(ctx, store)
	if err != nil {
		return fmt.Errorf("addListenMoments: %w", err)
	}
	if hasHistory && first.Before(periodStart) {
		if s.FirstListen, err = listenMoment(ctx, store, listens[0], loc); err != nil {
			return fmt.Errorf("addListenMoments: first listen: %w", err)
		}
	}
	if !periodEnd.After(now) {
		if s.LastListen, err = listenMoment(ctx, store, listens[len(listens)-1], loc); err != nil {
			return fmt.Errorf("addListenMoments: last listen: %w", err)
		}
	}

	before, err := store.CountListensBefore(ctx, from)
	if err != nil {
		return fmt.Errorf("addListenMoments: %w", err)
	}
	if i, number := lastMilestone(before, listens); i != -1 {
		moment, err := listenMoment(ctx, store, listens[i], loc)
		if err != nil {
			return fmt.Errorf("addListenMoments: milestone: %w", err)
		}
		if moment != nil {
			s.Milestone = &Milestone{ListenMoment: *moment, Number: number}
		}
	}
	return nil
}

// addArtistTrends fills in the biggest climb and drop since the previous period, the loyal artists
// of a year and the best comeback.
func addArtistTrends(ctx context.Context, store summaryStore, tf db.Timeframe, s *Summary) error {
	first, hasHistory, err := historyStart(ctx, store)
	if err != nil {
		return fmt.Errorf("addArtistTrends: %w", err)
	}
	_, periodEnd := db.TimeframeToTimeRange(tf)
	yearly := isCalendarSummary(tf) && tf.Month == 0
	prev, hasPrevious := previousTimeframe(tf)
	// Like the comparison with the previous period, places are only compared once the period is
	// over, with a previous period the history covers.
	compare := hasPrevious && hasHistory && canCompare(periodEnd, prev, first)

	var counts map[int32]int64
	if compare || (yearly && hasHistory) {
		if counts, err = store.CountListensByArtist(ctx, tf); err != nil {
			return fmt.Errorf("addArtistTrends: %w", err)
		}
	}
	ranks := rankArtists(counts)

	if compare {
		previousCounts, err := store.CountListensByArtist(ctx, prev)
		if err != nil {
			return fmt.Errorf("addArtistTrends: %w", err)
		}
		previousRanks := rankArtists(previousCounts)
		change := func(id int32) (*RankChange, error) {
			artist, err := periodArtist(ctx, store, id, tf)
			if err != nil || artist == nil {
				return nil, err
			}
			return &RankChange{
				Artist:        artist,
				Rank:          ranks[id],
				PreviousRank:  previousRanks[id],
				PreviousPlays: previousCounts[id],
			}, nil
		}
		if id := biggestClimb(ranks, previousRanks); id != 0 {
			if s.BiggestClimb, err = change(id); err != nil {
				return fmt.Errorf("addArtistTrends: climb: %w", err)
			}
		}
		if id := biggestDrop(ranks, previousRanks); id != 0 {
			if s.BiggestDrop, err = change(id); err != nil {
				return fmt.Errorf("addArtistTrends: drop: %w", err)
			}
		}

		if err := addTopArtistsShift(ctx, store, prev, ranks, previousRanks, s); err != nil {
			return fmt.Errorf("addArtistTrends: %w", err)
		}
	}

	if yearly && hasHistory {
		loc := tf.Timezone
		if loc == nil {
			loc = time.UTC
		}
		runs, err := topRuns(tf.Year, first.In(loc).Year(), func(year int) (map[int32]int64, error) {
			if year == tf.Year {
				return counts, nil
			}
			return store.CountListensByArtist(ctx, db.Timeframe{Year: year, Timezone: tf.Timezone})
		})
		if err != nil {
			return fmt.Errorf("addArtistTrends: loyal: %w", err)
		}
		var loyal []LoyalArtist
		for id, years := range runs {
			if years >= minLoyalYears {
				loyal = append(loyal, LoyalArtist{Artist: &models.Artist{ID: id}, Years: years, Rank: ranks[id]})
			}
		}
		sort.Slice(loyal, func(i, j int) bool {
			a, b := loyal[i], loyal[j]
			if a.Years != b.Years {
				return a.Years > b.Years
			}
			if a.Rank != b.Rank {
				return a.Rank < b.Rank
			}
			return a.Artist.ID < b.Artist.ID
		})
		if len(loyal) > maxLoyalArtists {
			loyal = loyal[:maxLoyalArtists]
		}
		for _, l := range loyal {
			artist, err := periodArtist(ctx, store, l.Artist.ID, tf)
			if err != nil {
				return fmt.Errorf("addArtistTrends: loyal: %w", err)
			}
			if artist != nil {
				l.Artist = artist
				s.Loyal = append(s.Loyal, l)
			}
		}
	}

	returns, err := store.GetArtistReturns(ctx, tf)
	if err != nil {
		return fmt.Errorf("addArtistTrends: %w", err)
	}
	if r, ok := bestComeback(returns); ok {
		artist, err := periodArtist(ctx, store, r.ArtistID, tf)
		if err != nil {
			return fmt.Errorf("addArtistTrends: comeback: %w", err)
		}
		if artist != nil {
			s.Comeback = &Comeback{Artist: artist, LastBefore: r.LastBefore, BackOn: r.FirstListen}
		}
	}
	return nil
}

// addTopArtistsShift sets the top artists beside those of the previous period, given each
// artist's rank in both periods.
func addTopArtistsShift(ctx context.Context, store summaryStore, prev db.Timeframe, ranks, previousRanks map[int32]int, s *Summary) error {
	if len(s.TopArtists) == 0 {
		return nil
	}
	previousTop, err := store.GetTopArtistsPaginated(ctx, db.GetItemsOpts{Page: 1, Limit: len(s.TopArtists), Timeframe: prev})
	if err != nil {
		return fmt.Errorf("addTopArtistsShift: %w", err)
	}
	if len(previousTop.Items) == 0 {
		return nil
	}
	shift := &TopArtistsShift{}
	for _, a := range s.TopArtists {
		shift.Now = append(shift.Now, ArtistPlace{Artist: a.Item, Rank: int(a.Rank), PreviousRank: previousRanks[a.Item.ID]})
	}
	for _, a := range previousTop.Items {
		shift.Before = append(shift.Before, ArtistPlace{Artist: a.Item, Rank: ranks[a.Item.ID], PreviousRank: int(a.Rank)})
	}
	s.TopArtistsShift = shift
	return nil
}

// addTopArtistDetails fills in how many listens credit at least one of the top artists, and each
// top artist's most played track.
func addTopArtistDetails(ctx context.Context, store summaryStore, tf db.Timeframe, s *Summary) error {
	ids := make([]int32, 0, len(s.TopArtists))
	for _, a := range s.TopArtists {
		ids = append(ids, a.Item.ID)
		top, err := store.GetTopTracksPaginated(ctx, db.GetItemsOpts{Page: 1, Limit: 1, Timeframe: tf, ArtistID: int(a.Item.ID)})
		if err != nil {
			return fmt.Errorf("addTopArtistDetails: %w", err)
		}
		if len(top.Items) > 0 {
			s.FavouriteTracks = append(s.FavouriteTracks, ArtistTrack{ArtistID: a.Item.ID, Track: top.Items[0].Item})
		}
	}
	plays, err := store.CountListensWithArtists(ctx, tf, ids)
	if err != nil {
		return fmt.Errorf("addTopArtistDetails: %w", err)
	}
	s.TopArtistsPlays = int(plays)
	return nil
}
