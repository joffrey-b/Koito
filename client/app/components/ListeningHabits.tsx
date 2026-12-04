import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Bar, BarChart, Tooltip, XAxis, YAxis } from "recharts";
import {
  apiFetch,
  type HabitBucket,
  type ListeningHabits as Habits,
} from "api/api";
import { useAppContext } from "~/providers/AppProvider";
import { useTheme } from "~/hooks/useTheme";
import CardHeader from "./primitives/CardHeader";

interface Props {
  period: string;
}

type Metric = "minutes" | "plays";

type Datum = {
  label: string; // axis tick
  title: string; // tooltip heading
  listens: number;
  minutes: number;
  value: number; // what the bar shows, for the selected metric
};

const header = "Listening habits";

// The card follows the period picked on the home page; its title says which one, as the
// period selector is far above the card.
const PERIOD_LABELS: Record<string, string> = {
  day: "Day",
  week: "Week",
  month: "Month",
  year: "Year",
  all_time: "All time",
};

function cardTitle(period: string): string {
  const label = PERIOD_LABELS[period];
  return label ? `${header} · ${label}` : header;
}

// Indexed like JavaScript's and Go's weekdays: 0 is Sunday.
const WEEKDAY_SHORT = ["Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"];
const WEEKDAY_LONG = [
  "Sunday",
  "Monday",
  "Tuesday",
  "Wednesday",
  "Thursday",
  "Friday",
  "Saturday",
];
const WEEK_START_ISO: Record<string, number> = {
  Monday: 1,
  Tuesday: 2,
  Wednesday: 3,
  Thursday: 4,
  Friday: 5,
  Saturday: 6,
  Sunday: 7,
};

const numberFormatter = new Intl.NumberFormat();

// First day of the week as a weekday index (0 = Sunday). Follows KOITO_WEEK_START, then the
// browser locale, then Monday, like the activity grid.
function firstWeekday(weekStart: string): number {
  let iso = WEEK_START_ISO[weekStart] ?? 0;
  if (!iso) {
    iso = 1;
    try {
      // getWeekInfo isn't in TypeScript's types yet, and isn't available in Firefox.
      const locale = new Intl.Locale(navigator.language) as Intl.Locale & {
        getWeekInfo?: () => { firstDay: number };
      };
      iso = locale.getWeekInfo?.().firstDay ?? 1;
    } catch {
      iso = 1;
    }
  }
  return iso % 7;
}

// Formats an hour of the day following KOITO_CLOCK_FORMAT, or the browser locale when unset.
function formatHour(hour: number, clockFormat: string, minutes = false) {
  const opts: Intl.DateTimeFormatOptions = minutes
    ? { hour: "numeric", minute: "2-digit" }
    : { hour: "numeric" };
  if (clockFormat === "12h") opts.hour12 = true;
  if (clockFormat === "24h") opts.hour12 = false;
  return new Date(2000, 0, 1, hour).toLocaleTimeString([], opts);
}

function toDatum(
  bucket: HabitBucket,
  label: string,
  title: string,
  metric: Metric,
): Datum {
  const minutes = Math.round(bucket.seconds / 60);
  return {
    label,
    title,
    listens: bucket.listens,
    minutes,
    value: metric === "minutes" ? minutes : bucket.listens,
  };
}

function HabitTooltip({
  active,
  payload,
}: {
  active?: boolean;
  payload?: { payload: Datum }[];
}) {
  if (!active || !payload || !payload.length) {
    return null;
  }
  const d = payload[0].payload;
  return (
    <div className="bg-(--color-bg) color-fg border-1 border-(--color-bg-tertiary) px-3 py-2 rounded-lg text-[12px]">
      <p className="text-(--color-fg-secondary)">{d.title}</p>
      <p>
        <span className="text-(--color-primary) font-semibold">
          {numberFormatter.format(d.listens)}
        </span>{" "}
        play{d.listens !== 1 ? "s" : ""}
        {d.minutes > 0 && (
          <>
            {" · "}
            <span className="text-(--color-primary) font-semibold">
              {numberFormatter.format(d.minutes)}
            </span>{" "}
            min
          </>
        )}
      </p>
    </div>
  );
}

function HabitChart({
  data,
  color,
  tickInterval,
}: {
  data: Datum[];
  color: string;
  tickInterval: number;
}) {
  return (
    <BarChart
      style={{ width: "100%", height: "140px", overflow: "visible" }}
      data={data}
      margin={{ top: 10, right: 5, bottom: 0, left: 0 }}
    >
      <XAxis
        dataKey="label"
        interval={tickInterval}
        stroke="var(--color-fg-tertiary)"
        tick={{ fontSize: 11 }}
        tickLine={false}
        axisLine={false}
      />
      <YAxis
        allowDecimals={false}
        stroke="var(--color-fg-tertiary)"
        tick={{ fontSize: 11 }}
        tickLine={false}
        axisLine={false}
        width={40}
      />
      <Tooltip
        content={<HabitTooltip />}
        cursor={{ fill: "var(--color-bg-tertiary)", opacity: 0.4 }}
      />
      <Bar
        dataKey="value"
        fill={color}
        radius={[3, 3, 0, 0]}
        isAnimationActive={false}
      />
    </BarChart>
  );
}

export default function ListeningHabits({ period }: Props) {
  const { isPending, isError, data, error } = useQuery({
    queryKey: ["listening-habits", period],
    queryFn: () =>
      apiFetch<Habits>("/apis/web/v1/listening-habits", { period }),
  });
  const { clockFormat, weekStart } = useAppContext();
  const { theme } = useTheme();
  const [metric, setMetric] = useState<Metric>("minutes");

  const cardClasses = "w-full min-w-[350px] max-w-[750px]";

  if (isPending) {
    return <ListeningHabitsSkeleton period={period} />;
  } else if (isError) {
    return (
      <div className={cardClasses}>
        <CardHeader isOffset>{cardTitle(period)}</CardHeader>
        <p className="error ml-6 mt-4">Error: {error.message}</p>
      </div>
    );
  }

  const totalListens = data.by_hour.reduce((n, b) => n + b.listens, 0);
  if (totalListens === 0) {
    return (
      <div className={cardClasses}>
        <CardHeader isOffset>{cardTitle(period)}</CardHeader>
        <p className="ml-6 mt-6">Nothing to show</p>
      </div>
    );
  }

  // Without track durations there is nothing to show in minutes.
  const hasDurations = data.by_hour.some((b) => b.seconds > 0);
  const shown: Metric = hasDurations ? metric : "plays";

  const hours = data.by_hour.map((bucket, hour) =>
    toDatum(
      bucket,
      formatHour(hour, clockFormat),
      `${formatHour(hour, clockFormat, true)} – ${formatHour((hour + 1) % 24, clockFormat, true)}`,
      shown,
    ),
  );
  const first = firstWeekday(weekStart);
  const weekdays = Array.from({ length: 7 }, (_, i) => {
    const day = (first + i) % 7;
    return toDatum(
      data.by_weekday[day],
      WEEKDAY_SHORT[day],
      WEEKDAY_LONG[day],
      shown,
    );
  });

  const toggleClasses = (active: boolean) =>
    `px-2 py-0.5 rounded-md ${
      active
        ? "bg-(--color-bg-secondary) color-fg"
        : "color-fg-tertiary hover:cursor-pointer"
    }`;

  return (
    <div className={`flex flex-col items-start ${cardClasses}`}>
      <div className="flex w-full items-baseline justify-between">
        <CardHeader isOffset>{cardTitle(period)}</CardHeader>
        {hasDurations && (
          <div className="flex gap-1 text-[12px] mr-2">
            {(["minutes", "plays"] as Metric[]).map((m) => (
              <button
                key={m}
                className={toggleClasses(shown === m)}
                onClick={() => setMetric(m)}
                disabled={shown === m}
              >
                {m === "minutes" ? "Minutes" : "Plays"}
              </button>
            ))}
          </div>
        )}
      </div>
      <div className="flex flex-col md:flex-row gap-6 w-full text-[12px] p-6 card">
        <div className="flex-[3] min-w-0">
          <p className="color-fg-secondary mb-2">By hour of the day</p>
          <HabitChart data={hours} color={theme.primary} tickInterval={5} />
        </div>
        <div className="flex-[2] min-w-0">
          <p className="color-fg-secondary mb-2">By day of the week</p>
          <HabitChart data={weekdays} color={theme.primary} tickInterval={0} />
        </div>
      </div>
    </div>
  );
}

function ListeningHabitsSkeleton({ period }: Props) {
  return (
    <div className="flex flex-col items-start w-full min-w-[350px] max-w-[750px]">
      <CardHeader isOffset>{cardTitle(period)}</CardHeader>
      <div className="flex flex-col md:flex-row gap-6 w-full p-6 card">
        <div className="flex-[3] h-[160px] bg rounded-(--border-radius) animate-pulse" />
        <div className="flex-[2] h-[160px] bg rounded-(--border-radius) animate-pulse" />
      </div>
    </div>
  );
}
