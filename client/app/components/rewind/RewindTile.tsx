import type { ReactNode } from "react";

// A highlight of the Rewind card: a small label above its content.
export default function RewindTile({
  label,
  children,
  className = "",
}: {
  label: string;
  children: ReactNode;
  className?: string;
}) {
  return (
    <div
      className={`flex flex-col gap-1 p-4 rounded-(--border-radius) border border-(--color-bg-tertiary) ${className}`}
    >
      <h5 className="uppercase text-sm text-(--color-fg-secondary)">{label}</h5>
      {children}
    </div>
  );
}
