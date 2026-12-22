// package imagesrc defines interfaces for album and artist image providers
package images

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gabehf/koito/internal/logger"
	"github.com/google/uuid"
)

type ImageSource struct {
	deezerEnabled   bool
	deezerC         *DeezerClient
	subsonicEnabled bool
	subsonicC       *SubsonicClient
	lastfmEnabled   bool
	lastfmC         *LastFMClient
	caaEnabled      bool
}
type ImageSourceOpts struct {
	UserAgent      string
	EnableCAA      bool
	EnableDeezer   bool
	EnableSubsonic bool
	EnableLastFM   bool
}

var once sync.Once
var imgsrc ImageSource

// ErrImageNotFound means a source was searched and had no image. Any other error from a lookup
// means a source could not be searched, for example because it was unreachable or rate limited.
var ErrImageNotFound = errors.New("image not found")

type ArtistImageOpts struct {
	Aliases []string
	MBID    uuid.UUID // optional
}

type AlbumImageOpts struct {
	Artists           []string
	Album             string
	ReleaseMbzID      uuid.UUID // optional
	ReleaseGroupMbzID uuid.UUID // optional
}

const caaBaseUrl = "https://coverartarchive.org"

// all functions are no-op if no providers are enabled
func Initialize(opts ImageSourceOpts) {
	once.Do(func() {
		if opts.EnableCAA {
			imgsrc.caaEnabled = true
		}
		if opts.EnableDeezer {
			imgsrc.deezerEnabled = true
			imgsrc.deezerC = NewDeezerClient()
		}
		if opts.EnableSubsonic {
			imgsrc.subsonicEnabled = true
			imgsrc.subsonicC = NewSubsonicClient()
		}
		if opts.EnableLastFM {
			imgsrc.lastfmEnabled = true
			imgsrc.lastfmC = NewLastFMClient()
		}
	})
}

func Shutdown() {
	imgsrc.deezerC.Shutdown()
}

func GetArtistImage(ctx context.Context, opts ArtistImageOpts) (string, error) {
	l := logger.FromContext(ctx)
	if !imgsrc.deezerEnabled && !imgsrc.subsonicEnabled && !imgsrc.lastfmEnabled {
		l.Warn().Msg("GetArtistImage: No image providers are enabled")
		return "", nil
	}
	if len(opts.Aliases) == 0 {
		return "", nil
	}
	// When nothing is found, a Deezer failure is returned so callers can tell it from a miss.
	// Subsonic and Last.fm don't distinguish the two, so their errors count as misses.
	var sourceErr error
	if imgsrc.subsonicEnabled {
		img, err := imgsrc.subsonicC.GetArtistImage(ctx, opts.MBID, opts.Aliases[0])
		if err != nil {
			l.Debug().Err(err).Msg("GetArtistImage: Could not find artist image from Subsonic")
		} else if img != "" {
			return img, nil
		}
	} else {
		l.Debug().Msg("GetArtistImage: Subsonic image fetching is disabled")
	}
	if imgsrc.deezerEnabled {
		img, err := imgsrc.deezerC.GetArtistImages(ctx, opts.Aliases)
		if err != nil {
			l.Debug().Err(err).Msg("GetArtistImage: Could not find artist image from Deezer")
			if !errors.Is(err, ErrImageNotFound) {
				sourceErr = err
			}
		} else if img != "" {
			return img, nil
		}
	} else {
		l.Debug().Msg("GetArtistImage: Deezer image fetching is disabled")
	}
	if imgsrc.lastfmEnabled {
		img, err := imgsrc.lastfmC.GetArtistImage(ctx, opts.MBID, opts.Aliases[0])
		if err != nil {
			l.Debug().Err(err).Msg("GetArtistImage: Could not find artist image from LastFM")
		} else if img != "" {
			return img, nil
		}
	} else {
		l.Debug().Msg("GetArtistImage: LastFM image fetching is disabled")
	}
	return "", sourceErr
}

var caaClient = &http.Client{Timeout: 10 * time.Second}

// caaHasImage reports whether the Cover Art Archive serves an image at url.
func caaHasImage(ctx context.Context, url string) bool {
	l := logger.FromContext(ctx)
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, url, nil)
	if err != nil {
		l.Debug().Err(err).Str("url", url).Msg("GetAlbumImage: Could not build CoverArtArchive request")
		return false
	}
	resp, err := caaClient.Do(req)
	if err != nil {
		l.Debug().Err(err).Str("url", url).Msg("GetAlbumImage: Could not reach CoverArtArchive")
		return false
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		l.Debug().Int("status", resp.StatusCode).Str("url", url).Msg("GetAlbumImage: Got non-OK response from CoverArtArchive")
		return false
	}
	return true
}

func GetAlbumImage(ctx context.Context, opts AlbumImageOpts) (string, error) {
	l := logger.FromContext(ctx)
	// Subsonic and Last.fm search by artist name, so they are skipped for an album with no artist.
	hasArtist := len(opts.Artists) > 0
	if imgsrc.subsonicEnabled && hasArtist {
		img, err := imgsrc.subsonicC.GetAlbumImage(ctx, opts.ReleaseMbzID, opts.Artists[0], opts.Album)
		if err != nil {
			l.Debug().Err(err).Msg("GetAlbumImage: Could not find artist image from Subsonic")
		}
		if img != "" {
			return img, nil
		}
		l.Debug().Msg("Could not find album cover from Subsonic")
	}
	if imgsrc.caaEnabled {
		l.Debug().Msg("Attempting to find album image from CoverArtArchive")
		if opts.ReleaseMbzID != uuid.Nil {
			url := fmt.Sprintf(caaBaseUrl+"/release/%s/front", opts.ReleaseMbzID.String())
			if caaHasImage(ctx, url) {
				return url, nil
			}
		}
		if opts.ReleaseGroupMbzID != uuid.Nil {
			url := fmt.Sprintf(caaBaseUrl+"/release-group/%s/front", opts.ReleaseGroupMbzID.String())
			if caaHasImage(ctx, url) {
				return url, nil
			}
		}
	}
	if imgsrc.lastfmEnabled && hasArtist {
		img, err := imgsrc.lastfmC.GetAlbumImage(ctx, opts.ReleaseMbzID, opts.Artists[0], opts.Album)
		if err != nil {
			l.Debug().Err(err).Msg("GetAlbumImage: Could not find artist image from Subsonic")
		}
		if img != "" {
			return img, nil
		}
		l.Debug().Msg("Could not find album cover from Subsonic")
	}
	if imgsrc.deezerEnabled {
		l.Debug().Msg("Attempting to find album image from Deezer")
		img, err := imgsrc.deezerC.GetAlbumImages(ctx, opts.Artists, opts.Album)
		if err != nil {
			l.Debug().Err(err).Msg("GetAlbumImage: Could not find artist image from Deezer")
			return "", err
		}
		return img, nil
	}
	l.Warn().Msg("GetAlbumImage: No image providers are enabled")
	return "", nil
}

// ValidateImageURL checks if the URL points to a valid image by performing a HEAD request.
// validateClient checks image URLs with a time limit, so that a source that never answers doesn't
// hold the requests waiting for it.
var validateClient = &http.Client{Timeout: 15 * time.Second}

func ValidateImageURL(url string) error {
	resp, err := validateClient.Head(url)
	if err != nil {
		return fmt.Errorf("ValidateImageURL: http.Head: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("ValidateImageURL: HEAD request failed, status code: %d", resp.StatusCode)
	}

	contentType := resp.Header.Get("Content-Type")
	if !strings.HasPrefix(contentType, "image/") {
		return fmt.Errorf("ValidateImageURL: URL does not point to an image, content type: %s", contentType)
	}

	return nil
}
