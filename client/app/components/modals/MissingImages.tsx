import { useEffect, useRef, useState } from "react";
import { Link } from "react-router";
import {
  getMissingImages,
  refetchImage,
  type MissingImageItem,
} from "api/api";
import SubHeader from "../primitives/SubHeader";
import { AsyncButton } from "../AsyncButton";

type ItemType = "album" | "artist";
type SearchStatus = "searching" | "found" | "not-found" | "error";

interface Props {
  // Called when a link to an item is followed, so the settings modal can close.
  onNavigate?: () => void;
}

const numberFormatter = new Intl.NumberFormat();

export default function MissingImages({ onNavigate }: Props) {
  const [type, setType] = useState<ItemType>("album");
  const [items, setItems] = useState<MissingImageItem[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [status, setStatus] = useState<Record<number, SearchStatus>>({});
  const [searchingAll, setSearchingAll] = useState(false);

  // Incremented whenever the list changes or the component unmounts, so that searches started
  // for an earlier list stop and their results are ignored.
  const generation = useRef(0);

  useEffect(() => {
    const gen = ++generation.current;
    setLoading(true);
    setError("");
    setStatus({});
    setSearchingAll(false);
    getMissingImages(type)
      .then((r) => {
        if (gen !== generation.current) return;
        setItems(r.items);
        setTotal(r.total);
      })
      .catch((err) => {
        if (gen !== generation.current) return;
        setItems([]);
        setTotal(0);
        setError(err instanceof Error ? err.message : String(err));
      })
      .finally(() => {
        if (gen === generation.current) setLoading(false);
      });
  }, [type]);

  useEffect(() => {
    return () => {
      generation.current++;
    };
  }, []);

  const searchOne = async (item: MissingImageItem, gen: number) => {
    setStatus((s) => ({ ...s, [item.id]: "searching" }));
    let result: SearchStatus;
    try {
      const r = await refetchImage(type, item.id);
      result = r.ok ? "found" : r.status === 404 ? "not-found" : "error";
    } catch {
      result = "error";
    }
    if (gen === generation.current) {
      setStatus((s) => ({ ...s, [item.id]: result }));
    }
  };

  // Set by the Stop button: the loop finishes the search in progress, then stops.
  const stopRequested = useRef(false);
  const [stopping, setStopping] = useState(false);

  const searchAll = async () => {
    const gen = generation.current;
    stopRequested.current = false;
    setStopping(false);
    setSearchingAll(true);
    for (const item of items) {
      if (gen !== generation.current || stopRequested.current) break;
      if (status[item.id] === "found") continue;
      await searchOne(item, gen);
    }
    if (gen === generation.current) {
      setSearchingAll(false);
      setStopping(false);
    }
  };

  const stopSearchingAll = () => {
    stopRequested.current = true;
    setStopping(true);
  };

  const label = type === "album" ? "albums" : "artists";
  const tabClasses = (active: boolean) =>
    `px-3 py-1 rounded-md border border-(--color-bg-tertiary) ${
      active
        ? "bg-(--color-bg-secondary)"
        : "hover:bg-(--color-bg-secondary) cursor-pointer"
    }`;

  return (
    <div className="flex flex-col gap-4">
      <SubHeader>Missing Images</SubHeader>
      <div className="flex gap-2">
        {(["album", "artist"] as ItemType[]).map((t) => (
          <button
            key={t}
            className={tabClasses(type === t)}
            onClick={() => setType(t)}
            disabled={type === t}
          >
            {t === "album" ? "Albums" : "Artists"}
          </button>
        ))}
      </div>

      {loading ? (
        <p>Loading...</p>
      ) : error ? (
        <p className="error">Error: {error}</p>
      ) : total === 0 ? (
        <p>All {label} have an image.</p>
      ) : (
        <>
          <p className="text-sm text-(--color-fg-secondary)">
            {numberFormatter.format(total)} {label} without an image
            {total > items.length &&
              `, showing the ${items.length} most played`}
            . Searching again looks for an image in the enabled sources. If
            nothing is found, you can add one yourself from the item's page.
          </p>
          <div className="flex gap-2">
            <AsyncButton loading={searchingAll} onClick={searchAll}>
              Search all again
            </AsyncButton>
            {searchingAll && (
              <button
                className="large-button"
                onClick={stopSearchingAll}
                disabled={stopping}
              >
                {stopping ? "Stopping…" : "Stop"}
              </button>
            )}
          </div>
          <ul className="flex flex-col">
            {items.map((item) => (
              <li
                key={item.id}
                className="flex items-center justify-between gap-3 py-2 border-b border-(--color-bg-tertiary)"
              >
                <div className="min-w-0">
                  <Link
                    to={`/${type}/${item.id}`}
                    onClick={onNavigate}
                    className="block truncate hover:underline"
                  >
                    {item.name}
                  </Link>
                  <p className="text-xs text-(--color-fg-secondary) truncate">
                    {item.artists && item.artists.length > 0
                      ? `${item.artists.join(", ")} · `
                      : ""}
                    {numberFormatter.format(item.listen_count)} play
                    {item.listen_count === 1 ? "" : "s"}
                  </p>
                </div>
                <SearchAction
                  status={status[item.id]}
                  disabled={searchingAll}
                  onClick={() => searchOne(item, generation.current)}
                />
              </li>
            ))}
          </ul>
        </>
      )}
    </div>
  );
}

function SearchAction({
  status,
  disabled,
  onClick,
}: {
  status?: SearchStatus;
  disabled: boolean;
  onClick: () => void;
}) {
  const base = "text-sm whitespace-nowrap";
  switch (status) {
    case "searching":
      return (
        <span className={`${base} text-(--color-fg-secondary)`}>
          Searching…
        </span>
      );
    case "found":
      return <span className={`${base} text-(--color-success)`}>Found ✓</span>;
    case "not-found":
      return (
        <span className={`${base} text-(--color-fg-secondary)`}>
          Not found
        </span>
      );
    default:
      return (
        <button
          className={`${base} hover:underline disabled:opacity-50 ${
            status === "error" ? "text-(--color-error)" : ""
          }`}
          disabled={disabled}
          onClick={onClick}
        >
          {status === "error" ? "Error, retry" : "Search again"}
        </button>
      );
  }
}
