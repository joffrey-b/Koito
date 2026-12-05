package summary

import (
	"context"
	"fmt"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
)

// MonthListening is how much was listened to in one month of a yearly summary, and the month's
// most played artist.
type MonthListening struct {
	Month     int            `json:"month"` // 1 to 12
	Listens   int64          `json:"listens"`
	Seconds   int64          `json:"seconds"`              // sum of the listened tracks' durations
	TopArtist *models.Artist `json:"top_artist,omitempty"` // ListenCount is for the month
}

// addMonths fills in the twelve months of a yearly summary. Each month goes through the same
// queries as a monthly summary, so its boundaries follow the summary's timezone and its top
// artist matches that month's Rewind.
func addMonths(ctx context.Context, store summaryStore, timeframe db.Timeframe, summary *Summary) error {
	if !isCalendarSummary(timeframe) || timeframe.Month != 0 {
		return nil
	}
	months := make([]MonthListening, 0, 12)
	for m := 1; m <= 12; m++ {
		month := db.Timeframe{Year: timeframe.Year, Month: m, Timezone: timeframe.Timezone}
		listens, err := store.CountListens(ctx, month)
		if err != nil {
			return fmt.Errorf("addMonths: %w", err)
		}
		item := MonthListening{Month: m, Listens: listens}
		if listens > 0 {
			if item.Seconds, err = store.CountTimeListened(ctx, month); err != nil {
				return fmt.Errorf("addMonths: %w", err)
			}
			top, err := store.GetTopArtistsPaginated(ctx, db.GetItemsOpts{Page: 1, Limit: 1, Timeframe: month})
			if err != nil {
				return fmt.Errorf("addMonths: %w", err)
			}
			if len(top.Items) > 0 {
				item.TopArtist = top.Items[0].Item
			}
		}
		months = append(months, item)
	}
	summary.Months = months
	return nil
}
