import type { ReactNode } from "react";
import { Link } from "react-router";
import type { Artist, RewindStats, Track } from "api/api";
import { formatDate, formatDateTime } from "~/utils/utils";
import Image from "../primitives/Image";
import RewindTile from "./RewindTile";
import {
  artistNames,
  ordinal,
  parseDay,
  periodLabelSoFar,
  periodNoun,
  rankMove,
  repeatSameDay,
  topArtistsShare,
} from "./rewindData";

// The Rewind card's tiles for the plays on repeat, the streaks, the comeback, the climb and drop
// of artists, the loyal artists, the listening style, the milestone and the first and last songs.
// Each is null when there is nothing to show.

export interface DetailTileContext {
  stats: RewindStats;
  dateFormat: string;
  clockFormat: string;
  // The period before this one, e.g. "January 2026" or "2025".
  previousLabel?: string;
}

const numberFormatter = new Intl.NumberFormat();
const count = (n: number) => numberFormatter.format(n);
const plays = (n: number) => `${count(n)} play${n === 1 ? "" : "s"}`;
const times = (n: number) => `${count(n)} time${n === 1 ? "" : "s"}`;

// A day, linked to that day's listens.
function DayLink({ date, dateFormat }: { date: string; dateFormat: string }) {
  const day = parseDay(date);
  return (
    <Link to={`/listens?date=${date}`} className="hover:underline">
      {day ? formatDate(day, dateFormat) : date}
    </Link>
  );
}

// A picture, a linked name and a line about it.
function Row({
  image,
  title,
  to,
  children,
}: {
  image: string;
  title: string;
  to: string;
  children: ReactNode;
}) {
  return (
    <div className="flex items-center gap-3">
      <Image size={48} src={image} alt={title} />
      <div className="flex flex-col min-w-0">
        <Link
          to={to}
          className="text-xl font-semibold hover:underline truncate"
        >
          {title}
        </Link>
        <p className="text-sm text-(--color-fg-secondary)">{children}</p>
      </div>
    </div>
  );
}

function trackTitle(track: Track) {
  const artists = artistNames(track);
  return artists ? `${track.title} – ${artists}` : track.title;
}

export function onRepeatTile({ stats, dateFormat }: DetailTileContext) {
  const repeat = stats.on_repeat;
  const day = stats.track_day;
  const main = repeat ?? day;
  if (!main) return null;
  const sameDay = repeatSameDay(stats);
  return (
    <RewindTile key="repeat" label="On repeat">
      <Row
        image={main.track.image.small}
        title={main.track.title}
        to={`/track/${main.track.id}`}
      >
        {artistNames(main.track)}
      </Row>
      <p className="text-sm">
        {times(main.plays)}
        {repeat ? " in a row" : ""} on{" "}
        <DayLink date={main.date} dateFormat={dateFormat} />
        {sameDay &&
          day &&
          day.plays > main.plays &&
          `, ${times(day.plays)} that day`}
      </p>
      {repeat && day && !sameDay && (
        <p className="text-sm text-(--color-fg-secondary)">
          Most in one day:{" "}
          <Link to={`/track/${day.track.id}`} className="hover:underline">
            {day.track.title}
          </Link>
          , {times(day.plays)} on{" "}
          <DayLink date={day.date} dateFormat={dateFormat} />
        </p>
      )}
    </RewindTile>
  );
}

export function streakTile({ stats, dateFormat }: DetailTileContext) {
  const streak = stats.streak;
  const artist = stats.artist_streak;
  if (!streak && !artist) return null;
  const range = (from: string, to: string) => (
    <>
      <DayLink date={from} dateFormat={dateFormat} /> to{" "}
      <DayLink date={to} dateFormat={dateFormat} />
    </>
  );
  return (
    <RewindTile key="streak" label="Longest streak">
      {streak && (
        <>
          <p className="text-2xl font-semibold">
            {count(streak.days)} days in a row
          </p>
          <p className="text-sm text-(--color-fg-secondary)">
            {streak.every_day
              ? "Not a single day without music"
              : range(streak.from, streak.to)}
          </p>
        </>
      )}
      {artist && (
        <p className="text-sm mt-1">
          <Link
            to={`/artist/${artist.artist.id}`}
            className="font-semibold hover:underline"
          >
            {artist.artist.name}
          </Link>{" "}
          every day for {count(artist.days)} days,{" "}
          <span className="text-(--color-fg-secondary)">
            from {range(artist.from, artist.to)}
          </span>
        </p>
      )}
    </RewindTile>
  );
}

export function comebackTile({ stats, dateFormat }: DetailTileContext) {
  const comeback = stats.comeback;
  if (!comeback) return null;
  const { artist } = comeback;
  return (
    <RewindTile key="comeback" label="Comeback">
      <Row
        image={artist.image.small}
        title={artist.name}
        to={`/artist/${artist.id}`}
      >
        Not played since{" "}
        {formatDate(new Date(comeback.last_before * 1000), dateFormat)} ·{" "}
        {plays(artist.listen_count)} this {periodNoun(stats)}
      </Row>
    </RewindTile>
  );
}

export function climbTile({ stats, previousLabel }: DetailTileContext) {
  const climb = stats.biggest_climb;
  if (!climb) return null;
  const { artist } = climb;
  return (
    <RewindTile key="climb" label="Biggest climb">
      <Row
        image={artist.image.small}
        title={artist.name}
        to={`/artist/${artist.id}`}
      >
        #{climb.previous_rank}
        {previousLabel ? ` in ${previousLabel}` : ""} → #{climb.rank} ·{" "}
        {plays(artist.listen_count)}
      </Row>
    </RewindTile>
  );
}

export function dropTile({ stats, previousLabel }: DetailTileContext) {
  const drop = stats.biggest_drop;
  if (!drop) return null;
  const { artist } = drop;
  return (
    <RewindTile key="drop" label="Left behind">
      <Row
        image={artist.image.small}
        title={artist.name}
        to={`/artist/${artist.id}`}
      >
        #{drop.previous_rank}
        {previousLabel ? ` in ${previousLabel}` : ""} →{" "}
        {drop.rank > 0
          ? `#${drop.rank} · ${plays(artist.listen_count)}`
          : `not played this ${periodNoun(stats)}`}
      </Row>
    </RewindTile>
  );
}

// A top list of the side by side tile: ranks, linked names and a note about each.
function ShiftColumn({
  title,
  rows,
}: {
  title: string;
  rows: { artist: Artist; rank: number; note: string; up?: boolean }[];
}) {
  return (
    <div className="flex flex-col gap-1 min-w-0">
      <p className="text-sm font-semibold text-(--color-fg-secondary)">
        {title}
      </p>
      {rows.map((r) => (
        <div key={r.artist.id} className="flex items-baseline gap-2 text-sm">
          <span className="w-7 shrink-0 text-(--color-fg-secondary)">
            #{r.rank}
          </span>
          <Link
            to={`/artist/${r.artist.id}`}
            className="font-semibold hover:underline truncate"
          >
            {r.artist.name}
          </Link>
          <span
            className={`ml-auto shrink-0 ${r.up ? "text-(--color-primary)" : "text-(--color-fg-secondary)"}`}
          >
            {r.note}
          </span>
        </div>
      ))}
    </div>
  );
}

export function shiftTile({ stats, previousLabel }: DetailTileContext) {
  const shift = stats.top_artists_shift;
  if (!shift || !previousLabel) return null;
  const current = periodLabelSoFar(stats);
  return (
    <RewindTile
      key="shift"
      label={`${current} vs ${previousLabel}`}
      className="sm:col-span-2"
    >
      <div className="grid grid-cols-1 sm:grid-cols-2 gap-x-10 gap-y-4 mt-1">
        <ShiftColumn
          title={current}
          rows={shift.now.map((p) => ({
            artist: p.artist,
            rank: p.rank,
            note: rankMove(p) ?? `not played in ${previousLabel}`,
            up: p.previous_rank > p.rank,
          }))}
        />
        <ShiftColumn
          title={previousLabel}
          rows={shift.before.map((p) => ({
            artist: p.artist,
            rank: p.previous_rank,
            note: p.rank > 0 ? `now #${p.rank}` : `not played in ${current}`,
          }))}
        />
      </div>
    </RewindTile>
  );
}

export function loyalTile({ stats }: DetailTileContext) {
  const loyal = stats.loyal;
  if (!loyal || loyal.length === 0) return null;
  return (
    <RewindTile key="loyal" label="Still in your top 10">
      {loyal.map(({ artist, years }) => (
        <p key={artist.id}>
          <Link
            to={`/artist/${artist.id}`}
            className="text-lg font-semibold hover:underline"
          >
            {artist.name}
          </Link>{" "}
          <span className="text-sm text-(--color-fg-secondary)">
            {count(years)} years in a row
          </span>
        </p>
      ))}
    </RewindTile>
  );
}

export function styleTile({ stats }: DetailTileContext) {
  const share = topArtistsShare(stats);
  if (!share) return null;
  return (
    <RewindTile key="style" label="Listening style">
      <p className="text-2xl font-semibold">{share.label}</p>
      <p className="text-sm text-(--color-fg-secondary)">
        {share.percent}% of your plays went to your top{" "}
        {stats.top_artists.length} artists
      </p>
    </RewindTile>
  );
}

export function milestoneTile({
  stats,
  dateFormat,
  clockFormat,
}: DetailTileContext) {
  const milestone = stats.milestone;
  if (!milestone) return null;
  return (
    <RewindTile key="milestone" label="Milestone">
      <p className="text-2xl font-semibold">
        Your {ordinal(milestone.number)} play
      </p>
      <p className="text-sm">
        <Link to={`/track/${milestone.track.id}`} className="hover:underline">
          {trackTitle(milestone.track)}
        </Link>
      </p>
      <p className="text-sm text-(--color-fg-secondary)">
        <Link
          to={`/listens?date=${milestone.date}`}
          className="hover:underline"
        >
          {formatDateTime(
            new Date(milestone.time * 1000),
            dateFormat,
            clockFormat,
          )}
        </Link>
      </p>
    </RewindTile>
  );
}

export function firstLastTile({
  stats,
  dateFormat,
  clockFormat,
}: DetailTileContext) {
  const moments = [
    { label: "First", moment: stats.first_listen },
    { label: "Last", moment: stats.last_listen },
  ].filter((m) => m.moment);
  if (moments.length === 0) return null;
  const which = moments.length === 2 ? "First and last" : moments[0].label;
  return (
    <RewindTile
      key="first-last"
      label={`${which} song of the ${periodNoun(stats)}`}
    >
      {moments.map(({ label, moment }) => (
        <div key={label} className="text-sm">
          <span className="text-(--color-fg-secondary)">{label}: </span>
          <Link
            to={`/track/${moment!.track.id}`}
            className="font-semibold hover:underline"
          >
            {trackTitle(moment!.track)}
          </Link>
          <span className="text-(--color-fg-secondary)">
            {" · "}
            <Link
              to={`/listens?date=${moment!.date}`}
              className="hover:underline"
            >
              {formatDateTime(
                new Date(moment!.time * 1000),
                dateFormat,
                clockFormat,
              )}
            </Link>
          </span>
        </div>
      ))}
    </RewindTile>
  );
}
