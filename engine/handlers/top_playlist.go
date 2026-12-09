package handlers

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gabehf/koito/internal/cfg"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/playlist"
	"github.com/gabehf/koito/internal/utils"
)

// topPlaylistParams are the period, the number of songs and the name of a playlist of top tracks,
// from the query string (preview) or the body (creation).
type topPlaylistParams struct {
	Year  int    `json:"year"`
	Month int    `json:"month"` // 0 for the whole year
	Songs int    `json:"songs"`
	Name  string `json:"name"`
	// The previewed songs, by ID: the playlist is made only if they are still the same.
	Expect []string `json:"expect"`
}

func (p topPlaylistParams) request(r *http.Request) (playlist.Request, error) {
	if p.Year < 1 || p.Year > 9999 {
		return playlist.Request{}, errors.New("year is invalid or missing")
	}
	if p.Month < 0 || p.Month > 12 {
		return playlist.Request{}, errors.New("month must be between 1 and 12")
	}
	period := strconv.Itoa(p.Year)
	if p.Month > 0 {
		period = time.Month(p.Month).String() + " " + period
	}
	return playlist.Request{
		Timeframe: db.Timeframe{Year: p.Year, Month: p.Month, Timezone: parseTZ(r)},
		Period:    period,
		Songs:     p.Songs,
		Name:      strings.TrimSpace(p.Name),
		Expect:    p.Expect,
	}, nil
}

// writeUnavailable explains why playlists can't be made: no Subsonic server configured, or
// parameters playlists can't use.
func writeUnavailable(w http.ResponseWriter) {
	msg := "playlists need a Subsonic server: set KOITO_SUBSONIC_URL and KOITO_SUBSONIC_PARAMS"
	if cfg.SubsonicEnabled() {
		msg = "KOITO_SUBSONIC_PARAMS can't be used for playlists: it needs u=<user>&t=<token>&s=<salt>"
	}
	utils.WriteError(w, msg, http.StatusServiceUnavailable)
}

// writePlaylistError answers with a message the user can act on: what was wrong with the request,
// or what the Subsonic server answered.
func writePlaylistError(w http.ResponseWriter, r *http.Request, err error) {
	var invalid *playlist.InvalidError
	var server *playlist.ServerError
	switch {
	case errors.As(err, &invalid):
		utils.WriteError(w, invalid.Message, http.StatusBadRequest)
	case errors.As(err, &server):
		logger.FromContext(r.Context()).Err(err).Msg("Playlist: Subsonic server error")
		utils.WriteError(w, "The Subsonic server: "+server.Message, http.StatusBadGateway)
	default:
		logger.FromContext(r.Context()).Err(err).Msg("Playlist: failed")
		utils.WriteError(w, "the playlist couldn't be made", http.StatusInternalServerError)
	}
}

// TopPlaylistPreviewHandler shows the songs a playlist of a year's or a month's top tracks would
// hold (year, month, songs and name in the query string), without changing anything.
func TopPlaylistPreviewHandler(store playlist.Store, svc *playlist.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if svc == nil {
			writeUnavailable(w)
			return
		}
		q := r.URL.Query()
		params := topPlaylistParams{Name: q.Get("name")}
		params.Year, _ = strconv.Atoi(q.Get("year"))
		params.Month, _ = strconv.Atoi(q.Get("month"))
		params.Songs, _ = strconv.Atoi(q.Get("songs"))
		req, err := params.request(r)
		if err != nil {
			utils.WriteError(w, err.Error(), http.StatusBadRequest)
			return
		}
		plan, err := svc.Plan(r.Context(), store, req)
		if err != nil {
			writePlaylistError(w, r, err)
			return
		}
		utils.WriteJSON(w, http.StatusOK, plan)
	}
}

// CreateTopPlaylistHandler makes the playlist of a year's or a month's top tracks on the Subsonic
// server, or gives the user's playlist with that name these songs instead.
func CreateTopPlaylistHandler(store playlist.Store, svc *playlist.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if svc == nil {
			writeUnavailable(w)
			return
		}
		params, err := utils.DecodeBody[topPlaylistParams](r)
		if err != nil {
			utils.WriteError(w, "invalid request body", http.StatusBadRequest)
			return
		}
		req, err := params.request(r)
		if err != nil {
			utils.WriteError(w, err.Error(), http.StatusBadRequest)
			return
		}
		res, err := svc.Create(r.Context(), store, req)
		if err != nil {
			writePlaylistError(w, r, err)
			return
		}
		utils.WriteJSON(w, http.StatusOK, res)
	}
}
