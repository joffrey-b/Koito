import { type RewindStats } from "api/api";
import RewindStatText from "./RewindStatText";
import { RewindTopItem } from "./RewindTopItem";
import RewindHighlights from "./RewindHighlights";
import RewindMonths from "./RewindMonths";
import ShareRewindModal from "./ShareRewindModal";
import PlaylistModal from "./PlaylistModal";
import { periodLabel } from "./rewindData";
import { useAppContext } from "~/providers/AppProvider";
import RewindStory from "./story/RewindStory";
import { useCallback, useEffect, useState } from "react";
import { ListMusic, Play, Share2 } from "lucide-react";
import {
  formatTimeListened,
  TIME_UNIT_HINT,
  timeUnitLabel,
  useTimeUnit,
} from "~/hooks/useTimeUnit";

interface Props {
  stats: RewindStats;
  includeTime?: boolean;
  // The period before this one, e.g. "January 2026" or "2025", for the comparison.
  previousLabel?: string;
  // The Rewind's year and month, for a playlist of its top songs.
  period?: { year: number; month?: number };
}

const numberFormatter = new Intl.NumberFormat();
const count = (n: number) => numberFormatter.format(n);

export default function Rewind(props: Props) {
  const [timeUnit, cycleTimeUnit] = useTimeUnit();
  const [shareOpen, setShareOpen] = useState(false);
  const [storyOpen, setStoryOpen] = useState(false);
  const [playlistOpen, setPlaylistOpen] = useState(false);
  const { user, playlistsEnabled } = useAppContext();
  const closeStory = useCallback(() => setStoryOpen(false), []);
  const shareFromStory = useCallback(() => {
    setStoryOpen(false);
    setShareOpen(true);
  }, []);
  // The page reuses this card when the period changes (e.g. with the browser's Back button): a
  // story of the previous period must not stay open over it.
  useEffect(() => setStoryOpen(false), [props.stats]);

  const artistimg = props.stats.top_artists[0]?.item.image;
  const albumimg = props.stats.top_albums[0]?.item.image;
  const trackimg = props.stats.top_tracks[0]?.item.image;
  if (
    !props.stats.top_artists[0] ||
    !props.stats.top_albums[0] ||
    !props.stats.top_tracks[0]
  ) {
    return <p>Not enough data exists to create a Rewind for this period :(</p>;
  }

  // Each top artist's most played song in the period.
  const favourites = new Map(
    (props.stats.favourite_tracks ?? []).map((f) => [f.artist_id, f.track]),
  );
  const favouriteNote = (artist: { id: number }, top: boolean) => {
    const track = favourites.get(artist.id);
    if (!track) return undefined;
    if (!top) return `favourite: ${track.title}`;
    const plays = `${count(track.listen_count)} play${track.listen_count === 1 ? "" : "s"}`;
    return `Favourite song: ${track.title} (${plays})`;
  };

  // Time in the top lists follows the same unit as the time listened below.
  const topItemTimeUnit = props.includeTime ? timeUnit : undefined;
  const timeListened = formatTimeListened(
    props.stats.minutes_listened,
    timeUnit,
  );
  const timeListenedLabel = timeUnitLabel(timeUnit, timeListened);

  return (
    <div className="flex flex-col gap-7 card pt-4 sm:pt-6 pb-8 sm:pb-12 px-4 sm:px-8 min-w-[350px]">
      <div className="w-full flex items-start justify-between gap-4 shrink-0 sm:pl-6">
        <span
          className="
            relative inline-block
            text-2xl md:text-4xl font-semibold
          "
        >
          <span
            className="
              absolute inset-0
              sm:-translate-x-6 translate-y-9 sm:translate-y-11
              bg-(--color-primary)
              z-0
              h-0.5
            "
            aria-hidden
          />
          <h5 className="mb-2">{props.stats.title}</h5>
        </span>
        <div className="flex items-center gap-4 mt-1 shrink-0">
          <button
            type="button"
            onClick={() => setStoryOpen(true)}
            title="Play as a story"
            className="flex items-center gap-1.5 text-sm text-(--color-fg-secondary) hover:text-(--color-fg) cursor-pointer"
          >
            <Play size={16} />
            Play
          </button>
          <button
            type="button"
            onClick={() => setShareOpen(true)}
            title="Share as an image"
            className="flex items-center gap-1.5 text-sm text-(--color-fg-secondary) hover:text-(--color-fg) cursor-pointer"
          >
            <Share2 size={16} />
            Share
          </button>
          {/* Logged out, the button shows only when playlists can be made: it then explains
              that logging in is needed. Logged in, it also explains how to set them up. */}
          {props.period && (user || playlistsEnabled) && (
            <button
              type="button"
              onClick={() => setPlaylistOpen(true)}
              title="Make a playlist of the top songs"
              className="flex items-center gap-1.5 text-sm text-(--color-fg-secondary) hover:text-(--color-fg) cursor-pointer"
            >
              <ListMusic size={16} />
              Playlist
            </button>
          )}
        </div>
        {props.period && (
          <PlaylistModal
            open={playlistOpen}
            setOpen={setPlaylistOpen}
            year={props.period.year}
            month={props.period.month}
            period={periodLabel(props.stats)}
          />
        )}
        <RewindStory
          open={storyOpen}
          onClose={closeStory}
          onShare={shareFromStory}
          stats={props.stats}
          timeUnit={timeUnit}
          includeTime={props.includeTime}
          previousLabel={props.previousLabel}
        />
        <ShareRewindModal
          open={shareOpen}
          setOpen={setShareOpen}
          stats={props.stats}
          timeUnit={timeUnit}
        />
      </div>
      <RewindTopItem
        title="Top Artist"
        imageSrc={artistimg?.medium}
        items={props.stats.top_artists}
        getLabel={(a) => a.name}
        timeUnit={topItemTimeUnit}
        getNote={favouriteNote}
      />

      <RewindTopItem
        title="Top Album"
        imageSrc={albumimg?.medium}
        items={props.stats.top_albums}
        getLabel={(a) => a.title}
        timeUnit={topItemTimeUnit}
      />

      <RewindTopItem
        title="Top Track"
        imageSrc={trackimg?.medium}
        items={props.stats.top_tracks}
        getLabel={(t) => t.title}
        timeUnit={topItemTimeUnit}
      />

      <RewindHighlights
        stats={props.stats}
        timeUnit={timeUnit}
        previousLabel={props.previousLabel}
      />

      {props.stats.months && (
        <RewindMonths months={props.stats.months} timeUnit={timeUnit} />
      )}

      <div className="grid grid-cols-1 sm:grid-cols-3 gap-y-5">
        <RewindStatText
          figure={timeListened}
          text={
            timeListenedLabel.charAt(0).toUpperCase() +
            timeListenedLabel.slice(1)
          }
          onClick={cycleTimeUnit}
          title={TIME_UNIT_HINT}
        />
        <RewindStatText
          figure={count(props.stats.unique_tracks)}
          text="Tracks"
        />
        <RewindStatText figure={count(props.stats.new_tracks)} text="New tracks" />
        <RewindStatText figure={count(props.stats.plays)} text="Plays" />
        <RewindStatText
          figure={count(props.stats.unique_albums)}
          text="Albums"
        />
        <RewindStatText figure={count(props.stats.new_albums)} text="New albums" />
        <RewindStatText
          figure={props.stats.avg_plays_per_day.toLocaleString(undefined, {
            minimumFractionDigits: 1,
            maximumFractionDigits: 1,
          })}
          text="Plays / day"
        />
        <RewindStatText
          figure={count(props.stats.unique_artists)}
          text="Artists"
        />
        <RewindStatText
          figure={count(props.stats.new_artists)}
          text="New artists"
        />
      </div>
    </div>
  );
}
