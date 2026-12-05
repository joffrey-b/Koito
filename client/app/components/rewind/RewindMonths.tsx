import { Link } from "react-router";
import { Bar, BarChart, Cell, Tooltip, XAxis, YAxis } from "recharts";
import type { RewindStats } from "api/api";
import { useTheme } from "~/hooks/useTheme";
import {
  formatTimeListened,
  timeUnitLabel,
  type TimeUnit,
} from "~/hooks/useTimeUnit";
import Image from "../primitives/Image";
import { MONTHS, measureMonths } from "./rewindData";

interface Props {
  months: NonNullable<RewindStats["months"]>;
  timeUnit: TimeUnit;
}

type Datum = {
  label: string;
  title: string;
  value: number;
  listens: number;
  seconds: number;
  top: boolean;
};

const numberFormatter = new Intl.NumberFormat();

const plays = (n: number) =>
  `${numberFormatter.format(n)} play${n === 1 ? "" : "s"}`;

// Whole minutes, the same for a bar, its tooltip and the top month, as everywhere in the app.
const minutesOf = (seconds: number) => Math.floor(seconds / 60);

function timeText(seconds: number, unit: TimeUnit) {
  const value = formatTimeListened(minutesOf(seconds), unit);
  return `${value} ${timeUnitLabel(unit, value)}`;
}

// Converts minutes to the chosen unit, for the bars.
function inUnit(minutes: number, unit: TimeUnit) {
  if (unit === "hours") return Math.round((minutes / 60) * 10) / 10;
  if (unit === "days") return Math.round((minutes / 1440) * 100) / 100;
  return minutes;
}

function MonthTooltip({
  active,
  payload,
  timeUnit,
}: {
  active?: boolean;
  payload?: { payload: Datum }[];
  timeUnit: TimeUnit;
}) {
  if (!active || !payload || !payload.length) return null;
  const d = payload[0].payload;
  return (
    <div className="bg-(--color-bg) color-fg border-1 border-(--color-bg-tertiary) px-3 py-2 rounded-lg text-[12px]">
      <p className="text-(--color-fg-secondary)">{d.title}</p>
      <p>
        {plays(d.listens)}
        {d.seconds > 0 && ` · ${timeText(d.seconds, timeUnit)}`}
      </p>
    </div>
  );
}

// The months of a yearly Rewind: time listened (or plays) per month, the top month, and each
// month's most played artist.
export default function RewindMonths({ months, timeUnit }: Props) {
  const { theme } = useTheme();
  const { unit, top: topIndex } = measureMonths(months);
  if (topIndex === -1) return null;

  const data: Datum[] = months.map((m, i) => ({
    label: MONTHS[i].slice(0, 3),
    title: MONTHS[i],
    value:
      unit === "minutes" ? inUnit(minutesOf(m.seconds), timeUnit) : m.listens,
    listens: m.listens,
    seconds: m.seconds,
    top: i === topIndex,
  }));
  const top = months[topIndex];

  return (
    <div className="flex flex-col gap-3">
      <h5 className="uppercase text-(--color-fg-secondary)">Month by month</h5>
      <p className="text-sm">
        <span className="font-semibold">Top month: {MONTHS[topIndex]}</span>
        <span className="text-(--color-fg-secondary)">
          {" · "}
          {plays(top.listens)}
          {top.seconds > 0 && ` · ${timeText(top.seconds, timeUnit)}`}
        </span>
      </p>
      <p className="text-xs text-(--color-fg-secondary)">
        {unit === "minutes"
          ? `Time listened per month, in ${timeUnit}`
          : "Plays per month"}
      </p>
      <BarChart
        style={{ width: "100%", height: "150px", overflow: "visible" }}
        data={data}
        margin={{ top: 5, right: 5, bottom: 0, left: 0 }}
      >
        <XAxis
          dataKey="label"
          interval={0}
          stroke="var(--color-fg-tertiary)"
          tick={{ fontSize: 11 }}
          tickLine={false}
          axisLine={false}
        />
        <YAxis
          stroke="var(--color-fg-tertiary)"
          tick={{ fontSize: 11 }}
          tickLine={false}
          axisLine={false}
          width={40}
        />
        <Tooltip
          content={<MonthTooltip timeUnit={timeUnit} />}
          cursor={{ fill: "var(--color-bg-tertiary)", opacity: 0.4 }}
        />
        <Bar dataKey="value" radius={[3, 3, 0, 0]} isAnimationActive={false}>
          {data.map((d) => (
            <Cell
              key={d.label}
              fill={theme.primary}
              fillOpacity={d.top ? 1 : 0.45}
            />
          ))}
        </Bar>
      </BarChart>
      <div className="grid grid-cols-4 sm:grid-cols-6 gap-3 mt-2">
        {months.map((m, i) => (
          <div
            key={m.month}
            className="flex flex-col items-center gap-1 min-w-0"
          >
            <span className="text-xs text-(--color-fg-secondary)">
              {MONTHS[i].slice(0, 3)}
            </span>
            {m.top_artist ? (
              <Link
                to={`/artist/${m.top_artist.id}`}
                title={`${m.top_artist.name} · ${plays(m.top_artist.listen_count)}`}
                className="flex flex-col items-center gap-1 min-w-0 w-full hover:underline"
              >
                <Image
                  size={56}
                  src={m.top_artist.image.small}
                  alt={m.top_artist.name}
                />
                <span className="text-xs truncate w-full text-center">
                  {m.top_artist.name}
                </span>
              </Link>
            ) : (
              <div
                className="w-[56px] h-[56px] rounded-(--border-radius) border border-dashed border-(--color-bg-tertiary)"
                title="Nothing played"
              />
            )}
          </div>
        ))}
      </div>
    </div>
  );
}
