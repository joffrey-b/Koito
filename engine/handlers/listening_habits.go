package handlers

import (
	"fmt"
	"net/http"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/memkv"
	"github.com/gabehf/koito/internal/utils"
)

// listeningHabitsCacheTTL bounds how stale cached habits can be. Computing them for a long period
// reads every listen of it (about 0.6 s for 300,000 listens), so results are cached briefly.
const listeningHabitsCacheTTL = 10 * time.Minute

// ListeningHabitsHandler returns the listening of a timeframe, given with the usual timeframe
// parameters (see TimeframeFromRequest), split by local hour of the day and day of the week.
func ListeningHabitsHandler(store db.ListenStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		tf := TimeframeFromRequest(r)
		// The timezone and week start come from cookies or server settings, not only from the
		// query, so they are part of the key.
		cacheKey := fmt.Sprintf("listening_habits_%s_%s_%d", r.URL.Query().Encode(), tf.Timezone.String(), tf.WeekStartDay)
		if cached, ok := memkv.Store.Get(cacheKey); ok {
			if habits, ok := cached.(*db.ListeningHabits); ok {
				utils.WriteJSON(w, http.StatusOK, habits)
				return
			}
		}

		habits, err := store.GetListeningHabits(ctx, tf)
		if err != nil {
			l.Err(err).Msg("ListeningHabitsHandler: Failed to get listening habits")
			utils.WriteError(w, "failed to get listening habits", http.StatusInternalServerError)
			return
		}
		memkv.Store.Set(cacheKey, habits, listeningHabitsCacheTTL)
		utils.WriteJSON(w, http.StatusOK, habits)
	}
}
