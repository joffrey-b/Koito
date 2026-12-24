package handlers

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sync/singleflight"
)

// startLeader runs a first request whose submit blocks until release is closed, and returns once
// that submit has started, so that a second request with the same key joins it.
func startLeader(t *testing.T, g *singleflight.Group, key string, leader coalescedListen, saves bool, calls *atomic.Int32, release chan struct{}, wg *sync.WaitGroup) {
	t.Helper()
	started := make(chan struct{})
	wg.Add(1)
	go func() {
		defer wg.Done()
		_, err := submitCoalesced(g, key, leader, saves, func() error {
			calls.Add(1)
			close(started)
			<-release
			return nil
		})
		assert.NoError(t, err)
	}()
	<-started
}

func TestSubmitCoalescedSavesListenAfterPlayingNow(t *testing.T) {
	var g singleflight.Group
	var leaderCalls, listenCalls atomic.Int32
	release := make(chan struct{})
	var wg sync.WaitGroup

	// "playing now" for the second play of the song arrives first...
	startLeader(t, &g, "song", coalescedListen{nowPlaying: true, listenedAt: 2000}, false, &leaderCalls, release, &wg)

	// ...and the scrobble of the first play joins it.
	var shared bool
	var err error
	wg.Add(1)
	go func() {
		defer wg.Done()
		shared, err = submitCoalesced(&g, "song", coalescedListen{listenedAt: 1000}, true, func() error {
			listenCalls.Add(1)
			return nil
		})
	}()
	time.Sleep(200 * time.Millisecond)
	close(release)
	wg.Wait()

	require.NoError(t, err)
	assert.True(t, shared, "the scrobble should have joined the playing_now call")
	assert.EqualValues(t, 1, leaderCalls.Load())
	assert.EqualValues(t, 1, listenCalls.Load(), "the scrobble must be submitted after the playing_now call")
}

func TestSubmitCoalescedSavesBothPlaysOfASong(t *testing.T) {
	var g singleflight.Group
	var firstCalls, secondCalls atomic.Int32
	release := make(chan struct{})
	var wg sync.WaitGroup

	// Two scrobbles of the same song at different times, sent together (a backlog sent again).
	startLeader(t, &g, "song", coalescedListen{listenedAt: 1000}, true, &firstCalls, release, &wg)
	var err error
	wg.Add(1)
	go func() {
		defer wg.Done()
		_, err = submitCoalesced(&g, "song", coalescedListen{listenedAt: 1300}, true, func() error {
			secondCalls.Add(1)
			return nil
		})
	}()
	time.Sleep(200 * time.Millisecond)
	close(release)
	wg.Wait()

	require.NoError(t, err)
	assert.EqualValues(t, 1, firstCalls.Load())
	assert.EqualValues(t, 1, secondCalls.Load())
}

func TestSubmitCoalescedKeepsIdenticalRequestsAsOne(t *testing.T) {
	var g singleflight.Group
	var calls atomic.Int32
	release := make(chan struct{})
	var wg sync.WaitGroup

	same := coalescedListen{listenedAt: 1000}
	startLeader(t, &g, "song", same, true, &calls, release, &wg)
	var shared bool
	var err error
	wg.Add(1)
	go func() {
		defer wg.Done()
		shared, err = submitCoalesced(&g, "song", same, true, func() error {
			calls.Add(1)
			return nil
		})
	}()
	time.Sleep(200 * time.Millisecond)
	close(release)
	wg.Wait()

	require.NoError(t, err)
	assert.True(t, shared)
	assert.EqualValues(t, 1, calls.Load(), "an identical request is still submitted once")
}

func TestSubmitCoalescedPlayingNowJoiningAScrobble(t *testing.T) {
	var g singleflight.Group
	var listenCalls, nowPlayingCalls atomic.Int32
	release := make(chan struct{})
	var wg sync.WaitGroup

	// The scrobble runs first; "playing now" joining it saves nothing, as before.
	startLeader(t, &g, "song", coalescedListen{listenedAt: 1000}, true, &listenCalls, release, &wg)
	var err error
	wg.Add(1)
	go func() {
		defer wg.Done()
		_, err = submitCoalesced(&g, "song", coalescedListen{nowPlaying: true, listenedAt: 2000}, false, func() error {
			nowPlayingCalls.Add(1)
			return nil
		})
	}()
	time.Sleep(200 * time.Millisecond)
	close(release)
	wg.Wait()

	require.NoError(t, err)
	assert.EqualValues(t, 1, listenCalls.Load())
	assert.EqualValues(t, 0, nowPlayingCalls.Load())
}

func TestSubmitCoalescedCopiesWaitingOnPlayingNowSavedOnce(t *testing.T) {
	var g singleflight.Group
	var leaderCalls, listenCalls atomic.Int32
	release := make(chan struct{})
	var wg sync.WaitGroup

	startLeader(t, &g, "song", coalescedListen{nowPlaying: true}, false, &leaderCalls, release, &wg)

	// Two copies of one scrobble join the playing_now call.
	errs := make([]error, 2)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = submitCoalesced(&g, "song", coalescedListen{listenedAt: 1000}, true, func() error {
				listenCalls.Add(1)
				time.Sleep(100 * time.Millisecond)
				return nil
			})
		}()
	}
	time.Sleep(200 * time.Millisecond)
	close(release)
	wg.Wait()

	require.NoError(t, errs[0])
	require.NoError(t, errs[1])
	assert.EqualValues(t, 1, listenCalls.Load(), "the copies are submitted again once")
}

func TestSubmitCoalescedUntimedScrobbleNotSubmittedAgain(t *testing.T) {
	var g singleflight.Group
	var leaderCalls, listenCalls atomic.Int32
	release := make(chan struct{})
	var wg sync.WaitGroup

	startLeader(t, &g, "song", coalescedListen{nowPlaying: true}, false, &leaderCalls, release, &wg)
	var shared bool
	var err error
	wg.Add(1)
	go func() {
		defer wg.Done()
		// No listened_at: the server's time differs between copies, so it is left as before.
		shared, err = submitCoalesced(&g, "song", coalescedListen{}, true, func() error {
			listenCalls.Add(1)
			return nil
		})
	}()
	time.Sleep(200 * time.Millisecond)
	close(release)
	wg.Wait()

	require.NoError(t, err)
	assert.True(t, shared)
	assert.EqualValues(t, 0, listenCalls.Load())
}

func TestSubmitCoalescedResubmissionsRunOneAtATime(t *testing.T) {
	var g singleflight.Group
	var leaderCalls atomic.Int32
	release := make(chan struct{})
	var wg sync.WaitGroup

	startLeader(t, &g, "song", coalescedListen{nowPlaying: true}, false, &leaderCalls, release, &wg)

	// Three plays of the song, sent at once, wait on the playing_now call.
	var active, maxActive atomic.Int32
	calls := make([]atomic.Int32, 3)
	errs := make([]error, 3)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = submitCoalesced(&g, "song", coalescedListen{listenedAt: int64(1000 + i*300)}, true, func() error {
				calls[i].Add(1)
				n := active.Add(1)
				for {
					m := maxActive.Load()
					if n <= m || maxActive.CompareAndSwap(m, n) {
						break
					}
				}
				time.Sleep(50 * time.Millisecond)
				active.Add(-1)
				return nil
			})
		}()
	}
	time.Sleep(200 * time.Millisecond)
	close(release)
	wg.Wait()

	for i := range errs {
		require.NoError(t, errs[i])
		assert.EqualValues(t, 1, calls[i].Load(), "each play is submitted once")
	}
	assert.EqualValues(t, 1, maxActive.Load(), "submissions for one song never run at the same time")
}
