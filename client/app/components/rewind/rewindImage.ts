import type { RewindStats } from "api/api";
import type { Theme } from "~/styles/themes.css";
import { formatDate } from "~/utils/utils";
import { formatHour, WEEKDAY_LONG } from "~/utils/clock";
import {
  formatTimeListened,
  timeUnitLabel,
  type TimeUnit,
} from "~/hooks/useTimeUnit";
import {
  favouriteTime,
  measureMonths,
  MONTHS,
  parseDay,
  periodSoFar,
} from "./rewindData";

// Draws a Rewind as a 1080 × 1920 PNG, the size of a phone story, in the user's theme, with the
// same fonts as the app. Everything is drawn on a canvas in the browser: no library, no server.

export interface RewindImageOptions {
  stats: RewindStats;
  theme: Theme;
  timeUnit: TimeUnit;
  dateFormat: string;
  clockFormat: string;
}

const W = 1080;
const H = 1920;
const PAD = 80;
const TITLE_FONT = '"League Spartan", sans-serif';
const TEXT_FONT = '"Jost", sans-serif';

const numberFormatter = new Intl.NumberFormat();
const plays = (n: number) =>
  `${numberFormatter.format(n)} play${n === 1 ? "" : "s"}`;

function timeText(minutes: number, unit: TimeUnit) {
  const value = formatTimeListened(minutes, unit);
  return { value, label: timeUnitLabel(unit, value) };
}

async function loadImage(src?: string): Promise<HTMLImageElement | null> {
  if (!src) return null;
  const img = new Image();
  img.src = src;
  try {
    await img.decode();
    return img;
  } catch {
    return null; // missing or broken image: a plain tile is drawn instead
  }
}

function roundedRect(
  ctx: CanvasRenderingContext2D,
  x: number,
  y: number,
  w: number,
  h: number,
  r: number,
) {
  ctx.beginPath();
  ctx.moveTo(x + r, y);
  ctx.arcTo(x + w, y, x + w, y + h, r);
  ctx.arcTo(x + w, y + h, x, y + h, r);
  ctx.arcTo(x, y + h, x, y, r);
  ctx.arcTo(x, y, x + w, y, r);
  ctx.closePath();
}

// Draws img as a square cover, cropped to its centre, with rounded corners.
function drawCover(
  ctx: CanvasRenderingContext2D,
  img: HTMLImageElement | null,
  x: number,
  y: number,
  size: number,
  radius: number,
  placeholder: string,
) {
  ctx.save();
  roundedRect(ctx, x, y, size, size, radius);
  ctx.clip();
  if (img && img.naturalWidth > 0 && img.naturalHeight > 0) {
    const side = Math.min(img.naturalWidth, img.naturalHeight);
    const sx = (img.naturalWidth - side) / 2;
    const sy = (img.naturalHeight - side) / 2;
    ctx.drawImage(img, sx, sy, side, side, x, y, size, size);
  } else {
    ctx.fillStyle = placeholder;
    ctx.fillRect(x, y, size, size);
  }
  ctx.restore();
}

// Shortens text with an ellipsis until it fits in maxWidth with the current font.
function ellipsize(ctx: CanvasRenderingContext2D, text: string, maxWidth: number) {
  if (ctx.measureText(text).width <= maxWidth) return text;
  let end = text.length;
  while (end > 0 && ctx.measureText(text.slice(0, end) + "…").width > maxWidth) {
    end--;
  }
  return text.slice(0, end).trimEnd() + "…";
}

// Sets the largest font size from maxSize down to minSize at which text fits in maxWidth, and
// returns the text, shortened with an ellipsis if even minSize is too wide.
function fitText(
  ctx: CanvasRenderingContext2D,
  text: string,
  maxWidth: number,
  font: (size: number) => string,
  maxSize: number,
  minSize: number,
) {
  for (let size = maxSize; size >= minSize; size -= 2) {
    ctx.font = font(size);
    if (ctx.measureText(text).width <= maxWidth) return text;
  }
  ctx.font = font(minSize);
  return ellipsize(ctx, text, maxWidth);
}

function toBlob(canvas: HTMLCanvasElement): Promise<Blob> {
  return new Promise((resolve, reject) =>
    canvas.toBlob(
      (blob) => (blob ? resolve(blob) : reject(new Error("Could not create the image"))),
      "image/png",
    ),
  );
}

export async function renderRewindImage(o: RewindImageOptions): Promise<Blob> {
  const { stats, theme } = o;
  const artist = stats.top_artists[0]?.item;
  const album = stats.top_albums[0]?.item;
  const track = stats.top_tracks[0]?.item;

  // Use the app's fonts once they are loaded; the canvas falls back to sans-serif otherwise.
  await Promise.all(
    [`600 80px ${TITLE_FONT}`, `400 32px ${TEXT_FONT}`, `500 32px ${TEXT_FONT}`].map((f) =>
      document.fonts.load(f).catch(() => []),
    ),
  );
  const [artistImg, albumImg, trackImg] = await Promise.all([
    loadImage(artist?.image.large),
    loadImage(album?.image.medium),
    loadImage(track?.image.medium),
  ]);

  const canvas = document.createElement("canvas");
  canvas.width = W;
  canvas.height = H;
  const ctx = canvas.getContext("2d");
  if (!ctx) throw new Error("Canvas is not supported");
  ctx.textBaseline = "alphabetic";

  // Background: the theme's colour, with a glow of its primary colour at the top.
  ctx.fillStyle = theme.bg;
  ctx.fillRect(0, 0, W, H);
  const glow = ctx.createLinearGradient(0, 0, 0, H * 0.6);
  glow.addColorStop(0, theme.primary);
  glow.addColorStop(1, theme.bg);
  ctx.globalAlpha = 0.28;
  ctx.fillStyle = glow;
  ctx.fillRect(0, 0, W, H * 0.6);
  ctx.globalAlpha = 1;

  // Title, underlined in the primary colour.
  ctx.fillStyle = theme.fg;
  ctx.textAlign = "left";
  const title = fitText(
    ctx,
    stats.title.replace(/\s+/g, " ").trim(),
    W - 2 * PAD,
    (s) => `600 ${s}px ${TITLE_FONT}`,
    76,
    44,
  );
  ctx.fillText(title, PAD, 170);
  ctx.fillStyle = theme.primary;
  ctx.fillRect(PAD, 196, Math.min(ctx.measureText(title).width, W - 2 * PAD), 6);

  // While the period isn't over, the days it covers so far, between the title and the picture.
  const soFar = periodSoFar(stats);
  if (soFar) {
    ctx.fillStyle = theme.fgSecondary;
    ctx.font = `400 28px ${TEXT_FONT}`;
    ctx.fillText(`So far: ${soFar}`, PAD, 240);
  }

  // Top artist: a large picture, centred, with its name below.
  const artistSize = 600;
  drawCover(ctx, artistImg, (W - artistSize) / 2, 260, artistSize, 28, theme.bgTertiary);
  ctx.textAlign = "center";
  ctx.fillStyle = theme.fgSecondary;
  ctx.font = `500 30px ${TEXT_FONT}`;
  ctx.fillText("TOP ARTIST", W / 2, 935);
  if (artist) {
    ctx.fillStyle = theme.fg;
    ctx.fillText(
      fitText(ctx, artist.name, W - 2 * PAD, (s) => `600 ${s}px ${TITLE_FONT}`, 80, 48),
      W / 2,
      1015,
    );
    ctx.fillStyle = theme.fgSecondary;
    ctx.font = `400 32px ${TEXT_FONT}`;
    ctx.fillText(plays(artist.listen_count), W / 2, 1065);
  }

  // Top album and top track: a cover with its label, title and plays.
  ctx.textAlign = "left";
  const rows: [string, typeof album | typeof track, HTMLImageElement | null][] = [
    ["TOP ALBUM", album, albumImg],
    ["TOP TRACK", track, trackImg],
  ];
  rows.forEach(([label, item, img], i) => {
    if (!item) return;
    const y = 1130 + i * 190;
    const size = 150;
    const textX = PAD + size + 36;
    const textW = W - PAD - textX;
    drawCover(ctx, img, PAD, y, size, 16, theme.bgTertiary);
    ctx.fillStyle = theme.fgSecondary;
    ctx.font = `500 26px ${TEXT_FONT}`;
    ctx.fillText(label, textX, y + 38);
    ctx.fillStyle = theme.fg;
    ctx.fillText(
      fitText(ctx, item.title, textW, (s) => `600 ${s}px ${TITLE_FONT}`, 48, 34),
      textX,
      y + 92,
    );
    ctx.fillStyle = theme.fgSecondary;
    ctx.font = `400 28px ${TEXT_FONT}`;
    ctx.fillText(plays(item.listen_count), textX, y + 134);
  });

  // Three figures: time listened, plays and artists.
  const time = timeText(stats.minutes_listened, o.timeUnit);
  const figures: [string, string][] = [
    [time.value, time.label],
    [numberFormatter.format(stats.plays), stats.plays === 1 ? "play" : "plays"],
    [numberFormatter.format(stats.unique_artists), stats.unique_artists === 1 ? "artist" : "artists"],
  ];
  const colW = (W - 2 * PAD) / figures.length;
  figures.forEach(([value, label], i) => {
    const x = PAD + i * colW + colW / 2;
    ctx.textAlign = "center";
    ctx.fillStyle = theme.fg;
    ctx.fillText(
      fitText(ctx, value, colW - 20, (s) => `600 ${s}px ${TITLE_FONT}`, 68, 40),
      x,
      1580,
    );
    ctx.fillStyle = theme.primary;
    ctx.fillRect(x - 40, 1598, 80, 5);
    ctx.fillStyle = theme.fgSecondary;
    ctx.font = `400 30px ${TEXT_FONT}`;
    ctx.fillText(label, x, 1645);
  });

  // Up to three highlights, as "label  value" lines, the most telling first. A yearly image has
  // its top month, so its biggest day, one day of the year, is usually left out.
  const lines: [string, string][] = [];
  const favourite = favouriteTime(stats.habits);
  if (favourite) {
    lines.push([
      "Favourite time",
      `${WEEKDAY_LONG[favourite.weekday]}s, ${formatHour(favourite.hour, o.clockFormat)}`,
    ]);
  }
  if (stats.best_discovery) lines.push(["Best discovery", stats.best_discovery.name]);
  if (stats.months) {
    const { top } = measureMonths(stats.months);
    if (top !== -1) lines.push(["Top month", MONTHS[top]]);
  }
  const biggestDay = stats.biggest_day && parseDay(stats.biggest_day.date);
  if (biggestDay) lines.push(["Biggest day", formatDate(biggestDay, o.dateFormat)]);
  ctx.textAlign = "left";
  lines.slice(0, 3).forEach(([label, value], i) => {
    const y = 1725 + i * 52;
    ctx.fillStyle = theme.fgSecondary;
    ctx.font = `400 30px ${TEXT_FONT}`;
    ctx.fillText(label, PAD, y);
    ctx.fillStyle = theme.fg;
    const valueX = PAD + 280;
    ctx.font = `500 30px ${TEXT_FONT}`;
    ctx.fillText(ellipsize(ctx, value, W - PAD - valueX), valueX, y);
  });

  // Signature.
  ctx.textAlign = "right";
  ctx.fillStyle = theme.fgTertiary;
  ctx.font = `500 28px ${TITLE_FONT}`;
  ctx.fillText("Koito", W - PAD, H - 50);

  return toBlob(canvas);
}
