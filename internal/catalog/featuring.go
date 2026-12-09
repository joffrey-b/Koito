package catalog

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/models"
	"github.com/gabehf/koito/internal/utils"
	"github.com/google/uuid"
)

// matchTrackIgnoringFeaturing finds the track a listen belongs to when its title or artists differ
// from the track's only by how a featured artist is credited, as after a library is re-tagged:
// "Kundalini (Ft. The Pretty Wild)" by Deadlands is "Kundalini" by Deadlands and The Pretty Wild,
// on the same album.
//
// It looks at the album's tracks by the listen's main artist, for the one whose title is the same
// once featuring credits are set aside, and whose featured artists (in its title or among its
// artists) agree with the listen's: one side names all the other does, or more. "Jet Lag (Ft.
// Marie-Mai)" and "Jet Lag" by Simple Plan and Natasha Bedingfield are different versions. A track
// naming exactly the listen's featured artists is preferred; nothing is matched when the choice is
// still open, or when the MusicBrainz recordings differ.
//
// A listen title naming a featured artist is kept as another name of the track, and becomes its
// main name when the track's credits no one, as the newer and more complete name. The listen's
// other artists are credited on the track when its title names them. Returns nil when no track
// matches. A failure to record names or artists only logs: the listen is never lost over it.
func matchTrackIgnoringFeaturing(ctx context.Context, d db.TrackStore, opts AssociateTrackOpts) (*models.Track, error) {
	l := logger.FromContext(ctx)
	name := strings.TrimSpace(opts.TrackName)
	base, titleFeatured := utils.SplitFeaturing(name)
	listenFeatured := featuredSet(titleFeatured, opts.ArtistNames, 1)

	candidates, err := d.TracksByReleaseAndArtist(ctx, opts.AlbumID, opts.ArtistIDs[0])
	if err != nil {
		return nil, fmt.Errorf("matchTrackIgnoringFeaturing: %w", err)
	}
	// The candidates whose featured artists agree with the listen's; one naming exactly the same
	// ones is preferred to one naming only some, or none.
	var fits, same []*models.Track
	titleCredits := map[int32][]string{}
	for _, c := range candidates {
		cBase, cTitleFeatured := utils.SplitFeaturing(c.Title)
		if !strings.EqualFold(cBase, base) {
			continue
		}
		if opts.TrackMbzID != uuid.Nil && c.MbzID != nil && *c.MbzID != uuid.Nil && *c.MbzID != opts.TrackMbzID {
			continue // another recording
		}
		var others []string
		for _, a := range c.Artists {
			if a.ID != opts.ArtistIDs[0] {
				others = append(others, a.Name)
			}
		}
		cFeatured := featuredSet(cTitleFeatured, others, 0)
		if !compatibleCredits(listenFeatured, cFeatured) {
			continue // other featured artists: another version
		}
		titleCredits[c.ID] = cTitleFeatured
		fits = append(fits, c)
		if len(cFeatured) == len(listenFeatured) && compatibleCredits(cFeatured, listenFeatured) {
			same = append(same, c)
		}
	}
	var match *models.Track
	switch {
	case len(same) == 1:
		match = same[0]
	case len(same) == 0 && len(fits) == 1:
		match = fits[0]
	case len(fits) > 1:
		l.Debug().Msgf("matchTrackIgnoringFeaturing: several tracks could be '%s'; none is chosen", name)
	}
	if match == nil {
		return nil, nil
	}

	// A title naming a featured artist is kept as another name of the track, and becomes its
	// main name when the track's doesn't credit anyone. A bare title isn't kept: it would send
	// later listens to this version even once another one exists.
	confirmed := titleCredits[match.ID]
	if len(titleFeatured) > 0 && !strings.EqualFold(match.Title, name) {
		if err := d.SaveTrackAliases(ctx, match.ID, []string{name}, "Listen"); err != nil {
			l.Warn().Err(err).Msgf("matchTrackIgnoringFeaturing: could not keep '%s' as a name of '%s'", name, match.Title)
		} else if len(confirmed) == 0 {
			if err := d.SetPrimaryTrackAlias(ctx, match.ID, name); err != nil {
				l.Warn().Err(err).Msgf("matchTrackIgnoringFeaturing: could not rename '%s' to '%s'", match.Title, name)
			} else {
				confirmed = titleFeatured
			}
		}
	}
	// The listen's other artists are credited on the track (and its album) when its title names
	// them; otherwise they may belong to another version.
	var add []int32
	for i, id := range opts.ArtistIDs {
		if i == 0 || i >= len(opts.ArtistNames) || slices.ContainsFunc(match.Artists, func(a models.SimpleArtist) bool { return a.ID == id }) {
			continue
		}
		names := utils.SplitCreditNames(opts.ArtistNames[i])
		if len(names) > 0 && !slices.ContainsFunc(names, func(n string) bool { return !slices.Contains(confirmed, n) }) {
			add = append(add, id)
		}
	}
	if len(add) > 0 {
		if err := d.AddArtistsToTrack(ctx, db.AddArtistsToTrackOpts{TrackID: match.ID, ArtistIDs: add}); err != nil {
			l.Warn().Err(err).Msgf("matchTrackIgnoringFeaturing: could not add the listen's artists to '%s'", match.Title)
		} else if err := d.AddArtistsToAlbum(ctx, db.AddArtistsToAlbumOpts{AlbumID: opts.AlbumID, ArtistIDs: add}); err != nil {
			l.Warn().Err(err).Msgf("matchTrackIgnoringFeaturing: could not credit the listen's artists on the album")
		}
	}
	l.Info().Msgf("Track '%s' recognised as '%s' (same song, featured artist aside)", name, match.Title)
	return d.GetTrack(ctx, db.GetTrackOpts{ID: match.ID})
}

// featuredSet gathers the featured artists a title credits and the artist names from index skip on
// (the main artist excluded), split and in lower case.
func featuredSet(titleFeatured []string, artistNames []string, skip int) map[string]bool {
	set := map[string]bool{}
	for _, n := range titleFeatured {
		set[n] = true
	}
	for i, a := range artistNames {
		if i < skip {
			continue
		}
		for _, n := range utils.SplitCreditNames(a) {
			set[n] = true
		}
	}
	return set
}

// compatibleCredits tells whether two sets of featured artists can be the same version of a song:
// one contains the other (an empty set, no featured artist named, agrees with any).
func compatibleCredits(a, b map[string]bool) bool {
	within := func(x, y map[string]bool) bool {
		for n := range x {
			if !y[n] {
				return false
			}
		}
		return true
	}
	return within(a, b) || within(b, a)
}
