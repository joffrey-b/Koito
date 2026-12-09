import type { ListenMoment, Track } from "api/api";
import { formatDate, formatDateTime } from "~/utils/utils";
import Image from "../../primitives/Image";
import {
  artistNames,
  ordinal,
  parseDay,
  periodLabelSoFar,
  periodNoun,
  rankMove,
  repeatSameDay,
  topArtistsShare,
} from "../rewindData";
import {
  Big,
  count,
  CountUp,
  Label,
  listNames,
  plays,
  Sub,
} from "./slideParts";
import type { Slide, SlideContext } from "./storySlides";

// The story's slides for the first and last songs, the plays on repeat, the streaks, the
// comeback, the climb and drop of artists, the loyal artists, the listening style and the
// milestone. Each is null when there is nothing to show.

const times = (n: number) => `${count(n)} time${n === 1 ? "" : "s"}`;

function day(date: string, c: SlideContext) {
  const d = parseDay(date);
  return d ? formatDate(d, c.dateFormat) : date;
}

function when(moment: ListenMoment, c: SlideContext) {
  return formatDateTime(
    new Date(moment.time * 1000),
    c.dateFormat,
    c.clockFormat,
  );
}

// A track's cover, title and artists.
function TrackCard({ track, size = 220 }: { track: Track; size?: number }) {
  return (
    <>
      <div className="my-2">
        <Image size={size} src={track.image.large} alt={track.title} />
      </div>
      <Big>{track.title}</Big>
      <Sub>{artistNames(track)}</Sub>
    </>
  );
}

function momentSlide(
  key: string,
  label: string,
  moment: ListenMoment | undefined,
  c: SlideContext,
): Slide | null {
  if (!moment) return null;
  return {
    key,
    image: moment.track.image.small,
    durationMs: 5000,
    content: (
      <>
        <Label>{label}</Label>
        <TrackCard track={moment.track} />
        <p className="text-sm text-(--color-fg-secondary) mt-2">
          {when(moment, c)}
        </p>
      </>
    ),
  };
}

export function firstListenSlide(c: SlideContext): Slide | null {
  return momentSlide(
    "first",
    `Your ${periodNoun(c.stats)} started with`,
    c.stats.first_listen,
    c,
  );
}

export function lastListenSlide(c: SlideContext): Slide | null {
  return momentSlide("last", "And it ended with", c.stats.last_listen, c);
}

export function onRepeatSlide(c: SlideContext): Slide | null {
  const { on_repeat: repeat, track_day: trackDay } = c.stats;
  const main = repeat ?? trackDay;
  if (!main) return null;
  const sameDay = repeatSameDay(c.stats);
  return {
    key: "repeat",
    image: main.track.image.small,
    durationMs: 6000,
    content: (
      <>
        <Label>On repeat</Label>
        <TrackCard track={main.track} />
        <p className="text-lg mt-2">
          <span className="text-(--color-primary) font-semibold">
            {times(main.plays)}
          </span>{" "}
          {repeat ? "in a row " : ""}on {day(main.date, c)}
        </p>
        {sameDay && trackDay && trackDay.plays > main.plays && (
          <Sub>and {times(trackDay.plays)} that day</Sub>
        )}
        {repeat && trackDay && !sameDay && (
          <p className="text-sm text-(--color-fg-secondary) mt-3">
            Most in one day: {trackDay.track.title}, {times(trackDay.plays)} on{" "}
            {day(trackDay.date, c)}
          </p>
        )}
      </>
    ),
  };
}

export function streakSlide(c: SlideContext): Slide | null {
  const { streak, artist_streak: artist } = c.stats;
  if (!streak) return null;
  return {
    key: "streak",
    image: artist?.artist.image.small,
    durationMs: 6000,
    content: (
      <>
        <Label>Your longest streak</Label>
        <p className="header-font font-semibold text-7xl leading-none text-(--color-primary)">
          <CountUp value={streak.days} format={count} />
        </p>
        <Big>days in a row</Big>
        <Sub>
          {streak.every_day
            ? "Not a single day without music"
            : `${day(streak.from, c)} – ${day(streak.to, c)}`}
        </Sub>
        {artist && (
          <>
            <p className="text-lg mt-6">
              <span className="font-semibold">{artist.artist.name}</span> every
              day for {count(artist.days)} days
            </p>
            <p className="text-sm text-(--color-fg-secondary)">
              {day(artist.from, c)} – {day(artist.to, c)}
            </p>
          </>
        )}
      </>
    ),
  };
}

export function comebackSlide(c: SlideContext): Slide | null {
  const comeback = c.stats.comeback;
  if (!comeback) return null;
  const { artist } = comeback;
  return {
    key: "comeback",
    image: artist.image.small,
    durationMs: 6000,
    content: (
      <>
        <Label>Welcome back</Label>
        <div className="my-2">
          <Image size={240} src={artist.image.large} alt={artist.name} />
        </div>
        <Big>{artist.name}</Big>
        <Sub>
          Not played since{" "}
          {formatDate(new Date(comeback.last_before * 1000), c.dateFormat)}
        </Sub>
        <p className="text-lg mt-2">
          {plays(artist.listen_count)} this {periodNoun(c.stats)}
        </p>
      </>
    ),
  };
}

export function climbersSlide(c: SlideContext): Slide | null {
  const { biggest_climb: climb, biggest_drop: drop } = c.stats;
  if (!climb && !drop) return null;
  const rows = [
    climb && {
      label: "Biggest climb",
      artist: climb.artist,
      change: `#${climb.previous_rank} → #${climb.rank}`,
    },
    drop && {
      label: "Left behind",
      artist: drop.artist,
      change:
        drop.rank > 0
          ? `#${drop.previous_rank} → #${drop.rank}`
          : `#${drop.previous_rank} → no plays`,
    },
  ].filter((r) => !!r);
  return {
    key: "climbers",
    image: (climb ?? drop)!.artist.image.small,
    durationMs: 6000,
    content: (
      <>
        <Label>
          {!c.previousLabel
            ? "On the move"
            : c.stats.previous_until
              ? `Compared to ${c.previousLabel}`
              : `Since ${c.previousLabel}`}
        </Label>
        <div className="flex flex-col gap-8 mt-4">
          {rows.map((r) => (
            <div key={r.label} className="flex flex-col items-center gap-1">
              <Sub>{r.label}</Sub>
              <Image
                size={130}
                src={r.artist.image.medium}
                alt={r.artist.name}
              />
              <p className="header-font font-semibold text-3xl wrap-anywhere">
                {r.artist.name}
              </p>
              <p className="text-xl text-(--color-primary) font-semibold">
                {r.change}
              </p>
            </div>
          ))}
        </div>
      </>
    ),
  };
}

export function shiftSlide(c: SlideContext): Slide | null {
  const shift = c.stats.top_artists_shift;
  if (!shift || !c.previousLabel) return null;
  const current = periodLabelSoFar(c.stats);
  const lists = [
    {
      title: current,
      rows: shift.now.map((p) => ({
        id: p.artist.id,
        rank: p.rank,
        name: p.artist.name,
        note: rankMove(p) ?? "new",
        up: p.previous_rank > p.rank,
      })),
    },
    {
      title: c.previousLabel,
      rows: shift.before.map((p) => ({
        id: p.artist.id,
        rank: p.previous_rank,
        name: p.artist.name,
        note: p.rank > 0 ? `now #${p.rank}` : "now: no plays",
        up: false,
      })),
    },
  ];
  return {
    key: "shift",
    image: shift.now[0]?.artist.image.small,
    durationMs: 8000,
    content: (
      <>
        <Label>
          {current} vs {c.previousLabel}
        </Label>
        <div className="flex flex-col gap-6 mt-4 w-full max-w-[340px]">
          {lists.map((list) => (
            <div key={list.title} className="flex flex-col gap-1.5">
              <p className="text-sm text-(--color-fg-secondary) text-left">
                {list.title}
              </p>
              {list.rows.map((r) => (
                <div key={r.id} className="flex items-baseline gap-3 text-lg">
                  <span className="w-8 shrink-0 text-left text-(--color-fg-secondary)">
                    #{r.rank}
                  </span>
                  <span className="font-semibold truncate text-left">
                    {r.name}
                  </span>
                  <span
                    className={`ml-auto shrink-0 text-base ${r.up ? "text-(--color-primary) font-semibold" : "text-(--color-fg-secondary)"}`}
                  >
                    {r.note}
                  </span>
                </div>
              ))}
            </div>
          ))}
        </div>
        {shift.now.some((p) => p.previous_rank === 0) && (
          <p className="text-sm text-(--color-fg-secondary) mt-4">
            new: not played in {c.previousLabel}
          </p>
        )}
      </>
    ),
  };
}

export function loyalSlide(c: SlideContext): Slide | null {
  const loyal = c.stats.loyal;
  if (!loyal || loyal.length === 0) return null;
  const [first, ...others] = loyal;
  return {
    key: "loyal",
    image: first.artist.image.small,
    durationMs: 6000,
    content: (
      <>
        <Label>Still in your top 10</Label>
        <div className="my-2">
          <Image
            size={240}
            src={first.artist.image.large}
            alt={first.artist.name}
          />
        </div>
        <Big>{first.artist.name}</Big>
        <Sub>{count(first.years)} years in a row</Sub>
        {others.length > 0 && (
          <p className="text-sm text-(--color-fg-secondary) mt-3">
            And{" "}
            {listNames(
              others.map((o) => `${o.artist.name} (${count(o.years)} years)`),
            )}
          </p>
        )}
      </>
    ),
  };
}

export function styleSlide(c: SlideContext): Slide | null {
  const share = topArtistsShare(c.stats);
  if (!share) return null;
  return {
    key: "style",
    durationMs: 6000,
    content: (
      <>
        <Label>Your listening style</Label>
        <Big>{share.label}</Big>
        <Sub>{share.text}</Sub>
        <p className="header-font font-semibold text-7xl leading-none text-(--color-primary) mt-6">
          <CountUp value={share.percent} format={(v) => `${Math.round(v)}%`} />
        </p>
        <p className="text-lg">
          of your plays went to your top {c.stats.top_artists.length} artists
        </p>
      </>
    ),
  };
}

export function milestoneSlide(c: SlideContext): Slide | null {
  const milestone = c.stats.milestone;
  if (!milestone) return null;
  return {
    key: "milestone",
    image: milestone.track.image.small,
    durationMs: 6000,
    content: (
      <>
        <Label>A milestone</Label>
        <p className="header-font font-semibold text-6xl leading-none text-(--color-primary)">
          {ordinal(milestone.number)}
        </p>
        <Sub>play of all time</Sub>
        <TrackCard track={milestone.track} size={160} />
        <p className="text-sm text-(--color-fg-secondary) mt-2">
          {when(milestone, c)}
        </p>
      </>
    ),
  };
}
