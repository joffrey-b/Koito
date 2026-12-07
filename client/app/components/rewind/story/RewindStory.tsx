import { useEffect, useMemo, useRef, useState } from "react";
import ReactDOM from "react-dom";
import { average } from "color.js";
import { ChevronLeft, ChevronRight, Pause, Play, X } from "lucide-react";
import type { RewindStats } from "api/api";
import type { TimeUnit } from "~/hooks/useTimeUnit";
import { useAppContext } from "~/providers/AppProvider";
import { buildSlides } from "./storySlides";
import "./story.css";

interface Props {
  open: boolean;
  onClose: () => void;
  // Opens the share preview; the story closes first.
  onShare: () => void;
  stats: RewindStats;
  timeUnit: TimeUnit;
  // Whether the card shows time listened for its top items ("Show time listened?").
  includeTime?: boolean;
  previousLabel?: string;
}

// The Rewind as a story: one full-screen slide at a time, moving on by itself. Tap the right or
// left side to go forward or back, hold to pause, or use the arrow keys, Space and Escape.
export default function RewindStory(props: Props) {
  if (!props.open || typeof document === "undefined") return null;
  return ReactDOM.createPortal(<StoryPlayer {...props} />, document.body);
}

// A press shorter than this is a tap that moves the story; a longer one only pauses it.
const TAP_MS = 250;

function StoryPlayer({
  onClose,
  onShare,
  stats,
  timeUnit,
  includeTime,
  previousLabel,
}: Props) {
  const { dateFormat, clockFormat, weekStart } = useAppContext();
  const [index, setIndex] = useState(0);
  // Paused with the button or Space, and held down on the slide: either one pauses the story.
  const [paused, setPaused] = useState(false);
  const [held, setHeld] = useState(false);
  // Bumped to replay the current slide from its start, e.g. going back on the first slide.
  const [restart, setRestart] = useState(0);
  const [tints, setTints] = useState<Record<string, string>>({});
  const frameRef = useRef<HTMLDivElement>(null);
  const press = useRef<{ time: number } | null>(null);

  const slides = useMemo(
    () =>
      buildSlides({
        stats,
        timeUnit,
        includeTime: includeTime ?? false,
        dateFormat,
        clockFormat,
        weekStart,
        previousLabel,
        onShare,
        onReplay: () => setIndex(0),
        onClose,
      }),
    [
      stats,
      timeUnit,
      includeTime,
      dateFormat,
      clockFormat,
      weekStart,
      previousLabel,
      onShare,
      onClose,
    ],
  );
  const slide = slides[Math.min(index, slides.length - 1)];
  const last = slides.length - 1;

  const next = () => setIndex(Math.min(index + 1, last));
  const prev = () => {
    if (index === 0) setRestart((r) => r + 1);
    else setIndex(index - 1);
  };

  // Background tints from the slides' images, worked out again only when the images change.
  const images = slides
    .filter((s) => s.image)
    .map((s) => `${s.key}=${s.image}`)
    .join("|");
  useEffect(() => {
    let cancelled = false;
    for (const s of slides) {
      if (!s.image) continue;
      average(s.image, { amount: 1 })
        .then((c) => {
          const [r, g, b] = c as [number, number, number];
          if (!cancelled)
            setTints((t) => ({ ...t, [s.key]: `rgb(${r}, ${g}, ${b})` }));
        })
        .catch(() => {});
    }
    return () => {
      cancelled = true;
    };
    // slides is read for its images only, which `images` stands for.
  }, [images]);

  // While the story is open the page behind doesn't scroll, and focus moves into the story; it
  // goes back where it was (the Play button) when the story closes.
  useEffect(() => {
    const overflow = document.body.style.overflow;
    const returnTo = document.activeElement as HTMLElement | null;
    document.body.style.overflow = "hidden";
    frameRef.current?.focus();
    return () => {
      document.body.style.overflow = overflow;
      returnTo?.focus?.();
    };
  }, []);

  // Keeps Tab within the story, which covers the page.
  const trapTab = (e: KeyboardEvent) => {
    const frame = frameRef.current;
    if (!frame) return;
    const focusable = Array.from(
      frame.querySelectorAll<HTMLElement>(
        'button, [href], input, select, textarea, [tabindex]:not([tabindex="-1"])',
      ),
    ).filter((el) => !el.hasAttribute("disabled"));
    const active = document.activeElement;
    if (focusable.length === 0) {
      e.preventDefault();
      frame.focus();
    } else if (
      e.shiftKey &&
      (active === focusable[0] || !frame.contains(active))
    ) {
      e.preventDefault();
      focusable[focusable.length - 1].focus();
    } else if (
      !e.shiftKey &&
      (active === focusable[focusable.length - 1] || !frame.contains(active))
    ) {
      e.preventDefault();
      focusable[0].focus();
    }
  };

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      // The story covers the page, so the page's own shortcuts (e.g. "/" for search) must not
      // open dialogs hidden behind it: listening first on window, the story keeps every key.
      e.stopPropagation();
      // Leave the browser's shortcuts alone, e.g. Alt+Left to go back.
      if (e.altKey || e.ctrlKey || e.metaKey) return;
      const onControl =
        e.target instanceof Element &&
        e.target.closest("button, a, input, select, textarea") !== null;
      switch (e.key) {
        case "Escape":
          e.preventDefault();
          onClose();
          break;
        case "ArrowRight":
          if (!e.repeat) next();
          break;
        case "ArrowLeft":
          if (!e.repeat) prev();
          break;
        case " ":
          // Space presses a focused button; elsewhere it pauses.
          if (!onControl) {
            e.preventDefault();
            setPaused((p) => !p);
          }
          break;
        case "Tab":
          trapTab(e);
          break;
      }
    };
    window.addEventListener("keydown", onKey, true);
    return () => window.removeEventListener("keydown", onKey, true);
  }, [onClose, index, last]);

  const onPointerDown = (e: React.PointerEvent) => {
    if (e.button !== 0) return;
    press.current = { time: performance.now() };
    setHeld(true);
  };
  const onPointerUp = (e: React.PointerEvent) => {
    const started = press.current;
    press.current = null;
    if (!started) return;
    setHeld(false);
    if (performance.now() - started.time < TAP_MS) {
      const rect = e.currentTarget.getBoundingClientRect();
      if (e.clientX - rect.left < rect.width / 3) prev();
      else next();
    }
  };
  const onPointerCancel = () => {
    press.current = null;
    setHeld(false);
  };

  const tint = tints[slide.key] ?? "var(--color-primary)";

  return (
    <div
      className="fixed inset-0 z-[60] flex items-center justify-center bg-black/90"
      role="dialog"
      aria-modal="true"
      aria-label={stats.title.replace(/\s+/g, " ").trim()}
    >
      {/* The frame and its arrows; Tab and the initial focus stay within it. */}
      <div
        ref={frameRef}
        tabIndex={-1}
        className="relative w-full h-full sm:w-auto sm:h-auto outline-none"
      >
        <div className="relative w-full h-full sm:h-[min(92vh,860px)] sm:w-auto sm:aspect-[9/16] sm:rounded-2xl overflow-hidden bg-(--color-bg) color-fg select-none touch-manipulation">
          <div
            className="absolute inset-0 transition-[background] duration-700"
            style={{
              background: `radial-gradient(120% 70% at 50% 0%, ${tint} 0%, transparent 75%)`,
              opacity: 0.45,
            }}
            aria-hidden
          />

          {/* Progress: one bar per slide; the current bar's animation times the slide. */}
          <div className="absolute top-3 left-3 right-3 flex gap-1 z-10">
            {slides.map((s, i) => (
              <div
                key={s.key}
                className="h-1 flex-1 rounded-full bg-(--color-fg-tertiary)/40 overflow-hidden"
              >
                {i < index || (i === index && s.durationMs === undefined) ? (
                  <div className="h-full w-full bg-(--color-fg)" />
                ) : i === index ? (
                  <div
                    key={`${index}-${s.key}-${restart}`}
                    className="h-full bg-(--color-fg) rewind-story-progress"
                    style={{
                      animationDuration: `${s.durationMs}ms`,
                      animationPlayState: paused || held ? "paused" : "running",
                    }}
                    // On the last slide, next() keeps the index: the full bar stays.
                    onAnimationEnd={next}
                  />
                ) : null}
              </div>
            ))}
          </div>

          <div className="absolute top-7 right-3 flex gap-2 z-10">
            <button
              type="button"
              title={paused ? "Play" : "Pause"}
              aria-label={paused ? "Play" : "Pause"}
              className="p-1.5 rounded-full hover:bg-(--color-bg-secondary) cursor-pointer"
              onClick={() => setPaused((p) => !p)}
            >
              {paused ? <Play size={18} /> : <Pause size={18} />}
            </button>
            <button
              type="button"
              title="Close"
              aria-label="Close"
              className="p-1.5 rounded-full hover:bg-(--color-bg-secondary) cursor-pointer"
              onClick={onClose}
            >
              <X size={18} />
            </button>
          </div>

          <div
            className="relative h-full flex items-center justify-center px-8 pt-16 pb-10"
            onPointerDown={onPointerDown}
            onPointerUp={onPointerUp}
            onPointerCancel={onPointerCancel}
            onPointerLeave={onPointerCancel}
            // Holding pauses the story: no long-press menu on phones.
            onContextMenu={(e) => e.preventDefault()}
          >
            <div
              key={`${slide.key}-${restart}`}
              className="rewind-story-enter flex flex-col items-center text-center gap-2 w-full"
            >
              {slide.content}
            </div>
          </div>
        </div>

        {/* Arrows that show the sides can be tapped: outside the frame on large screens, on its
          edges on phones. None before the first slide or after the last one. */}
        {index > 0 && (
          <button
            type="button"
            onClick={prev}
            title="Previous"
            aria-label="Previous slide"
            className={`${arrowClasses} left-2 sm:-left-16`}
          >
            <ChevronLeft size={24} />
          </button>
        )}
        {index < last && (
          <button
            type="button"
            onClick={next}
            title="Next"
            aria-label="Next slide"
            className={`${arrowClasses} right-2 sm:-right-16`}
          >
            <ChevronRight size={24} />
          </button>
        )}
      </div>
    </div>
  );
}

const arrowClasses =
  "absolute z-20 top-1/2 -translate-y-1/2 p-1.5 sm:p-2 rounded-full cursor-pointer " +
  "bg-(--color-bg)/50 sm:bg-(--color-bg-secondary) text-(--color-fg) opacity-70 hover:opacity-100";
