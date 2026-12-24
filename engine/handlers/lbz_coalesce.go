package handlers

import (
	"errors"

	"golang.org/x/sync/singleflight"
)

// coalescedListen identifies the request whose call ran when concurrent requests for the same
// song were coalesced (see buildCaolescingKey). listenedAt is the time as the request sent it, 0
// when it sent none: copies of such a request must still match, even if the time the server
// gives them differs.
type coalescedListen struct {
	nowPlaying bool
	listenedAt int64
}

// maxCoalescedRounds bounds how many times a listen waits for other calls for the same song before
// giving up with an error, so that the client sends it again later.
const maxCoalescedRounds = 50

var errCoalescedBusy = errors.New("too many concurrent requests for the same track")

// submitCoalesced runs submit once for concurrent requests with the same key, as before. A request
// whose listen must be saved but whose result came from a different request runs again under the
// same key, until its own call has run. This happens when a song plays twice in a row: the player
// sends "playing now" for the second play as it scrobbles the first one, and the scrobble used to
// be dropped. Calls for one song still run one at a time, so the artist, album and track are never
// created twice, and identical requests (same listen, same time) are still coalesced into one.
func submitCoalesced(group *singleflight.Group, key string, mine coalescedListen, saves bool, submit func() error) (shared bool, err error) {
	for round := 0; round < maxCoalescedRounds; round++ {
		v, err, s := group.Do(key, func() (interface{}, error) {
			return mine, submit()
		})
		if round == 0 {
			shared = s
		}
		if err != nil || !s || !saves {
			return shared, err
		}
		if ran, ok := v.(coalescedListen); ok && ran == mine {
			return shared, nil
		}
		// A listen sent without a time gets the server's time, which can differ between copies
		// of one request: it isn't submitted again, as before, so that no copy is saved twice.
		// The ListenBrainz API requires listened_at for a scrobble, and players such as
		// Navidrome send it.
		if mine.listenedAt == 0 {
			return shared, nil
		}
	}
	return shared, errCoalescedBusy
}
