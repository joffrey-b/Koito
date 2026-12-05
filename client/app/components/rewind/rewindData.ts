import type { ListeningHabits } from "api/api";

// Helpers shared by the Rewind card and its shareable image, so both show the same things.

// Parses YYYY-MM-DD as a local calendar date; null for anything else, including impossible dates.
export function parseDay(date: string): Date | null {
  const m = date.match(/^(\d{4})-(\d{2})-(\d{2})$/);
  if (!m) return null;
  const [y, mo, d] = [Number(m[1]), Number(m[2]) - 1, Number(m[3])];
  const day = new Date(y, mo, d);
  return day.getFullYear() === y && day.getMonth() === mo && day.getDate() === d
    ? day
    : null;
}

// Index of the largest value; the first one wins ties. -1 when all are 0.
export function peak(values: number[]): number {
  let best = -1;
  values.forEach((v, i) => {
    if (v > 0 && (best === -1 || v > values[best])) best = i;
  });
  return best;
}

// The day of the week (0 = Sunday) and hour of the day with the most plays, or null without any.
export function favouriteTime(
  habits?: ListeningHabits,
): { weekday: number; hour: number } | null {
  if (!habits) return null;
  const weekday = peak(habits.by_weekday.map((b) => b.listens));
  const hour = peak(habits.by_hour.map((b) => b.listens));
  return weekday === -1 || hour === -1 ? null : { weekday, hour };
}

// How a year's months are measured: in time listened when every month with plays has track
// durations, in plays otherwise, as a month of plays without durations (e.g. imported ones) would
// show an empty bar and could never be the top month. top is the index of the top month, from the
// exact seconds or plays, or -1 when nothing was played.
export function measureMonths(months: { listens: number; seconds: number }[]): {
  unit: "minutes" | "plays";
  top: number;
} {
  const useTime =
    months.some((m) => m.seconds > 0) &&
    months.every((m) => m.listens === 0 || m.seconds > 0);
  return {
    unit: useTime ? "minutes" : "plays",
    top: peak(months.map((m) => (useTime ? m.seconds : m.listens))),
  };
}

export const MONTHS = [
  "January",
  "February",
  "March",
  "April",
  "May",
  "June",
  "July",
  "August",
  "September",
  "October",
  "November",
  "December",
];
