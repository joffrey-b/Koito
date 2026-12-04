package handlers

import (
	"errors"
	"net/http"

	"github.com/gabehf/koito/imagecache"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/images"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/utils"
	"github.com/google/uuid"
	"github.com/rs/zerolog"
)

// RefetchAlbumImageHandler searches the enabled image sources again for an album's cover and,
// when one is found, makes it the album's image, replacing the current one.
func RefetchAlbumImageHandler(store db.AlbumStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		albumID, err := utils.ParseIDParam(r, "id")
		if err != nil {
			utils.WriteError(w, "invalid album id", http.StatusBadRequest)
			return
		}

		album, err := store.GetAlbum(ctx, db.GetAlbumOpts{ID: albumID})
		if errors.Is(err, db.ErrNotFound) {
			utils.WriteError(w, "album not found", http.StatusNotFound)
			return
		} else if err != nil {
			l.Err(err).Msg("RefetchAlbumImageHandler: Failed to get album")
			utils.WriteError(w, "failed to get album", http.StatusInternalServerError)
			return
		}

		var releaseMbzID uuid.UUID
		if album.MbzID != nil {
			releaseMbzID = *album.MbzID
		}
		imgURL, findErr := images.GetAlbumImage(ctx, images.AlbumImageOpts{
			Artists:      utils.FlattenSimpleArtistNames(album.Artists),
			Album:        album.Title,
			ReleaseMbzID: releaseMbzID,
		})

		applyRefetchedImage(w, l, "RefetchAlbumImageHandler", imgURL, findErr, func(id uuid.UUID, src string) error {
			return store.UpdateAlbum(ctx, db.UpdateAlbumOpts{ID: albumID, Image: id, ImageSrc: src})
		})
	}
}

// RefetchArtistImageHandler searches the enabled image sources again for an artist's picture and,
// when one is found, makes it the artist's image, replacing the current one.
func RefetchArtistImageHandler(store db.ArtistStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		artistID, err := utils.ParseIDParam(r, "id")
		if err != nil {
			utils.WriteError(w, "invalid artist id", http.StatusBadRequest)
			return
		}

		artist, err := store.GetArtist(ctx, db.GetArtistOpts{ID: artistID})
		if errors.Is(err, db.ErrNotFound) {
			utils.WriteError(w, "artist not found", http.StatusNotFound)
			return
		} else if err != nil {
			l.Err(err).Msg("RefetchArtistImageHandler: Failed to get artist")
			utils.WriteError(w, "failed to get artist", http.StatusInternalServerError)
			return
		}

		// The artist's name goes first: Subsonic and Last.fm only search the first alias.
		aliases := []string{artist.Name}
		if rows, err := store.GetAllArtistAliases(ctx, artistID); err == nil {
			aliases = utils.UniqueIgnoringCase(append(aliases, utils.FlattenAliases(rows)...))
		}
		var mbid uuid.UUID
		if artist.MbzID != nil {
			mbid = *artist.MbzID
		}
		imgURL, findErr := images.GetArtistImage(ctx, images.ArtistImageOpts{
			Aliases: aliases,
			MBID:    mbid,
		})

		applyRefetchedImage(w, l, "RefetchArtistImageHandler", imgURL, findErr, func(id uuid.UUID, src string) error {
			return store.UpdateArtist(ctx, db.UpdateArtistOpts{ID: artistID, Image: id, ImageSrc: src})
		})
	}
}

// applyRefetchedImage downloads the image found at imgURL and saves it as the item's image. The
// previous image file is not deleted here: PruneOrphanedImages removes it at the next startup once
// nothing refers to it, which avoids deleting a file that is still in use.
func applyRefetchedImage(
	w http.ResponseWriter,
	l *zerolog.Logger,
	caller string,
	imgURL string,
	findErr error,
	save func(id uuid.UUID, src string) error,
) {
	if imgURL == "" {
		if findErr != nil && !errors.Is(findErr, images.ErrImageNotFound) {
			// A source failed (unreachable, rate limited...): searching again later may succeed.
			l.Warn().Err(findErr).Msgf("%s: Image sources could not be searched", caller)
			utils.WriteError(w, "the image sources could not be searched, try again later", http.StatusBadGateway)
			return
		}
		l.Debug().AnErr("reason", findErr).Msgf("%s: No image found", caller)
		utils.WriteError(w, "no image was found in the enabled image sources", http.StatusNotFound)
		return
	}

	id := uuid.New()
	if err := imagecache.DownloadImage(id, imgURL); err != nil {
		l.Err(err).Str("url", imgURL).Msgf("%s: Failed to download image", caller)
		utils.WriteError(w, "an image was found but could not be downloaded", http.StatusBadGateway)
		return
	}

	if err := save(id, imgURL); err != nil {
		l.Err(err).Msgf("%s: Failed to save image", caller)
		if err := imagecache.DeleteImage(id); err != nil {
			l.Err(err).Msgf("%s: Failed to remove unused image file", caller)
		}
		utils.WriteError(w, "the image could not be saved", http.StatusInternalServerError)
		return
	}

	utils.WriteJSON(w, http.StatusOK, ReplaceImageResponse{Success: true, Image: id.String()})
}
