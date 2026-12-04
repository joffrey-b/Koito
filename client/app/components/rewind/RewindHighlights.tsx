import { Link } from "react-router";
import type { RewindStats } from "api/api";
import { useAppContext } from "~/providers/AppProvider";
import { formatDate } from "~/utils/utils";
import { formatHour, WEEKDAY_LONG } from "~/utils/clock";
import {
  formatTimeListened,
  timeUnitLabel,
  type TimeUnit,
} from "~/hooks/useTimeUnit";
import Image from "../primitives/Image";

interface Props {
  stats: RewindStats;
  timeUnit: TimeUnit;
  // The period before this one, e.g. "January 2026" or "2025"; the comparison is shown with it.
  previousLabel?: string;
}

const numberFormatter = new Intl.NumberFormat();

const plays = (n: number) =>
  `${numberFormatter.format(n)} play${n === 1 ? "" : "s"}`;

function timeText(seconds: number, unit: TimeUnit) {
  const value = formatTimeListened(Math.floor(seconds / 60), unit);
  return `${value} ${timeUnitLabel(unit, value)}`;
}

// Parses YYYY-MM-DD as a local calendar date.
function parseDay(date: string): Date | null {
  const m = date.match(/^(\d{4})-(\d{2})-(\d{2})$/);
  return m ? new Date(Number(m[1]), Number(m[2]) - 1, Number(m[3])) : null;
}

// Index of the largest value; the first one wins ties. -1 when all are 0.
function peak(values: number[]): number {
  let best = -1;
  values.forEach((v, i) => {
    if (v > 0 && (best === -1 || v > values[best])) best = i;
  });
  return best;
}

function Tile({
  label,
  children,
}: {
  label: string;
  children: React.ReactNode;
}) {
  return (
    <div className="flex flex-col gap-1 p-4 rounded-(--border-radius) border border-(--color-bg-tertiary)">
      <h5 className="uppercase text-sm text-(--color-fg-secondary)">
        {label}
      </h5>
      {children}
    </div>
  );
}

export default function RewindHighlights({
  stats,
  timeUnit,
  previousLabel,
}: Props) {
  const { dateFormat, clockFormat } = useAppContext();
  const tiles: React.ReactNode[] = [];

  // Favourite day of the week and hour of the day, by number of plays.
  if (stats.habits) {
    const day = peak(stats.habits.by_weekday.map((b) => b.listens));
    const hour = peak(stats.habits.by_hour.map((b) => b.listens));
    if (day !== -1 && hour !== -1) {
      tiles.push(
        <Tile key="time" label="Favourite time">
          <p className="text-2xl font-semibold">{WEEKDAY_LONG[day]}s</p>
          <p className="text-sm text-(--color-fg-secondary)">
            Busiest hour: {formatHour(hour, clockFormat, true)} –{" "}
            {formatHour((hour + 1) % 24, clockFormat, true)}
          </p>
        </Tile>,
      );
    }
  }

  // The day with the most plays, linked to that day's listens.
  const biggestDay = stats.biggest_day && parseDay(stats.biggest_day.date);
  if (stats.biggest_day && biggestDay) {
    tiles.push(
      <Tile key="day" label="Biggest day">
        <Link
          to={`/listens?date=${stats.biggest_day.date}`}
          className="text-2xl font-semibold hover:underline"
        >
          {formatDate(biggestDay, dateFormat)}
        </Link>
        <p className="text-sm text-(--color-fg-secondary)">
          {plays(stats.biggest_day.listens)}
          {stats.biggest_day.seconds > 0 &&
            ` · ${timeText(stats.biggest_day.seconds, timeUnit)}`}
        </p>
      </Tile>,
    );
  }

  // The most played artist first listened to in this period.
  const discovery = stats.best_discovery;
  if (discovery) {
    tiles.push(
      <Tile key="discovery" label="Best discovery">
        <div className="flex items-center gap-3">
          <Image size={48} src={discovery.image.small} alt={discovery.name} />
          <div className="flex flex-col min-w-0">
            <Link
              to={`/artist/${discovery.id}`}
              className="text-xl font-semibold hover:underline truncate"
            >
              {discovery.name}
            </Link>
            <p className="text-sm text-(--color-fg-secondary)">
              {plays(discovery.listen_count)}
              {discovery.first_listen > 0 &&
                ` · first played ${formatDate(new Date(discovery.first_listen * 1000), dateFormat)}`}
            </p>
          </div>
        </div>
      </Tile>,
    );
  }

  // Change from the previous period: listening time when both periods have track durations,
  // plays otherwise.
  const previous = stats.previous;
  if (previous && previousLabel) {
    const useTime =
      previous.minutes_listened > 0 && stats.minutes_listened > 0;
    const before = useTime ? previous.minutes_listened : previous.plays;
    const now = useTime ? stats.minutes_listened : stats.plays;
    if (before > 0) {
      const change = Math.round(((now - before) / before) * 100);
      const figure =
        change === 0 ? "Same" : `${change > 0 ? "+" : "−"}${Math.abs(change)}%`;
      tiles.push(
        <Tile key="previous" label={`Compared to ${previousLabel}`}>
          <p className="text-2xl font-semibold">{figure}</p>
          <p className="text-sm text-(--color-fg-secondary)">
            {useTime
              ? `${timeText(before * 60, timeUnit)} → ${timeText(now * 60, timeUnit)}`
              : `${plays(before)} → ${plays(now)}`}
          </p>
        </Tile>,
      );
    }
  }

  if (tiles.length === 0) return null;

  return <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">{tiles}</div>;
}
