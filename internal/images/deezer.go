package images

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/gabehf/koito/internal/cfg"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/utils"
	"github.com/gabehf/koito/queue"
)

type DeezerClient struct {
	url          string
	userAgent    string
	requestQueue *queue.RequestQueue
}

type DeezerAlbumResponse struct {
	Data []DeezerAlbum `json:"data"`
}
type DeezerAlbum struct {
	Title    string `json:"title"`
	CoverXL  string `json:"cover_xl"`
	CoverSm  string `json:"cover_small"`
	CoverMd  string `json:"cover_medium"`
	CoverBig string `json:"cover_big"`
}
type DeezerArtistResponse struct {
	Data []DeezerArtist `json:"data"`
}
type DeezerArtist struct {
	Name       string `json:"name"`
	PictureXL  string `json:"picture_xl"`
	PictureSm  string `json:"picture_small"`
	PictureMd  string `json:"picture_medium"`
	PictureBig string `json:"picture_big"`
}

const (
	deezerBaseUrl       = "https://api.deezer.com"
	albumImageEndpoint  = "/search/album?q=%s"
	artistImageEndpoint = "/search/artist?q=%s"
	trackByISRCEndpoint = "/track/isrc:%s"
)

// ErrDeezerDisabled is returned by Deezer lookups when Deezer is disabled (KOITO_DISABLE_DEEZER).
var ErrDeezerDisabled = errors.New("deezer is disabled")

// ErrTrackNotFound is returned when Deezer has no track with the given ISRC.
var ErrTrackNotFound = errors.New("track not found")

type deezerTrack struct {
	Duration int `json:"duration"` // seconds
	Error    *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// TrackLength returns the length, in seconds, of the Deezer track with the given ISRC.
func (c *DeezerClient) TrackLength(ctx context.Context, isrc string) (int, error) {
	resp := new(deezerTrack)
	if err := c.getEntity(ctx, fmt.Sprintf(trackByISRCEndpoint, url.PathEscape(isrc)), resp); err != nil {
		return 0, fmt.Errorf("TrackLength: %w", err)
	}
	if resp.Error != nil {
		if resp.Error.Code == 800 { // "no data"
			return 0, ErrTrackNotFound
		}
		return 0, fmt.Errorf("TrackLength: Deezer error %d: %s", resp.Error.Code, resp.Error.Message)
	}
	if resp.Duration <= 0 {
		return 0, ErrTrackNotFound
	}
	return resp.Duration, nil
}

// DeezerTrackLength returns the length, in seconds, of the track with the given ISRC on Deezer. It
// returns ErrDeezerDisabled when Deezer is disabled, and ErrTrackNotFound when Deezer doesn't have
// the track.
func DeezerTrackLength(ctx context.Context, isrc string) (int, error) {
	if !imgsrc.deezerEnabled || imgsrc.deezerC == nil {
		return 0, ErrDeezerDisabled
	}
	return imgsrc.deezerC.TrackLength(ctx, isrc)
}

func NewDeezerClient() *DeezerClient {
	ret := new(DeezerClient)
	ret.url = deezerBaseUrl
	ret.userAgent = cfg.UserAgent()
	ret.requestQueue = queue.NewRequestQueue(5, 5)
	return ret
}

func (c *DeezerClient) Shutdown() {
	c.requestQueue.Shutdown()
}

func (c *DeezerClient) queue(ctx context.Context, req *http.Request) ([]byte, error) {
	l := logger.FromContext(ctx)
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Accept", "application/json")

	resultChan := c.requestQueue.Enqueue(func(client *http.Client, done chan<- queue.RequestResult) {
		resp, err := client.Do(req)
		if err != nil {
			l.Debug().Err(err).Str("url", req.RequestURI).Msg("Failed to contact ImageSrc")
			done <- queue.RequestResult{Err: err}
			return
		} else if resp.StatusCode >= 300 || resp.StatusCode < 200 {
			err = fmt.Errorf("received non-ok status from Deezer: %s", resp.Status)
			done <- queue.RequestResult{Body: nil, Err: err}
		}
		defer resp.Body.Close()

		body, err := io.ReadAll(resp.Body)
		done <- queue.RequestResult{Body: body, Err: err}
	})

	result := <-resultChan
	return result.Body, result.Err
}

func (c *DeezerClient) getEntity(ctx context.Context, endpoint string, result any) error {
	l := logger.FromContext(ctx)
	url := deezerBaseUrl + endpoint
	l.Debug().Msgf("Sending request to ImageSrc: GET %s", url)
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return fmt.Errorf("getEntity: %w", err)
	}
	l.Debug().Msg("Adding ImageSrc request to queue")
	body, err := c.queue(ctx, req)
	if err != nil {
		l.Err(err).Msg("Deezer request failed")
		return fmt.Errorf("getEntity: %w", err)
	}

	err = json.Unmarshal(body, result)
	if err != nil {
		l.Err(err).Msg("Failed to unmarshal Deezer response")
		return fmt.Errorf("getEntity: %w", err)
	}

	return nil
}

// isDeezerPlaceholder reports whether a Deezer image URL is the generic placeholder Deezer returns
// for an artist or album that has no picture. Its path has an empty image hash, e.g.
// https://cdn-images.dzcdn.net/images/artist//1000x1000-000000-80-0-0.jpg
func isDeezerPlaceholder(imgURL string) bool {
	return imgURL == "" ||
		strings.Contains(imgURL, "/images/artist//") ||
		strings.Contains(imgURL, "/images/cover//")
}

// albumEditionSuffix matches one trailing edition or format qualifier, such as "(EP)",
// "[Deluxe Edition]", "(Remastered 2011)" or " - Single". Streaming services add these to, or drop
// them from, album titles inconsistently, which makes exact title matches fail.
var albumEditionSuffix = regexp.MustCompile(
	`(?i)\s*(?:[(\[][^()\[\]]*\b(?:ep|single|deluxe|edition|remaster|remastered|anniversary|expanded|bonus|reissue|explicit)\b[^()\[\]]*[)\]]|-\s*(?:ep|single))\s*$`,
)

// cleanAlbumTitle removes trailing edition qualifiers from an album title, so that
// "Pure American Metal (EP)" can be matched against "Pure American Metal". A title that would
// become empty is returned unchanged.
func cleanAlbumTitle(title string) string {
	cleaned := strings.TrimSpace(title)
	for {
		next := strings.TrimSpace(albumEditionSuffix.ReplaceAllString(cleaned, ""))
		if next == cleaned || next == "" {
			return cleaned
		}
		cleaned = next
	}
}

// deezerAlbumQuery builds an advanced search for an artist's album. Deezer needs a space between
// the fields: written as artist:"…"album:"…", the search returns nothing. A double quote would end
// a field early, so double quotes are replaced in the values.
func deezerAlbumQuery(artist, album string) string {
	clean := func(s string) string { return strings.TrimSpace(strings.ReplaceAll(s, `"`, " ")) }
	return fmt.Sprintf(`artist:"%s" album:"%s"`, clean(artist), clean(album))
}

// findAlbumCover returns the cover of the first album titled title, ignoring case and skipping
// Deezer placeholders. With ignoreEdition, edition qualifiers are removed from the candidates'
// titles before comparing, and title is expected to be cleaned already.
func findAlbumCover(albums []DeezerAlbum, title string, ignoreEdition bool) string {
	for _, v := range albums {
		candidate := v.Title
		if ignoreEdition {
			candidate = cleanAlbumTitle(candidate)
		}
		if strings.EqualFold(candidate, title) && !isDeezerPlaceholder(v.CoverXL) {
			return v.CoverXL
		}
	}
	return ""
}

// pickAlbumCover chooses a cover among the results of an album search: an exact title match first
// and then, when the search was restricted to the album's artist, a match ignoring edition
// qualifiers on both sides, so "Abbey Road" matches "Abbey Road (Remastered 2009)" and the
// reverse. A search by title alone only accepts exact matches, as its results can be anyone's.
func pickAlbumCover(albums []DeezerAlbum, title string, sameArtist bool) string {
	if img := findAlbumCover(albums, title, false); img != "" || !sameArtist {
		return img
	}
	return findAlbumCover(albums, cleanAlbumTitle(title), true)
}

// GetArtistImages returns the picture of the first Deezer artist whose name matches one of the
// aliases. Deezer's placeholder picture, served for artists without one, counts as no picture.
// When the best match by name has no picture, other artists of the same name are not tried: they
// are likely different artists, and a wrong picture is worse than none, as it is never replaced.
func (c *DeezerClient) GetArtistImages(ctx context.Context, aliases []string) (string, error) {
	l := logger.FromContext(ctx)

	aliasesUniq := utils.UniqueIgnoringCase(aliases)
	aliasesAscii := utils.RemoveNonAscii(aliasesUniq)

	// Deezer very often uses romanized names for foreign artists, so check those first
	for _, a := range slices.Concat(aliasesAscii, utils.RemoveInBoth(aliasesUniq, aliasesAscii)) {
		resp := new(DeezerArtistResponse)
		err := c.getEntity(ctx, fmt.Sprintf(artistImageEndpoint, url.QueryEscape(a)), resp)
		if err != nil {
			return "", fmt.Errorf("GetArtistImages: %w", err)
		}
		for _, v := range resp.Data {
			if !strings.EqualFold(v.Name, a) {
				continue
			}
			if isDeezerPlaceholder(v.PictureXL) {
				l.Debug().Msgf("Deezer has no picture for artist %s", a)
				break
			}
			l.Debug().Msgf("Found artist images for %s: %v", a, v.PictureXL)
			return v.PictureXL, nil
		}
	}
	return "", fmt.Errorf("GetArtistImages: %w", ErrImageNotFound)
}

// GetAlbumImages looks for an album cover on Deezer, from the most to the least specific search:
//  1. each artist with the album title;
//  2. each artist with the album title stripped of edition qualifiers such as "(EP)", as Deezer
//     often finds nothing for a title with a qualifier it doesn't use;
//  3. the album title alone, accepting only an exact title.
func (c *DeezerClient) GetAlbumImages(ctx context.Context, artists []string, album string) (string, error) {
	l := logger.FromContext(ctx)
	l.Debug().Msgf("Finding album image for %s from artist(s) %v", album, artists)

	search := func(query, title string, sameArtist bool) (string, error) {
		resp := new(DeezerAlbumResponse)
		if err := c.getEntity(ctx, fmt.Sprintf(albumImageEndpoint, url.QueryEscape(query)), resp); err != nil {
			return "", fmt.Errorf("GetAlbumImages: %w", err)
		}
		img := pickAlbumCover(resp.Data, title, sameArtist)
		if img != "" {
			l.Debug().Msgf("Found album images for %s: %v", album, img)
		}
		return img, nil
	}

	for _, artist := range artists {
		if img, err := search(deezerAlbumQuery(artist, album), album, true); err != nil || img != "" {
			return img, err
		}
	}

	if cleaned := cleanAlbumTitle(album); !strings.EqualFold(cleaned, album) {
		for _, artist := range artists {
			if img, err := search(deezerAlbumQuery(artist, cleaned), cleaned, true); err != nil || img != "" {
				return img, err
			}
		}
	}

	if img, err := search(album, album, false); err != nil || img != "" {
		return img, err
	}

	return "", fmt.Errorf("GetAlbumImages: %w", ErrImageNotFound)
}
