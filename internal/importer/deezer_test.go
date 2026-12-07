package importer

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/gabehf/koito/internal/images"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEstimateTrackLength(t *testing.T) {
	for _, tc := range []struct {
		name  string
		plays []int
		want  int
	}{
		{"no play", nil, 0},
		{"one play", []int{200}, 200},
		{"full plays, a stopped play and a repeat", []int{200, 201, 120, 600}, 200},
		{"full plays a second apart", []int{291, 290, 292, 1161, 580, 291}, 290},
		{"repeats don't outnumber full plays", []int{180, 180, 360, 540, 181}, 180},
		{"two different plays: the shorter", []int{400, 200}, 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, estimateTrackLength(tc.plays))
		})
	}
}

// fakeDeezer answers track length lookups from a map, and counts the lookups by ISRC.
type fakeDeezer struct {
	lengths  map[string]int
	err      error // returned for every lookup when set
	failNext int   // lookups to fail with a network error before answering
	asked    map[string]int
}

func (f *fakeDeezer) lookup(_ context.Context, isrc string) (int, error) {
	if f.asked == nil {
		f.asked = map[string]int{}
	}
	f.asked[isrc]++
	if f.err != nil {
		return 0, f.err
	}
	if f.failNext > 0 {
		f.failNext--
		return 0, errors.New("timeout")
	}
	if length, ok := f.lengths[isrc]; ok {
		return length, nil
	}
	return 0, images.ErrTrackNotFound
}

func (f *fakeDeezer) calls() int {
	n := 0
	for _, c := range f.asked {
		n += c
	}
	return n
}

func TestDeezerTrackLengths(t *testing.T) {
	tracks := map[string]*deezerTrack{
		// Asked by the ISRC most of its plays have.
		"found": {plays: []int{100}, isrcs: map[string]int{"GBDUW0000059": 3, "GBDUW0000060": 1}},
		// Two tracks (the same recording on two albums) with the same ISRC: asked once.
		"shared 1": {plays: []int{150}, isrcs: map[string]int{"FRZ010000001": 1}},
		"shared 2": {plays: []int{150}, isrcs: map[string]int{"FRZ010000001": 2}},
		// Not on Deezer: estimated from the plays.
		"not found": {plays: []int{240, 241, 500}, isrcs: map[string]int{"FRZ010000002": 1}},
		// No ISRC (the listening history copied on its own): estimated, not asked.
		"no isrc": {plays: []int{180}, isrcs: map[string]int{}},
		// No ISRC and no play of known length: unknown.
		"unknown": {isrcs: map[string]int{}},
	}
	deezer := &fakeDeezer{lengths: map[string]int{"GBDUW0000059": 226, "GBDUW0000060": 999, "FRZ010000001": 210}}

	lengths, fromDeezer := deezerTrackLengths(context.Background(), tracks, deezer.lookup)

	assert.Equal(t, map[string]int{
		"found": 226, "shared 1": 210, "shared 2": 210, "not found": 240, "no isrc": 180, "unknown": 0,
	}, lengths)
	assert.Equal(t, 3, fromDeezer)
	assert.Equal(t, map[string]int{"GBDUW0000059": 1, "FRZ010000001": 1, "FRZ010000002": 1}, deezer.asked)
}

func TestDeezerTrackLengthsNetworkErrorNotRemembered(t *testing.T) {
	// The first lookup times out: its track is estimated, and the other track with the same ISRC
	// asks Deezer again rather than taking the failure as "not on Deezer".
	tracks := map[string]*deezerTrack{
		"album version":       {plays: []int{150}, isrcs: map[string]int{"FRZ010000001": 1}},
		"compilation version": {plays: []int{150}, isrcs: map[string]int{"FRZ010000001": 1}},
	}
	deezer := &fakeDeezer{lengths: map[string]int{"FRZ010000001": 210}, failNext: 1}

	lengths, fromDeezer := deezerTrackLengths(context.Background(), tracks, deezer.lookup)

	assert.Equal(t, 2, deezer.calls())
	assert.Equal(t, 1, fromDeezer)
	assert.ElementsMatch(t, []int{150, 210}, []int{lengths["album version"], lengths["compilation version"]})
}

func TestDeezerTrackLengthsDeezerDisabled(t *testing.T) {
	tracks := map[string]*deezerTrack{}
	for i := range 10 {
		tracks[fmt.Sprint(i)] = &deezerTrack{plays: []int{200 + i}, isrcs: map[string]int{fmt.Sprintf("FRZ01%07d", i): 1}}
	}
	deezer := &fakeDeezer{err: images.ErrDeezerDisabled}

	lengths, fromDeezer := deezerTrackLengths(context.Background(), tracks, deezer.lookup)

	assert.Equal(t, 1, deezer.calls(), "Deezer is not asked again once it says it is disabled")
	assert.Zero(t, fromDeezer)
	for i := range 10 {
		assert.Equal(t, 200+i, lengths[fmt.Sprint(i)])
	}
}

func TestDeezerTrackLengthsDeezerUnreachable(t *testing.T) {
	tracks := map[string]*deezerTrack{}
	for i := range deezerMaxLookupFailures + 10 {
		tracks[fmt.Sprint(i)] = &deezerTrack{plays: []int{200}, isrcs: map[string]int{fmt.Sprintf("FRZ01%07d", i): 1}}
	}
	deezer := &fakeDeezer{err: errors.New("connection refused")}

	lengths, fromDeezer := deezerTrackLengths(context.Background(), tracks, deezer.lookup)

	assert.Equal(t, deezerMaxLookupFailures, deezer.calls(), "Deezer is given up after failing that many times in a row")
	assert.Zero(t, fromDeezer)
	require.Len(t, lengths, len(tracks))
	for key, length := range lengths {
		assert.Equal(t, 200, length, key)
	}
}

func TestISRCPattern(t *testing.T) {
	for _, isrc := range []string{"GBDUW0000059", "USRC17607839", "FRZ010000001"} {
		assert.True(t, isrcPattern.MatchString(isrc), isrc)
	}
	// Placeholders and malformed codes are not sent to Deezer.
	for _, isrc := range []string{"", "ISRC1", "None", "GB-DUW-00-00059", "GBDUW000005", "GBDUW00000590", "gbduw0000059"} {
		assert.False(t, isrcPattern.MatchString(isrc), isrc)
	}
}

func TestParseListeningTime(t *testing.T) {
	for value, want := range map[string]int{
		"200": 200, "45.0": 45, "45.9": 45, " 31 ": 31, "0": 0,
		"-1": -1, "": -1, "None": -1, "NaN": -1, "1e20": -1,
	} {
		assert.Equal(t, want, parseListeningTime(value), value)
	}
}

func TestParseDeezerDate(t *testing.T) {
	want := time.Date(2024, 1, 15, 12, 0, 0, 0, time.UTC)
	for _, value := range []string{"2024-01-15 12:00:00", "2024-01-15T12:00:00", "2024-01-15 12:00", "45306.5"} {
		got, err := parseDeezerDate(value, false)
		require.NoError(t, err, value)
		assert.True(t, want.Equal(got), "%s: got %s", value, got)
	}
	// In the 1904 date system, the same date is 1462 days less.
	got, err := parseDeezerDate("43844.5", true)
	require.NoError(t, err)
	assert.True(t, want.Equal(got), "1904: got %s", got)

	for _, value := range []string{"", "yesterday", "15/01/2024 12:00", "0", "-5", "NaN", "Inf", "1e300"} {
		_, err := parseDeezerDate(value, false)
		assert.Error(t, err, value)
	}
}
