package handlers

import (
	"net/http"
	"strconv"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/utils"
)

const (
	defaultMissingImagesLimit = 50
	maxMissingImagesLimit     = 200
)

type MissingImagesResponse struct {
	Type  string                `json:"type"`
	Total int64                 `json:"total"`
	Items []db.MissingImageItem `json:"items"`
}

// MissingImagesHandler lists the albums (type=album) or artists (type=artist) that have no image,
// most played first.
func MissingImagesHandler(store interface {
	db.AlbumStore
	db.ArtistStore
}) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		limit := defaultMissingImagesLimit
		if v, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && v > 0 {
			limit = min(v, maxMissingImagesLimit)
		}

		var items []db.MissingImageItem
		var total int64
		var err error
		itemType := r.URL.Query().Get("type")
		switch itemType {
		case "album":
			items, total, err = store.AlbumsMissingImages(ctx, limit)
		case "artist":
			items, total, err = store.ArtistsMissingImages(ctx, limit)
		default:
			utils.WriteError(w, "type must be album or artist", http.StatusBadRequest)
			return
		}
		if err != nil {
			l.Err(err).Msg("MissingImagesHandler: Failed to list items without images")
			utils.WriteError(w, "failed to list items without images", http.StatusInternalServerError)
			return
		}

		utils.WriteJSON(w, http.StatusOK, MissingImagesResponse{Type: itemType, Total: total, Items: items})
	}
}
