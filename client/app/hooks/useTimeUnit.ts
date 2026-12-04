import { useEffect, useState } from "react";

// Time listened can be shown in minutes, hours or days. Clicking it cycles through them, and the
// choice is remembered in the browser and shared by every page that shows time listened.
export const TIME_UNITS = ["minutes", "hours", "days"] as const;
export type TimeUnit = (typeof TIME_UNITS)[number];

const STORAGE_KEY = "time_listened_unit";

export function useTimeUnit(): [TimeUnit, () => void] {
  const [unit, setUnit] = useState<TimeUnit>("minutes");

  useEffect(() => {
    const saved = localStorage.getItem(STORAGE_KEY);
    if (TIME_UNITS.includes(saved as TimeUnit)) {
      setUnit(saved as TimeUnit);
    }
  }, []);

  const cycleUnit = () => {
    const next = TIME_UNITS[(TIME_UNITS.indexOf(unit) + 1) % TIME_UNITS.length];
    setUnit(next);
    localStorage.setItem(STORAGE_KEY, next);
  };

  return [unit, cycleUnit];
}

// Formats a number of minutes in the given unit, with one decimal where whole numbers would be
// too coarse.
export function formatTimeListened(minutes: number, unit: TimeUnit): string {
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
      return new Intl.NumberFormat().format(minutes);
  }
}

// The unit's name, singular when the formatted value is exactly 1.
export function timeUnitLabel(unit: TimeUnit, formattedValue: string): string {
  return formattedValue === "1" ? unit.slice(0, -1) : unit;
}

export const TIME_UNIT_HINT = "Click to switch between minutes, hours and days";
