import { useEffect, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { apiFetch, type Stats } from "api/api";
import CardHeader from "./primitives/CardHeader";

const getStats = (period: string) =>
  apiFetch<Stats>("/apis/web/v1/stats", { period });

const numberFormatter = new Intl.NumberFormat();

// Time listened can be shown in minutes, hours or days; clicking it cycles through them and the
// choice is remembered in the browser.
const TIME_UNITS = ["minutes", "hours", "days"] as const;
type TimeUnit = (typeof TIME_UNITS)[number];
const TIME_UNIT_STORAGE_KEY = "all_time_stats_time_unit";
const TIME_UNIT_LABELS: Record<TimeUnit, string> = {
  minutes: "Minutes",
  hours: "Hours",
  days: "Days",
};

function formatTimeListened(minutes: number, unit: TimeUnit): string {
  switch (unit) {
    case "hours": {
      const hours = minutes / 60;
      return new Intl.NumberFormat(undefined, {
        maximumFractionDigits: hours < 100 ? 1 : 0,
      }).format(hours);
    }
    case "days":
      return new Intl.NumberFormat(undefined, {
        maximumFractionDigits: 1,
      }).format(minutes / 60 / 24);
    default:
      return numberFormatter.format(minutes);
  }
}

export default function AllTimeStats() {
  const { isPending, isError, data, error } = useQuery({
    queryKey: ["stats", "all_time"],
    queryFn: () => getStats("all_time"),
  });

  const [timeUnit, setTimeUnit] = useState<TimeUnit>("minutes");
  useEffect(() => {
    const saved = localStorage.getItem(TIME_UNIT_STORAGE_KEY);
    if (TIME_UNITS.includes(saved as TimeUnit)) {
      setTimeUnit(saved as TimeUnit);
    }
  }, []);
  const cycleTimeUnit = () => {
    const next =
      TIME_UNITS[(TIME_UNITS.indexOf(timeUnit) + 1) % TIME_UNITS.length];
    setTimeUnit(next);
    localStorage.setItem(TIME_UNIT_STORAGE_KEY, next);
  };

  const header = "All time stats";

  if (isPending) {
    return <AllTimeStatsSkeleton />;
  } else if (isError) {
    return (
      <>
        <div>
          <h3>{header}</h3>
          <p className="error">Error: {error.message}</p>
        </div>
      </>
    );
  }

  const numberClasses = "header-font font-bold text-xl";

  return (
    <div>
      <CardHeader>{header}</CardHeader>
      <div className="flex gap-6">
        <div>
          <div className="mt-6">
            <button
              type="button"
              onClick={cycleTimeUnit}
              title="Click to switch between minutes, hours and days"
              className="cursor-pointer text-left"
            >
              <span className={numberClasses}>
                {formatTimeListened(data.minutes_listened, timeUnit)}
              </span>{" "}
              <span className="underline decoration-dotted underline-offset-4 decoration-(--color-fg-tertiary)">
                {TIME_UNIT_LABELS[timeUnit]}
              </span>
            </button>
          </div>
          <div>
            <span className={numberClasses}>
              {numberFormatter.format(data.listen_count)}
            </span>{" "}
            Plays
          </div>
          <div>
            <span className={numberClasses}>
              {numberFormatter.format(data.track_count)}
            </span>{" "}
            Tracks
          </div>
          <div>
            <span className={numberClasses}>
              {numberFormatter.format(data.album_count)}
            </span>{" "}
            Albums
          </div>
          <div>
            <span className={numberClasses}>
              {numberFormatter.format(data.artist_count)}
            </span>{" "}
            Artists
          </div>
        </div>
        <div>
          <div className="mt-6">
            <span className={numberClasses}>{data.days_active}</span> Days
            Active
          </div>
          <div>
            <span className={numberClasses}>{data.longest_streak}</span> Longest
            Streak
          </div>
          <div>
            <span className={numberClasses}>
              {data.avg_daily_plays.toFixed(1)}
            </span>{" "}
            Avg. Daily Plays
          </div>
          <div>
            <span className={numberClasses}>
              {data.tracks_per_artist.toFixed(1)}
            </span>{" "}
            Avg. Tracks / Artist
          </div>
          <div>
            <span className={numberClasses}>
              {data.albums_per_artist.toFixed(1)}
            </span>{" "}
            Avg. Albums / Artist
          </div>
        </div>
      </div>
    </div>
  );
}

export function AllTimeStatsSkeleton() {
  const barWidths = [80, 60, 70, 50, 60];
  return (
    <div>
      <CardHeader>All time stats</CardHeader>
      <div className="flex gap-6">
        <div className="mt-6 flex flex-col gap-2">
          {barWidths.map((w, i) => (
            <div key={i} className="flex items-center gap-2">
              <div
                className="h-5 bg-secondary animate-pulse rounded-(--border-radius)"
                style={{ width: 40 }}
              />
              <div
                className="h-3 bg-secondary animate-pulse rounded-(--border-radius)"
                style={{ width: w }}
              />
            </div>
          ))}
        </div>
        <div className="mt-6 flex flex-col gap-2">
          {barWidths.map((w, i) => (
            <div key={i} className="flex items-center gap-2">
              <div
                className="h-5 bg-secondary animate-pulse rounded-(--border-radius)"
                style={{ width: 40 }}
              />
              <div
                className="h-3 bg-secondary animate-pulse rounded-(--border-radius)"
                style={{ width: w }}
              />
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}
