import type { ReactNode } from "react";
import type { RewindStats } from "api/api";
import { useCountUp } from "~/hooks/useCountUp";
import {
  formatTimeListened,
  timeUnitLabel,
  type TimeUnit,
} from "~/hooks/useTimeUnit";
import { formatDate } from "~/utils/utils";
import {
  firstWeekday,
  formatHour,
  WEEKDAY_LONG,
  WEEKDAY_SHORT,
} from "~/utils/clock";
import Image from "../../primitives/Image";
import {
  favouriteTime,
  measureMonths,
  MONTHS,
  parseDay,
} from "../rewindData";

// The slides of the Rewind story. A slide is only included when there is something to show.

export interface Slide {
  key: string;
  // An image whose colour tints the slide's background.
  image?: string;
  // How long the slide's progress bar takes to fill, after which the story moves on. The last
  // slide's bar fills the same way, then the slide stays.
  durationMs?: number;
  content: ReactNode;
}

export interface SlideContext {
  stats: RewindStats;
  timeUnit: TimeUnit;
  // Show time listened next to the top artist, as the card does with "Show time listened?".
  includeTime: boolean;
  dateFormat: string;
  clockFormat: string;
  weekStart: string;
  previousLabel?: string;
  onShare: () => void;
  onReplay: () => void;
  onClose: () => void;
}

const numberFormatter = new Intl.NumberFormat();
const count = (n: number) => numberFormatter.format(Math.round(n));
const plays = (n: number) => `${count(n)} play${n === 1 ? "" : "s"}`;

function timeText(minutes: number, unit: TimeUnit) {
  const value = formatTimeListened(minutes, unit);
  return `${value} ${timeUnitLabel(unit, value)}`;
}

// A list of names: "A", "A and B", "A, B and C".
function listNames(names: string[]) {
  if (names.length <= 1) return names.join("");
  return `${names.slice(0, -1).join(", ")} and ${names[names.length - 1]}`;
}

function CountUp({
  value,
  format,
}: {
  value: number;
  format: (v: number) => string;
}) {
  return <>{format(useCountUp(value))}</>;
}

// Stops taps on buttons from also moving the story.
const keepTap = {
  onPointerDown: (e: React.PointerEvent) => e.stopPropagation(),
  onPointerUp: (e: React.PointerEvent) => e.stopPropagation(),
};

function Label({ children }: { children: ReactNode }) {
  return (
    <p className="uppercase tracking-wide text-sm text-(--color-fg-secondary)">
      {children}
    </p>
  );
}

function Big({ children }: { children: ReactNode }) {
  return (
    <p className="header-font font-semibold text-5xl leading-tight wrap-anywhere">
      {children}
    </p>
  );
}

function Sub({ children }: { children: ReactNode }) {
  return <p className="text-lg text-(--color-fg-secondary)">{children}</p>;
}

function TopItemSlide({
  label,
  image,
  title,
  byline,
  detail,
  then,
}: {
  label: string;
  image?: string;
  title: string;
  byline?: string;
  detail: string;
  then?: string;
}) {
  return (
    <>
      <Label>{label}</Label>
      <div className="my-2">
        <Image size={260} src={image ?? ""} alt={title} />
      </div>
      <Big>{title}</Big>
      {byline && <Sub>{byline}</Sub>}
      <Sub>{detail}</Sub>
      {then && (
        <p className="text-sm text-(--color-fg-secondary) mt-3">{then}</p>
      )}
    </>
  );
}

export function buildSlides(c: SlideContext): Slide[] {
  const { stats } = c;
  const slides: Slide[] = [];
  const period = stats.title.replace(/^Your\s+/, "").replace(/\s+Rewind$/, "").trim();
  const timeLabel = (v: number) => formatTimeListened(Math.round(v), c.timeUnit);

  // Without track durations the time listened is 0, so the opening counts plays instead.
  const hasTime = stats.minutes_listened > 0;
  slides.push({
    key: "intro",
    durationMs: 5000,
    content: hasTime ? (
      <>
        <Label>Your {period} Rewind</Label>
        <Sub>You listened for</Sub>
        <p className="header-font font-semibold text-7xl leading-none text-(--color-primary)">
          <CountUp value={stats.minutes_listened} format={timeLabel} />
        </p>
        <Big>
          {timeUnitLabel(
            c.timeUnit,
            formatTimeListened(stats.minutes_listened, c.timeUnit),
          )}
        </Big>
        <Sub>
          {plays(stats.plays)} · {count(stats.unique_artists)} artist
          {stats.unique_artists === 1 ? "" : "s"} · {count(stats.unique_tracks)}{" "}
          track{stats.unique_tracks === 1 ? "" : "s"}
        </Sub>
      </>
    ) : (
      <>
        <Label>Your {period} Rewind</Label>
        <Sub>You pressed play</Sub>
        <p className="header-font font-semibold text-7xl leading-none text-(--color-primary)">
          <CountUp value={stats.plays} format={count} />
        </p>
        <Big>{stats.plays === 1 ? "time" : "times"}</Big>
        <Sub>
          {count(stats.unique_artists)} artist
          {stats.unique_artists === 1 ? "" : "s"} · {count(stats.unique_tracks)}{" "}
          track{stats.unique_tracks === 1 ? "" : "s"}
        </Sub>
      </>
    ),
  });

  const artists = stats.top_artists;
  const artist = artists[0]?.item;
  if (artist) {
    slides.push({
      key: "artist",
      image: artist.image.small,
      durationMs: 6000,
      content: (
        <TopItemSlide
          label="Your top artist"
          image={artist.image.large}
          title={artist.name}
          detail={
            c.includeTime && artist.time_listened > 0
              ? `${plays(artist.listen_count)} · ${timeText(Math.floor(artist.time_listened / 60), c.timeUnit)}`
              : plays(artist.listen_count)
          }
          then={
            artists.length > 1
              ? `Then ${listNames(artists.slice(1).map((a) => a.item.name))}`
              : undefined
          }
        />
      ),
    });
  }

  const album = stats.top_albums[0]?.item;
  if (album) {
    slides.push({
      key: "album",
      image: album.image.small,
      durationMs: 6000,
      content: (
        <TopItemSlide
          label="Your top album"
          image={album.image.large}
          title={album.title}
          byline={album.artists?.map((a) => a.name).join(", ")}
          detail={plays(album.listen_count)}
        />
      ),
    });
  }

  const track = stats.top_tracks[0]?.item;
  if (track) {
    slides.push({
      key: "track",
      image: track.image.small,
      durationMs: 6000,
      content: (
        <TopItemSlide
          label="Your top track"
          image={track.image.large}
          title={track.title}
          byline={track.artists?.map((a) => a.name).join(", ")}
          detail={plays(track.listen_count)}
        />
      ),
    });
  }

  const favourite = favouriteTime(stats.habits);
  if (favourite && stats.habits) {
    const first = firstWeekday(c.weekStart);
    const days = Array.from({ length: 7 }, (_, i) => (first + i) % 7);
    const max = Math.max(...stats.habits.by_weekday.map((b) => b.listens), 1);
    slides.push({
      key: "time",
      durationMs: 6000,
      content: (
        <>
          <Label>When you listened</Label>
          <Sub>Mostly on</Sub>
          <Big>{WEEKDAY_LONG[favourite.weekday]}s</Big>
          <Sub>around {formatHour(favourite.hour, c.clockFormat)}</Sub>
          <div className="flex items-end gap-2 h-32 mt-6" aria-hidden>
            {days.map((d, i) => (
              <div key={d} className="flex flex-col items-center gap-1">
                <div
                  className="w-7 rounded-t-sm rewind-story-grow bg-(--color-primary)"
                  style={{
                    height: `${(stats.habits!.by_weekday[d].listens / max) * 100}px`,
                    opacity: d === favourite.weekday ? 1 : 0.45,
                    animationDelay: `${i * 70}ms`,
                  }}
                />
                <span className="text-xs text-(--color-fg-secondary)">
                  {WEEKDAY_SHORT[d]}
                </span>
              </div>
            ))}
          </div>
        </>
      ),
    });
  }

  const biggest = stats.biggest_day;
  const biggestDate = biggest && parseDay(biggest.date);
  if (biggest && biggestDate) {
    const ratio =
      stats.avg_plays_per_day > 0 ? biggest.listens / stats.avg_plays_per_day : 0;
    slides.push({
      key: "day",
      durationMs: 6000,
      content: (
        <>
          <Label>Your biggest day</Label>
          <Big>{formatDate(biggestDate, c.dateFormat)}</Big>
          <Sub>
            {plays(biggest.listens)}
            {biggest.seconds > 0 &&
              ` · ${timeText(Math.floor(biggest.seconds / 60), c.timeUnit)}`}
          </Sub>
          {ratio >= 2 && (
            <p className="text-lg mt-2">
              That's{" "}
              <span className="text-(--color-primary) font-semibold">
                {Math.round(ratio)}×
              </span>{" "}
              your daily average
            </p>
          )}
        </>
      ),
    });
  }

  const discovery = stats.best_discovery;
  if (discovery) {
    slides.push({
      key: "discovery",
      image: discovery.image.small,
      durationMs: 6000,
      content: (
        <TopItemSlide
          label="Your best discovery"
          image={discovery.image.large}
          title={discovery.name}
          detail={plays(discovery.listen_count)}
          then={
            discovery.first_listen > 0
              ? `First played on ${formatDate(new Date(discovery.first_listen * 1000), c.dateFormat)}`
              : undefined
          }
        />
      ),
    });
  }

  if (stats.months) {
    const months = stats.months;
    const { unit, top } = measureMonths(months);
    if (top !== -1) {
      const values = months.map((m) => (unit === "minutes" ? m.seconds : m.listens));
      const max = Math.max(...values, 1);
      slides.push({
        key: "months",
        durationMs: 7000,
        content: (
          <>
            <Label>Your year, month by month</Label>
            <Sub>Your top month was</Sub>
            <Big>{MONTHS[top]}</Big>
            {months[top].top_artist && (
              <Sub>with {months[top].top_artist!.name} on top</Sub>
            )}
            <div className="flex items-end gap-1.5 h-36 mt-6" aria-hidden>
              {values.map((v, i) => (
                <div key={i} className="flex flex-col items-center gap-1">
                  <div
                    className="w-4 sm:w-5 rounded-t-sm rewind-story-grow bg-(--color-primary)"
                    style={{
                      height: `${(v / max) * 112}px`,
                      opacity: i === top ? 1 : 0.45,
                      animationDelay: `${i * 50}ms`,
                    }}
                  />
                  <span className="text-[10px] text-(--color-fg-secondary)">
                    {MONTHS[i][0]}
                  </span>
                </div>
              ))}
            </div>
          </>
        ),
      });
    }
  }

  const previous = stats.previous;
  if (previous && c.previousLabel) {
    const useTime = previous.minutes_listened > 0 && stats.minutes_listened > 0;
    const before = useTime ? previous.minutes_listened : previous.plays;
    const now = useTime ? stats.minutes_listened : stats.plays;
    if (before > 0) {
      const change = Math.round(((now - before) / before) * 100);
      slides.push({
        key: "previous",
        durationMs: 6000,
        content: (
          <>
            <Label>Compared to {c.previousLabel}</Label>
            <p className="header-font font-semibold text-7xl leading-none text-(--color-primary)">
              {change === 0 ? (
                "Same"
              ) : (
                <CountUp
                  value={Math.abs(change)}
                  format={(v) => `${change > 0 ? "+" : "−"}${Math.round(v)}%`}
                />
              )}
            </p>
            <Sub>
              {change > 0
                ? "You listened more"
                : change < 0
                  ? "You listened less"
                  : "You listened just as much"}
            </Sub>
            <p className="text-lg">
              {useTime
                ? `${timeText(before, c.timeUnit)} → ${timeText(now, c.timeUnit)}`
                : `${plays(before)} → ${plays(now)}`}
            </p>
          </>
        ),
      });
    }
  }

  slides.push({
    key: "outro",
    durationMs: 6000,
    content: (
      <>
        <Label>That was your {period}</Label>
        <div className="grid grid-cols-2 gap-x-10 gap-y-4 my-4">
          {[
            hasTime
              ? [
                  formatTimeListened(stats.minutes_listened, c.timeUnit),
                  timeUnitLabel(c.timeUnit, formatTimeListened(stats.minutes_listened, c.timeUnit)),
                ]
              : [count(stats.unique_tracks), stats.unique_tracks === 1 ? "track" : "tracks"],
            [count(stats.plays), stats.plays === 1 ? "play" : "plays"],
            [count(stats.unique_artists), stats.unique_artists === 1 ? "artist" : "artists"],
            [count(stats.unique_albums), stats.unique_albums === 1 ? "album" : "albums"],
          ].map(([value, label]) => (
            <div key={label} className="flex flex-col items-center">
              <span className="header-font font-semibold text-4xl">{value}</span>
              <span className="text-sm text-(--color-fg-secondary)">{label}</span>
            </div>
          ))}
        </div>
        <div className="flex flex-col gap-3 w-full max-w-[260px]">
          <button className="large-button" onClick={c.onShare} {...keepTap}>
            Share as image
          </button>
          <button className="large-button" onClick={c.onReplay} {...keepTap}>
            Watch again
          </button>
          <button className="large-button" onClick={c.onClose} {...keepTap}>
            Close
          </button>
        </div>
      </>
    ),
  });

  return slides;
}
