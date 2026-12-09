package handlers

import (
	"net/http"

	"github.com/gabehf/koito/internal/catalog"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/utils"
)

const (
	// quickRepeatGap is the gap, in seconds, under which a listen of the same track as the listen
	// before it counts as that play logged twice.
	quickRepeatGap = 10
	// maxQuickRepeats is the most repeats listed at once.
	maxQuickRepeats = 200
)

type DuplicatesResponse struct {
	catalog.Duplicates
	Repeats      []db.QuickRepeat `json:"repeats"`       // the first maxQuickRepeats, oldest first
	RepeatsTotal int              `json:"repeats_total"` // all of them
}

// DuplicatesHandler lists the artists, albums and tracks that are most likely duplicates (see
// catalog.FindDuplicates), and the listens of the same track logged again within seconds.
func DuplicatesHandler(store db.DuplicateStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)
		fail := func(err error) {
			l.Err(err).Msg("DuplicatesHandler: Failed to look for duplicates")
			utils.WriteError(w, "failed to look for duplicates", http.StatusInternalServerError)
		}

		artists, err := store.GetListenedArtists(ctx)
		if err != nil {
			fail(err)
			return
		}
		albums, err := store.GetListenedAlbums(ctx)
		if err != nil {
			fail(err)
			return
		}
		tracks, err := store.GetListenedTracks(ctx)
		if err != nil {
			fail(err)
			return
		}
		repeats, err := store.GetQuickRepeats(ctx, quickRepeatGap)
		if err != nil {
			fail(err)
			return
		}

		resp := DuplicatesResponse{
			Duplicates:   catalog.FindDuplicates(artists, albums, tracks),
			Repeats:      repeats,
			RepeatsTotal: len(repeats),
		}
		if len(resp.Repeats) > maxQuickRepeats {
			resp.Repeats = resp.Repeats[:maxQuickRepeats]
		}
		if resp.Repeats == nil {
			resp.Repeats = []db.QuickRepeat{}
		}
		utils.WriteJSON(w, http.StatusOK, resp)
	}
}
