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

// The value a month's bar shows: minutes when the year has track durations, plays otherwise.
export function monthValues(
  months: { listens: number; seconds: number }[],
): { values: number[]; unit: "minutes" | "plays" } {
  const hasTime = months.some((m) => m.seconds > 0);
  return hasTime
    ? { values: months.map((m) => Math.round(m.seconds / 60)), unit: "minutes" }
    : { values: months.map((m) => m.listens), unit: "plays" };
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
