import { useCallback, useEffect, useState } from "react";
import { Link } from "react-router";
import {
  deleteListenAt,
  getDuplicates,
  mergeAlbums,
  mergeArtists,
  mergeTracks,
  type Duplicate,
  type DuplicatesResponse,
  type QuickRepeat,
} from "api/api";
import { useAppContext } from "~/providers/AppProvider";
import { formatDate } from "~/utils/utils";
import SubHeader from "../primitives/SubHeader";
import { AsyncButton } from "../AsyncButton";

// Lists the artists, albums and tracks that are most likely duplicates, to merge, and the listens
// logged twice within seconds, to delete. Groups marked as not duplicates are remembered in this
// browser.

type Section = "artists" | "albums" | "tracks" | "repeats";
type GroupSection = Exclude<Section, "repeats">;

interface Props {
  // Called when a link to an item is followed, so the settings modal can close.
  onNavigate?: () => void;
}

const DISMISSED_KEY = "koito-dismissed-duplicates";
const numberFormatter = new Intl.NumberFormat();
const plays = (n: number) =>
  `${numberFormatter.format(n)} play${n === 1 ? "" : "s"}`;

const SECTIONS: { id: Section; label: string }[] = [
  { id: "artists", label: "Artists" },
  { id: "albums", label: "Albums" },
  { id: "tracks", label: "Tracks" },
  { id: "repeats", label: "Repeated listens" },
];

const EXPLANATIONS: Record<Section, string> = {
  artists:
    "Artists whose names are the same once capitals, accents, spaces and punctuation are set aside.",
  albums:
    "Albums with the same title by the same main artist, compared the same way. Other editions, such as deluxe or live ones, have other titles and aren't listed.",
  tracks:
    "Songs with the same title on albums with the same title by the same main artist, compared the same way, with or without a featured-artist credit, when the featured artists agree. Merge duplicate albums first: their songs then sit on the same album.",
  repeats:
    "The same song logged again less than 10 seconds after itself: most likely one play counted twice. Deleting removes that second listen.",
};

// A group is identified by its section and the IDs in it, so that a group that changes (an entry
// added or merged away) is shown again even if it was marked as not duplicates.
function groupKey(section: GroupSection, group: Duplicate[]) {
  return `${section}:${group
    .map((d) => d.id)
    .sort((a, b) => a - b)
    .join(",")}`;
}

function loadDismissed(): Set<string> {
  try {
    return new Set(JSON.parse(localStorage.getItem(DISMISSED_KEY) ?? "[]"));
  } catch {
    return new Set();
  }
}

function saveDismissed(dismissed: Set<string>) {
  try {
    localStorage.setItem(DISMISSED_KEY, JSON.stringify([...dismissed]));
  } catch {
    // Private browsing or storage full: only this visit remembers it.
  }
}

async function errorOf(r: Response) {
  try {
    return (await r.json()).error ?? r.statusText;
  } catch {
    return r.statusText;
  }
}

export default function Duplicates({ onNavigate }: Props) {
  const { dateFormat, clockFormat } = useAppContext();
  const [section, setSection] = useState<Section>("artists");
  const [data, setData] = useState<DuplicatesResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [dismissed, setDismissed] = useState<Set<string>>(new Set());
  const [showDismissed, setShowDismissed] = useState(false);
  // The entry to keep in each group, when another than the suggested one was picked.
  const [keep, setKeep] = useState<Record<string, number>>({});
  const [busy, setBusy] = useState<string | null>(null);
  // The repeat whose Delete button was clicked once and asks to be clicked again.
  const [confirming, setConfirming] = useState<string | null>(null);
  useEffect(() => {
    if (!confirming) return;
    const timer = setTimeout(() => setConfirming(null), 3000);
    return () => clearTimeout(timer);
  }, [confirming]);
  const [actionError, setActionError] = useState<Record<string, string>>({});

  const load = useCallback(() => {
    setLoading(true);
    setError("");
    return getDuplicates()
      .then(setData)
      .catch((err) =>
        setError(err instanceof Error ? err.message : String(err)),
      )
      .finally(() => setLoading(false));
  }, []);

  useEffect(() => {
    setDismissed(loadDismissed());
    load();
  }, [load]);

  const setDismissedKey = (key: string, value: boolean) => {
    const next = new Set(dismissed);
    if (value) next.add(key);
    else next.delete(key);
    setDismissed(next);
    saveDismissed(next);
  };

  const groupsOf = (s: GroupSection) => data?.[s] ?? [];
  const visible = (s: GroupSection) =>
    groupsOf(s).filter((g) => showDismissed || !dismissed.has(groupKey(s, g)));
  const countOf = (s: Section) =>
    s === "repeats"
      ? (data?.repeats_total ?? 0)
      : groupsOf(s).filter((g) => !dismissed.has(groupKey(s, g))).length;

  const merge = async (s: GroupSection, group: Duplicate[], keepId: number) => {
    const key = groupKey(s, group);
    setBusy(key);
    setActionError((e) => ({ ...e, [key]: "" }));
    try {
      for (const d of group) {
        if (d.id === keepId) continue;
        const r =
          s === "artists"
            ? await mergeArtists(d.id, keepId, false)
            : s === "albums"
              ? await mergeAlbums(d.id, keepId, false)
              : await mergeTracks(d.id, keepId);
        if (!r.ok) throw new Error(await errorOf(r));
      }
      await load();
    } catch (err) {
      setActionError((e) => ({
        ...e,
        [key]: err instanceof Error ? err.message : String(err),
      }));
      await load();
    } finally {
      setBusy(null);
    }
  };

  const deleteRepeats = async (repeats: QuickRepeat[], key: string) => {
    setBusy(key);
    setActionError((e) => ({ ...e, [key]: "" }));
    try {
      for (const r of repeats) {
        const resp = await deleteListenAt(r.track_id, r.listened_at);
        if (!resp.ok) throw new Error(await errorOf(resp));
      }
    } catch (err) {
      setActionError((e) => ({
        ...e,
        [key]: err instanceof Error ? err.message : String(err),
      }));
    } finally {
      await load();
      setBusy(null);
    }
  };

  const when = (unix: number) => {
    const d = new Date(unix * 1000);
    const opts: Intl.DateTimeFormatOptions = {
      hour: "numeric",
      minute: "2-digit",
      second: "2-digit",
    };
    if (clockFormat === "12h") opts.hour12 = true;
    if (clockFormat === "24h") opts.hour12 = false;
    return `${formatDate(d, dateFormat)} ${d.toLocaleTimeString([], opts)}`;
  };

  const tabClasses = (active: boolean) =>
    `px-3 py-1 rounded-md border border-(--color-bg-tertiary) ${
      active
        ? "bg-(--color-bg-secondary)"
        : "hover:bg-(--color-bg-secondary) cursor-pointer"
    }`;

  const describe = (s: GroupSection, d: Duplicate) => {
    const parts: string[] = [];
    if (s === "albums" && d.artists?.length) parts.push(d.artists[0]);
    if (s === "tracks") {
      if (d.artists?.length) parts.push(d.artists.join(", "));
      if (d.album) parts.push(`on ${d.album}`);
    }
    parts.push(plays(d.listens));
    return parts.join(" · ");
  };
  const linkOf = (s: GroupSection, d: Duplicate) =>
    `/${s === "artists" ? "artist" : s === "albums" ? "album" : "track"}/${d.id}`;

  const renderGroups = (s: GroupSection) => {
    const groups = visible(s);
    const hidden = groupsOf(s).length - groups.length;
    return (
      <>
        {groups.length === 0 && (
          <p>
            No possible duplicates
            {hidden > 0 ? ` (${hidden} marked as not duplicates)` : ""}.
          </p>
        )}
        <ul className="flex flex-col gap-3">
          {groups.map((group) => {
            const key = groupKey(s, group);
            const keepId = keep[key] ?? group[0].id;
            const kept = group.find((d) => d.id === keepId) ?? group[0];
            const isDismissed = dismissed.has(key);
            return (
              <li
                key={key}
                className="flex flex-col gap-2 p-3 rounded-md border border-(--color-bg-tertiary)"
              >
                {group.map((d, i) => (
                  <label key={d.id} className="flex items-start gap-2 min-w-0">
                    <input
                      type="radio"
                      className="mt-1.5"
                      name={key}
                      checked={d.id === keepId}
                      onChange={() => setKeep((k) => ({ ...k, [key]: d.id }))}
                    />
                    <span className="min-w-0">
                      <Link
                        to={linkOf(s, d)}
                        onClick={onNavigate}
                        className="hover:underline break-words"
                      >
                        {d.name}
                      </Link>
                      {i === 0 && (
                        <span className="text-xs text-(--color-fg-secondary)">
                          {" "}
                          (suggested)
                        </span>
                      )}
                      <span className="block text-xs text-(--color-fg-secondary)">
                        {describe(s, d)}
                      </span>
                    </span>
                  </label>
                ))}
                <div className="flex flex-wrap items-center gap-2">
                  {/* Keyed by the entry to keep, so that picking another one while the
                      button asks for confirmation starts over, naming the new one. */}
                  <AsyncButton
                    key={keepId}
                    confirm
                    loading={busy === key}
                    disabled={busy !== null && busy !== key}
                    onClick={() => merge(s, group, keepId)}
                  >
                    Merge into “{kept.name}”
                  </AsyncButton>
                  <button
                    className="text-sm hover:underline text-(--color-fg-secondary)"
                    onClick={() => setDismissedKey(key, !isDismissed)}
                  >
                    {isDismissed ? "Show again" : "Not duplicates"}
                  </button>
                </div>
                {actionError[key] && (
                  <p className="error text-sm">Error: {actionError[key]}</p>
                )}
              </li>
            );
          })}
        </ul>
      </>
    );
  };

  const renderRepeats = () => {
    const repeats = data?.repeats ?? [];
    const total = data?.repeats_total ?? 0;
    if (total === 0) return <p>No repeated listens.</p>;
    return (
      <>
        <div className="flex items-center gap-3">
          <AsyncButton
            confirm
            loading={busy === "repeats:all"}
            disabled={busy !== null && busy !== "repeats:all"}
            onClick={() => deleteRepeats(repeats, "repeats:all")}
          >
            Delete{" "}
            {repeats.length === total ? "all" : `these ${repeats.length}`}
          </AsyncButton>
          {total > repeats.length && (
            <span className="text-sm text-(--color-fg-secondary)">
              {numberFormatter.format(total)} in all, the first {repeats.length}{" "}
              shown
            </span>
          )}
        </div>
        {actionError["repeats:all"] && (
          <p className="error text-sm">Error: {actionError["repeats:all"]}</p>
        )}
        <ul className="flex flex-col">
          {repeats.map((r) => {
            const key = `repeat:${r.track_id}:${r.listened_at}`;
            return (
              <li
                key={key}
                className="flex items-center justify-between gap-3 py-2 border-b border-(--color-bg-tertiary)"
              >
                <div className="min-w-0">
                  <Link
                    to={`/track/${r.track_id}`}
                    onClick={onNavigate}
                    className="block truncate hover:underline"
                  >
                    {r.title || `Track ${r.track_id}`}
                  </Link>
                  <p className="text-xs text-(--color-fg-secondary) truncate">
                    {r.artists?.length ? `${r.artists.join(", ")} · ` : ""}
                    {when(r.listened_at)}, {r.gap} s after the same song
                  </p>
                  {actionError[key] && (
                    <p className="error text-xs">Error: {actionError[key]}</p>
                  )}
                </div>
                <button
                  className={`text-sm whitespace-nowrap hover:underline disabled:opacity-50 ${
                    confirming === key ? "text-(--color-error)" : ""
                  }`}
                  disabled={busy !== null}
                  onClick={() => {
                    if (confirming !== key) {
                      setConfirming(key);
                      return;
                    }
                    setConfirming(null);
                    deleteRepeats([r], key);
                  }}
                >
                  {busy === key
                    ? "Deleting…"
                    : confirming === key
                      ? "Are you sure?"
                      : "Delete"}
                </button>
              </li>
            );
          })}
        </ul>
      </>
    );
  };

  const anyDismissed =
    section !== "repeats" &&
    groupsOf(section).some((g) => dismissed.has(groupKey(section, g)));

  return (
    <div className="flex flex-col gap-4">
      <SubHeader>Duplicates</SubHeader>
      <div className="flex flex-wrap gap-2">
        {SECTIONS.map(({ id, label }) => (
          <button
            key={id}
            className={tabClasses(section === id)}
            onClick={() => setSection(id)}
            disabled={section === id}
          >
            {label}
            {data && ` (${numberFormatter.format(countOf(id))})`}
          </button>
        ))}
      </div>
      <p className="text-sm text-(--color-fg-secondary)">
        {EXPLANATIONS[section]}
        {section !== "repeats" &&
          " The suggested entry to keep comes first: for songs, the one with the most featured artists, credited in its title if possible; otherwise the most played. Merging moves every listen to the entry you keep, which keeps the other names too, so that new listens under them go to it. It can't be undone."}
      </p>
      {anyDismissed && (
        <label className="flex items-center gap-2 text-sm">
          <input
            type="checkbox"
            checked={showDismissed}
            onChange={(e) => setShowDismissed(e.target.checked)}
          />
          Show the groups marked as not duplicates
        </label>
      )}
      {loading && !data ? (
        <p>Loading...</p>
      ) : error ? (
        <p className="error">Error: {error}</p>
      ) : section === "repeats" ? (
        renderRepeats()
      ) : (
        renderGroups(section)
      )}
    </div>
  );
}
