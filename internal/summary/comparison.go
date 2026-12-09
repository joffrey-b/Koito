package summary

import (
	"context"
	"time"

	"github.com/gabehf/koito/internal/db"
)

// What a summary is compared with. A calendar month or year that is over is compared with the
// whole month or year before it. A year still going on, whose summary can be looked at in
// December, is compared with the same dates of the year before: from January 1st to the same day
// and time, so that both sides cover the same days (but February 29th, which only one of them may
// have). A month still going on isn't compared.

// summaryTime is when a summary is made and when the listening history starts, read once, so
// that every part of a summary agrees, even when its period ends while it is made.
type summaryTime struct {
	now        time.Time
	first      time.Time // the first dated listen
	hasHistory bool      // false without any dated listen
}

func newSummaryTime(ctx context.Context, store summaryStore) (summaryTime, error) {
	// Read before any period's range: a range that ends "now" then ends after it, and isn't over.
	at := summaryTime{now: time.Now()}
	var err error
	at.first, at.hasHistory, err = historyStart(ctx, store)
	return at, err
}

// comparison is the period a summary is compared with.
type comparison struct {
	previous  db.Timeframe
	sameDates bool      // the same dates of the year before, the year not being over
	until     time.Time // the end of those dates, when sameDates
}

// periodLocation is the timezone a calendar timeframe's boundaries are in (see
// TimeframeToTimeRange).
func periodLocation(tf db.Timeframe) *time.Location {
	if tf.Timezone == nil {
		return time.UTC
	}
	return tf.Timezone
}

// comparedPeriod returns what a calendar summary is compared with at the time now, and false when
// it isn't compared: a month still going on, a period not started yet, or a timeframe that isn't a
// calendar month or year.
func comparedPeriod(tf db.Timeframe, now time.Time) (comparison, bool) {
	prev, ok := previousTimeframe(tf)
	if !ok {
		return comparison{}, false
	}
	start, end := db.TimeframeToTimeRange(tf)
	if !end.After(now) {
		return comparison{previous: prev}, true
	}
	if tf.Month != 0 || !start.Before(now) {
		return comparison{}, false
	}
	loc := periodLocation(tf)
	until := now.In(loc).AddDate(-1, 0, 0)
	return comparison{
		previous:  db.Timeframe{From: time.Date(tf.Year-1, 1, 1, 0, 0, 0, 0, loc), To: until, Timezone: tf.Timezone},
		sameDates: true,
		until:     until,
	}, true
}

// addPeriodDates fills in, for a calendar summary of a period not over, the last day it covers so
// far and, when it is compared with the same dates of the year before, the last of those dates.
// It runs once the rest of the summary is made, so that the dates come with a comparison shown.
func addPeriodDates(tf db.Timeframe, s *Summary, at summaryTime) error {
	if !isCalendarSummary(tf) {
		return nil
	}
	start, end := db.TimeframeToTimeRange(tf)
	if !start.Before(at.now) || !end.After(at.now) {
		return nil
	}
	loc := periodLocation(tf)
	s.Until = at.now.In(loc).Format("2006-01-02")

	cmp, ok := comparedPeriod(tf, at.now)
	compared := s.Previous != nil || s.BiggestClimb != nil || s.BiggestDrop != nil || s.TopArtistsShift != nil
	if ok && cmp.sameDates && compared {
		s.PreviousUntil = cmp.until.Format("2006-01-02")
	}
	return nil
}
