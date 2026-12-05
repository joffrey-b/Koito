import { type RewindStats } from "api/api";
import RewindStatText from "./RewindStatText";
import { RewindTopItem } from "./RewindTopItem";
import RewindHighlights from "./RewindHighlights";
import RewindMonths from "./RewindMonths";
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
}

const numberFormatter = new Intl.NumberFormat();
const count = (n: number) => numberFormatter.format(n);

export default function Rewind(props: Props) {
  const [timeUnit, cycleTimeUnit] = useTimeUnit();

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

  // Time in the top lists follows the same unit as the time listened below.
  const topItemTimeUnit = props.includeTime ? timeUnit : undefined;
  const timeListened = formatTimeListened(
    props.stats.minutes_listened,
    timeUnit,
  );
  const timeListenedLabel = timeUnitLabel(timeUnit, timeListened);

  return (
    <div className="flex flex-col gap-7 card pt-4 sm:pt-6 pb-8 sm:pb-12 px-4 sm:px-8 min-w-[350px]">
      <div className="w-full text-start shrink-0 sm:ml-6">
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
      </div>
      <RewindTopItem
        title="Top Artist"
        imageSrc={artistimg?.medium}
        items={props.stats.top_artists}
        getLabel={(a) => a.name}
        timeUnit={topItemTimeUnit}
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
