// Weekday names, indexed like JavaScript's and Go's weekdays: 0 is Sunday.
export const WEEKDAY_SHORT = ["Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"];
export const WEEKDAY_LONG = [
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

// First day of the week as a weekday index (0 = Sunday). Follows KOITO_WEEK_START, then the
// browser locale, then Monday, like the activity grid.
export function firstWeekday(weekStart: string): number {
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
export function formatHour(hour: number, clockFormat: string, minutes = false) {
  const opts: Intl.DateTimeFormatOptions = minutes
    ? { hour: "numeric", minute: "2-digit" }
    : { hour: "numeric" };
  if (clockFormat === "12h") opts.hour12 = true;
  if (clockFormat === "24h") opts.hour12 = false;
  return new Date(2000, 0, 1, hour).toLocaleTimeString([], opts);
}
