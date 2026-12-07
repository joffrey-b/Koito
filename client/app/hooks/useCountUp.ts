import { useEffect, useState } from "react";

function prefersReducedMotion() {
  return (
    typeof window !== "undefined" &&
    window.matchMedia("(prefers-reduced-motion: reduce)").matches
  );
}

// Counts from 0 up to target over durationMs, easing out, for figures revealed in the Rewind story.
// Shows target straight away when the user prefers reduced motion. Restarts when target changes.
export function useCountUp(target: number, durationMs = 1200): number {
  // Starts at the target when there is nothing to animate, so it never flashes 0 first.
  const [value, setValue] = useState(() =>
    prefersReducedMotion() || target <= 0 ? target : 0,
  );

  useEffect(() => {
    if (prefersReducedMotion() || target <= 0) {
      setValue(target);
      return;
    }
    let frame = 0;
    const start = performance.now();
    const step = (now: number) => {
      const t = Math.min(1, (now - start) / durationMs);
      const eased = 1 - Math.pow(1 - t, 3);
      setValue(target * eased);
      if (t < 1) frame = requestAnimationFrame(step);
    };
    frame = requestAnimationFrame(step);
    return () => cancelAnimationFrame(frame);
  }, [target, durationMs]);

  return value;
}
