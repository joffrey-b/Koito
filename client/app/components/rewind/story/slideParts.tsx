import type { ReactNode } from "react";
import { useCountUp } from "~/hooks/useCountUp";
import {
  formatTimeListened,
  timeUnitLabel,
  type TimeUnit,
} from "~/hooks/useTimeUnit";
import Image from "../../primitives/Image";

// The building blocks of the Rewind story's slides.

export const numberFormatter = new Intl.NumberFormat();
export const count = (n: number) => numberFormatter.format(Math.round(n));
export const plays = (n: number) => `${count(n)} play${n === 1 ? "" : "s"}`;

export function timeText(minutes: number, unit: TimeUnit) {
  const value = formatTimeListened(minutes, unit);
  return `${value} ${timeUnitLabel(unit, value)}`;
}

// A list of names: "A", "A and B", "A, B and C".
export function listNames(names: string[]) {
  if (names.length <= 1) return names.join("");
  return `${names.slice(0, -1).join(", ")} and ${names[names.length - 1]}`;
}

export function CountUp({
  value,
  format,
}: {
  value: number;
  format: (v: number) => string;
}) {
  return <>{format(useCountUp(value))}</>;
}

// Stops taps on buttons from also moving the story.
export const keepTap = {
  onPointerDown: (e: React.PointerEvent) => e.stopPropagation(),
  onPointerUp: (e: React.PointerEvent) => e.stopPropagation(),
};

export function Label({ children }: { children: ReactNode }) {
  return (
    <p className="uppercase tracking-wide text-sm text-(--color-fg-secondary)">
      {children}
    </p>
  );
}

export function Big({ children }: { children: ReactNode }) {
  return (
    <p className="header-font font-semibold text-5xl leading-tight wrap-anywhere">
      {children}
    </p>
  );
}

export function Sub({ children }: { children: ReactNode }) {
  return <p className="text-lg text-(--color-fg-secondary)">{children}</p>;
}

export function TopItemSlide({
  label,
  image,
  title,
  byline,
  detail,
  note,
  then,
}: {
  label: string;
  image?: string;
  title: string;
  byline?: string;
  detail: string;
  note?: string;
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
      {note && <p className="text-lg mt-1">{note}</p>}
      {then && (
        <p className="text-sm text-(--color-fg-secondary) mt-3">{then}</p>
      )}
    </>
  );
}
