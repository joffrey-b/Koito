import type {
  ArtistPlace,
  ListeningHabits,
  RewindStats,
  Track,
} from "api/api";

// Helpers shared by the Rewind card, its story and its shareable image, so all show the same
// things.

const numberFormatter = new Intl.NumberFormat();

// The period of a Rewind, from its title: "2025" or "November 2026".
export function periodLabel(stats: RewindStats): string {
  return stats.title
    .replace(/^Your\s+/, "")
    .replace(/\s+Rewind$/, "")
    .trim();
}

// "Dec 9" for 2026-12-09.
export function shortDay(date: string): string {
  const d = parseDay(date);
  return d ? `${MONTHS[d.getMonth()].slice(0, 3)} ${d.getDate()}` : date;
}

// For a period not over, the days it covers so far: "January 1 – December 9" for a year,
// "December 1 – December 9" for a month; null once it is over.
export function periodSoFar(stats: RewindStats): string | null {
  const until = stats.until && parseDay(stats.until);
  if (!until) return null;
  const from = stats.months ? "January 1" : `${MONTHS[until.getMonth()]} 1`;
  return `${from} – ${MONTHS[until.getMonth()]} ${until.getDate()}`;
}

// The period's name, with the day it goes up to while it isn't over: "2026 (to Dec 9)".
export function periodLabelSoFar(stats: RewindStats): string {
  return stats.until
    ? `${periodLabel(stats)} (to ${shortDay(stats.until)})`
    : periodLabel(stats);
}

// How an artist of the period's top list moved since the period before: "▲ 4" when it climbed
// 4 places, "▼ 2" when it dropped 2, "=" when it kept its place, null when it wasn't played then.
export function rankMove(place: ArtistPlace): string | null {
  if (place.previous_rank === 0) return null;
  const places = place.previous_rank - place.rank;
  if (places > 0) return `▲ ${places}`;
  if (places < 0) return `▼ ${-places}`;
  return "=";
}

// "year" for a yearly Rewind, which has months, "month" otherwise.
export function periodNoun(stats: RewindStats): "year" | "month" {
  return stats.months ? "year" : "month";
}

// The names of a track's artists: "A, B".
export function artistNames(track: Track): string {
  return track.artists?.map((a) => a.name).join(", ") ?? "";
}

// 1st, 2nd, 3rd, 4th… 11th, 12th, 13th… 21st.
export function ordinal(n: number): string {
  const formatted = numberFormatter.format(n);
  const lastTwo = n % 100;
  if (lastTwo >= 11 && lastTwo <= 13) return `${formatted}th`;
  switch (n % 10) {
    case 1:
      return `${formatted}st`;
    case 2:
      return `${formatted}nd`;
    case 3:
      return `${formatted}rd`;
    default:
      return `${formatted}th`;
  }
}

// Whether the most plays of a track in one day are those of the plays in a row (the same track,
// on the same day), so both are told together.
export function repeatSameDay(stats: RewindStats): boolean {
  const { on_repeat, track_day } = stats;
  return (
    !!on_repeat &&
    !!track_day &&
    on_repeat.track.id === track_day.track.id &&
    on_repeat.date === track_day.date
  );
}

// How much of the listening went to the top artists: the share of plays crediting at least one
// of them, and what that says about the listener. null when every artist is a top artist, as the
// share would always be 100%.
export function topArtistsShare(
  stats: RewindStats,
): { percent: number; label: string; text: string } | null {
  if (stats.plays <= 0 || stats.unique_artists <= stats.top_artists.length) {
    return null;
  }
  const percent = Math.round((stats.top_artists_plays / stats.plays) * 100);
  const top = `your top ${stats.top_artists.length} artists`;
  if (percent >= 50) {
    return {
      percent,
      label: "Loyal listener",
      text: `You stick with ${top}`,
    };
  }
  if (percent < 25) {
    return {
      percent,
      label: "Explorer",
      text: `You spread your listening well beyond ${top}`,
    };
  }
  return {
    percent,
    label: "Balanced listener",
    text: `You split your time between ${top} and the rest`,
  };
}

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
