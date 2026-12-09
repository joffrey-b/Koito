import { useEffect, useState } from "react";
import {
  createTopPlaylist,
  previewTopPlaylist,
  type PlaylistEntry,
  type PlaylistPlan,
  type PlaylistResult,
} from "api/api";
import { Modal } from "../modals/Modal";
import SubHeader from "../primitives/SubHeader";
import { AsyncButton } from "../AsyncButton";
import { useAppContext } from "~/providers/AppProvider";

// Makes a playlist of the period's top tracks on the Subsonic server Koito is configured with:
// first a preview of the songs found in the library, then the playlist itself.

interface Props {
  open: boolean;
  setOpen: (open: boolean) => void;
  year: number;
  month?: number; // the whole year without it
  period: string; // "2025" or "November 2026"
}

const MAX_SONGS = 500;
const SETUP_DOCS = "https://koito.io/quickstart/navidrome/";

function artists(e: PlaylistEntry) {
  return e.artists.join(", ");
}

// How a song was chosen, when not simply on the same album.
function ruleNote(e: PlaylistEntry) {
  if (!e.song) return "";
  switch (e.rule) {
    case "edition_aside":
    case "only_version":
      return `on “${e.song.album}”`;
    case "most_played":
      return `on “${e.song.album}”, the version played the most`;
    default:
      return "";
  }
}

// What is still needed to make playlists: the Subsonic settings, a login, or both, as steps.
function SetupSteps({
  period,
  setUp,
  logIn,
}: {
  period: string;
  setUp: boolean;
  logIn: boolean;
}) {
  const steps: React.ReactNode[] = [];
  if (setUp) {
    steps.push(
      <>
        Give Koito your Subsonic server: set <code>KOITO_SUBSONIC_URL</code> and{" "}
        <code>KOITO_SUBSONIC_PARAMS</code> (the settings Koito also fetches
        images with) in its configuration, such as your docker compose file,
        then restart Koito.{" "}
        <a
          href={SETUP_DOCS}
          target="_blank"
          rel="noreferrer"
          className="underline"
        >
          How to set them
        </a>
      </>,
    );
  }
  if (logIn) {
    steps.push(
      <>
        Log in, as a playlist is written to that server: close this window, open
        Koito's Settings from the menu (or press{" "}
        <kbd className="px-1 text-sm rounded bg-(--color-bg-tertiary) text-(--color-fg) border border-[var(--color-fg)]">
          \
        </kbd>{" "}
        on a keyboard), log in from the Account tab, then come back here.
      </>,
    );
  }
  return (
    <div className="flex flex-col gap-3">
      <p>
        Koito can make a playlist of your top songs of {period} on your Subsonic
        server, such as Navidrome.
      </p>
      {steps.length === 1 ? (
        <p className="text-sm text-(--color-fg-secondary)">
          To use it: {steps[0]}
        </p>
      ) : (
        <>
          <p className="text-sm text-(--color-fg-secondary)">To use it:</p>
          <ol className="list-decimal pl-6 flex flex-col gap-2 text-sm text-(--color-fg-secondary)">
            {steps.map((step, i) => (
              <li key={i}>{step}</li>
            ))}
          </ol>
        </>
      )}
    </div>
  );
}

export default function PlaylistModal({
  open,
  setOpen,
  year,
  month,
  period,
}: Props) {
  const { user, playlistsEnabled } = useAppContext();
  const [songs, setSongs] = useState("50");
  const [name, setName] = useState("");
  const [plan, setPlan] = useState<PlaylistPlan | null>(null);
  const [result, setResult] = useState<PlaylistResult | null>(null);
  const [loading, setLoading] = useState<"preview" | "create" | null>(null);
  const [error, setError] = useState("");

  // A new period starts over.
  useEffect(() => {
    if (!open) return;
    setName(`Your Top Songs ${period}`);
    setPlan(null);
    setResult(null);
    setError("");
  }, [open, period]);

  const count = Number(songs);
  const validCount =
    Number.isInteger(count) && count >= 1 && count <= MAX_SONGS;
  const params = { year, month, songs: count, name: name.trim() };

  // Changing the songs or the name drops the preview, so the playlist made is the one previewed.
  const edit = (apply: () => void) => {
    apply();
    setPlan(null);
    setResult(null);
    setError("");
  };

  const run = async (what: "preview" | "create") => {
    setLoading(what);
    setError("");
    try {
      if (what === "preview") {
        setPlan(await previewTopPlaylist(params));
      } else {
        // The previewed songs, so that the playlist made is the one shown.
        const expect = (plan?.songs ?? []).flatMap((e) =>
          e.song ? [e.song.id] : [],
        );
        const r = await createTopPlaylist({ ...params, expect });
        setResult(r);
        setPlan(r);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
      // After a failed creation, a new preview shows where things stand.
      if (what === "create") setPlan(null);
    } finally {
      setLoading(null);
    }
  };

  return (
    <Modal isOpen={open} onClose={() => setOpen(false)} maxW={640}>
      <SubHeader>Make a playlist</SubHeader>
      {!user || !playlistsEnabled ? (
        <SetupSteps period={period} setUp={!playlistsEnabled} logIn={!user} />
      ) : (
        <div className="flex flex-col gap-4">
          <p className="text-sm text-(--color-fg-secondary)">
            Your top songs of {period}, in order, found in your Subsonic
            library. Songs it doesn't have are skipped, and the next ones take
            their places.
          </p>
          <div className="flex flex-col sm:flex-row gap-3">
            <label className="flex flex-col gap-1 text-sm">
              Songs
              <input
                type="number"
                min={1}
                max={MAX_SONGS}
                value={songs}
                onChange={(e) => edit(() => setSongs(e.target.value))}
                className="w-24 px-2 py-1 rounded-md border border-(--color-bg-tertiary) bg-(--color-bg)"
              />
            </label>
            <label className="flex flex-col gap-1 text-sm grow">
              Name
              <input
                type="text"
                value={name}
                onChange={(e) => edit(() => setName(e.target.value))}
                className="px-2 py-1 rounded-md border border-(--color-bg-tertiary) bg-(--color-bg)"
              />
            </label>
          </div>
          {!validCount && (
            <p className="error text-sm">
              Choose between 1 and {MAX_SONGS} songs.
            </p>
          )}

          {!plan && (
            <div>
              <AsyncButton
                loading={loading === "preview"}
                disabled={!validCount || !name.trim()}
                onClick={() => run("preview")}
              >
                Preview
              </AsyncButton>
            </div>
          )}

          {plan && (
            <div className="flex flex-col gap-3">
              {result ? (
                <p className="font-semibold">
                  Done: “{result.name}” now holds {result.songs.length} song
                  {result.songs.length === 1 ? "" : "s"} on your Subsonic
                  server.
                </p>
              ) : (
                <>
                  <p className="text-sm">
                    {plan.songs.length} song{plan.songs.length === 1 ? "" : "s"}
                    {plan.songs.length < plan.asked &&
                      ` of the ${plan.asked} asked for: your library doesn't have more of your top songs`}
                    .
                    {plan.replaces &&
                      ` You already have a playlist named “${plan.name}”: its songs will be replaced by these.`}
                  </p>
                  <div>
                    <AsyncButton
                      loading={loading === "create"}
                      disabled={plan.songs.length === 0}
                      onClick={() => run("create")}
                    >
                      {plan.replaces
                        ? "Replace its songs"
                        : "Create the playlist"}
                    </AsyncButton>
                  </div>
                </>
              )}
              <ol className="flex flex-col max-h-[40vh] overflow-y-auto text-sm border-t border-(--color-bg-tertiary)">
                {plan.songs.map((e, i) => (
                  <li
                    key={e.track_id}
                    className="flex gap-3 py-1.5 border-b border-(--color-bg-tertiary)"
                  >
                    <span className="w-8 shrink-0 text-right text-(--color-fg-secondary)">
                      {i + 1}.
                    </span>
                    <span className="min-w-0">
                      <span className="font-semibold">{e.title}</span>
                      <span className="text-(--color-fg-secondary)">
                        {" "}
                        – {artists(e)} · {e.listens} play
                        {e.listens === 1 ? "" : "s"}
                        {ruleNote(e) && ` · ${ruleNote(e)}`}
                      </span>
                    </span>
                  </li>
                ))}
              </ol>
              {plan.skipped.length > 0 && (
                <div className="text-sm">
                  <p className="text-(--color-fg-secondary)">
                    Skipped ({plan.skipped.length}):
                  </p>
                  <ul className="flex flex-col gap-0.5 mt-1">
                    {plan.skipped.map((e) => (
                      <li key={e.track_id}>
                        #{e.rank} {e.title}{" "}
                        <span className="text-(--color-fg-secondary)">
                          – {artists(e)} on “{e.album}”:{" "}
                          {e.skipped === "same_song"
                            ? "the same song as an earlier one"
                            : "not in your library"}
                        </span>
                      </li>
                    ))}
                  </ul>
                </div>
              )}
            </div>
          )}
          {error && <p className="error text-sm">{error}</p>}
        </div>
      )}
    </Modal>
  );
}
