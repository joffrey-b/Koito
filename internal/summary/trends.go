package summary

import (
	"math"
	"sort"

	"github.com/gabehf/koito/internal/db"
)

// How artists' places change from one period to another, and artists coming back after a break.

const (
	// topRank is the rank a climber reaches, a dropped artist leaves from, and a loyal artist
	// stays within.
	topRank = 10
	// minRankChange is the smallest climb or drop, in places, worth showing.
	minRankChange = 5
	// comebackBreak is the shortest break, in seconds, after which playing an artist again is a
	// comeback: a year.
	comebackBreak = 365 * 24 * 60 * 60
	// minComebackListens is the fewest listens in the period for a comeback to be shown.
	minComebackListens = 3
)

// rankArtists ranks artists by listens like the top artists are ranked (SQL's RANK()): an
// artist's rank is one more than the number of artists with more listens, so tied artists share
// a rank.
func rankArtists(counts map[int32]int64) map[int32]int {
	type entry struct {
		id    int32
		count int64
	}
	entries := make([]entry, 0, len(counts))
	for id, c := range counts {
		entries = append(entries, entry{id, c})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].count > entries[j].count })

	ranks := make(map[int32]int, len(entries))
	for i, e := range entries {
		if i > 0 && e.count == entries[i-1].count {
			ranks[e.id] = ranks[entries[i-1].id]
		} else {
			ranks[e.id] = i + 1
		}
	}
	return ranks
}

// biggestClimb returns the artist now in the top ranks that climbed the most places since the
// previous period, in which it must have been played too, or 0 when no artist climbed at least
// minRankChange places. Ties go to the best current rank, then to the lowest artist ID.
func biggestClimb(ranks, previousRanks map[int32]int) int32 {
	var best int32
	bestGain, bestRank := 0, 0
	for id, rank := range ranks {
		previous, ok := previousRanks[id]
		if rank > topRank || !ok {
			continue
		}
		gain := previous - rank
		if gain < minRankChange {
			continue
		}
		if best == 0 || gain > bestGain ||
			(gain == bestGain && (rank < bestRank || (rank == bestRank && id < best))) {
			best, bestGain, bestRank = id, gain, rank
		}
	}
	return best
}

// biggestDrop returns the artist of the previous period's top ranks that dropped the most places,
// an artist not played at all in this period dropping more than any other, or 0 when none dropped
// at least minRankChange places. Ties go to the best previous rank, then to the lowest artist ID.
func biggestDrop(ranks, previousRanks map[int32]int) int32 {
	var best int32
	bestDrop, bestPrevious := 0, 0
	for id, previous := range previousRanks {
		if previous > topRank {
			continue
		}
		drop := math.MaxInt
		if rank, played := ranks[id]; played {
			drop = rank - previous
		}
		if drop < minRankChange {
			continue
		}
		if best == 0 || drop > bestDrop ||
			(drop == bestDrop && (previous < bestPrevious || (previous == bestPrevious && id < best))) {
			best, bestDrop, bestPrevious = id, drop, previous
		}
	}
	return best
}

// topRuns counts, for each artist in the top ranks of the year `year`, the consecutive years up to
// and including it in which the artist was in the top ranks, going back no further than
// firstYear. counts returns the listens of each artist in a year; it is called from `year`
// backwards, and no longer once no artist's run goes on.
func topRuns(year, firstYear int, counts func(year int) (map[int32]int64, error)) (map[int32]int, error) {
	runs := make(map[int32]int)
	running := make(map[int32]struct{})
	for y := year; y >= firstYear; y-- {
		c, err := counts(y)
		if err != nil {
			return nil, err
		}
		ranks := rankArtists(c)
		if y == year {
			for id, rank := range ranks {
				if rank <= topRank {
					running[id] = struct{}{}
				}
			}
		}
		for id := range running {
			if rank, ok := ranks[id]; ok && rank <= topRank {
				runs[id]++
			} else {
				delete(running, id)
			}
		}
		if len(running) == 0 {
			break
		}
	}
	return runs, nil
}

// bestComeback returns the artist played again after a break of at least comebackBreak with the
// most listens in the period, provided it has at least minComebackListens. Ties go to the longest
// break, then to the lowest artist ID. ok is false when there is no such artist.
func bestComeback(returns []db.ArtistReturn) (best db.ArtistReturn, ok bool) {
	for _, r := range returns {
		if r.LastBefore == 0 || r.Listens < minComebackListens || r.FirstListen-r.LastBefore < comebackBreak {
			continue
		}
		gap, bestGap := r.FirstListen-r.LastBefore, best.FirstListen-best.LastBefore
		if !ok || r.Listens > best.Listens ||
			(r.Listens == best.Listens && (gap > bestGap || (gap == bestGap && r.ArtistID < best.ArtistID))) {
			best, ok = r, true
		}
	}
	return best, ok
}
