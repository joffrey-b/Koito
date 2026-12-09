package summary

import (
	"sort"
	"time"

	"github.com/gabehf/koito/internal/db"
)

// Facts drawn from the timeline of a period's listens: plays of a track in a row or in one day,
// runs of days with music, and round numbers of listens. Days are calendar days in the summary's
// timezone.

// repeatPause is the longest pause, in seconds, between two plays of a track that are still "in a
// row". A listen is dated when it was played, so two plays in a row are about one track length
// apart, plus the pause.
const repeatPause = 30 * 60

// trackRun is a number of plays of one track, from the first of them.
type trackRun struct {
	trackID int32
	plays   int
	start   int64 // Unix time of the first play
}

// longestRepeat returns the most plays of one track in a row: one after the other, with no other
// listen between them, and no pause longer than repeatPause. Ties go to the earliest run. listens
// must be in chronological order.
func longestRepeat(listens []db.TimedListen) trackRun {
	var best, current trackRun
	for i, l := range listens {
		if i > 0 && l.TrackID == current.trackID &&
			l.ListenedAt-listens[i-1].ListenedAt <= int64(l.Duration)+repeatPause {
			current.plays++
		} else {
			current = trackRun{trackID: l.TrackID, plays: 1, start: l.ListenedAt}
		}
		if current.plays > best.plays {
			best = current
		}
	}
	return best
}

// dayNumber numbers calendar days so that consecutive days have consecutive numbers, whatever
// their length in loc (23 or 25 hours across daylight saving changes).
func dayNumber(unix int64, loc *time.Location) int64 {
	t := time.Unix(unix, 0).In(loc)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC).Unix() / 86400
}

// dayString formats a day number as YYYY-MM-DD.
func dayString(day int64) string {
	return time.Unix(day*86400, 0).UTC().Format("2006-01-02")
}

// busiestTrackDay returns the most plays of one track on one day, and that day. Ties go to the
// earliest day, then to the lowest track ID.
func busiestTrackDay(listens []db.TimedListen, loc *time.Location) (run trackRun, day int64) {
	type key struct {
		day   int64
		track int32
	}
	counts := make(map[key]int)
	for _, l := range listens {
		counts[key{dayNumber(l.ListenedAt, loc), l.TrackID}]++
	}
	var best key
	for k, plays := range counts {
		if plays > run.plays ||
			(plays == run.plays && (k.day < best.day || (k.day == best.day && k.track < best.track))) {
			best, run = k, trackRun{trackID: k.track, plays: plays}
		}
	}
	return run, best.day
}

// dayRun is a run of consecutive days.
type dayRun struct {
	start int64 // day number of the first day
	days  int
}

// longestRun returns the longest run of consecutive days among days. Ties go to the earliest run.
func longestRun(days map[int64]struct{}) dayRun {
	sorted := make([]int64, 0, len(days))
	for d := range days {
		sorted = append(sorted, d)
	}
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })

	var best, current dayRun
	for i, d := range sorted {
		if i > 0 && d == sorted[i-1]+1 {
			current.days++
		} else {
			current = dayRun{start: d, days: 1}
		}
		if current.days > best.days {
			best = current
		}
	}
	return best
}

// listeningStreak returns the longest run of days with at least one listen.
func listeningStreak(listens []db.TimedListen, loc *time.Location) dayRun {
	days := make(map[int64]struct{})
	for _, l := range listens {
		days[dayNumber(l.ListenedAt, loc)] = struct{}{}
	}
	return longestRun(days)
}

// artistStreak returns the artist with the longest run of days on which it was listened to, and
// that run. artistsByTrack gives the artists credited on each track. Ties go to the earliest run,
// then to the artist with the most listens, then to the lowest artist ID. It returns 0 without
// any listen.
func artistStreak(listens []db.TimedListen, artistsByTrack map[int32][]int32, loc *time.Location) (int32, dayRun) {
	days := make(map[int32]map[int64]struct{})
	plays := make(map[int32]int)
	for _, l := range listens {
		day := dayNumber(l.ListenedAt, loc)
		for _, a := range artistsByTrack[l.TrackID] {
			if days[a] == nil {
				days[a] = make(map[int64]struct{})
			}
			days[a][day] = struct{}{}
			plays[a]++
		}
	}

	var bestArtist int32
	var best dayRun
	for a, d := range days {
		run := longestRun(d)
		better := run.days > best.days
		if run.days == best.days {
			switch {
			case run.start != best.start:
				better = run.start < best.start
			case plays[a] != plays[bestArtist]:
				better = plays[a] > plays[bestArtist]
			default:
				better = a < bestArtist
			}
		}
		if bestArtist == 0 || better {
			bestArtist, best = a, run
		}
	}
	return bestArtist, best
}

// isMilestone reports whether n is a round number of listens worth celebrating: 100, 500, 1,000,
// 2,500, 5,000, then every 10,000.
func isMilestone(n int64) bool {
	switch n {
	case 100, 500, 1000, 2500, 5000:
		return true
	}
	return n > 0 && n%10000 == 0
}

// lastMilestone returns the index in listens of the listen that reached the largest milestone,
// and that milestone, or -1 when none was reached. before is the number of listens before the
// first one of listens.
func lastMilestone(before int64, listens []db.TimedListen) (int, int64) {
	index, number := -1, int64(0)
	for i := range listens {
		if n := before + int64(i) + 1; isMilestone(n) {
			index, number = i, n
		}
	}
	return index, number
}
