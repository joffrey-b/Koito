import { useEffect, useRef, useState } from "react";
import type { RewindStats } from "api/api";
import { Modal } from "../modals/Modal";
import SubHeader from "../primitives/SubHeader";
import { useTheme } from "~/hooks/useTheme";
import { useAppContext } from "~/providers/AppProvider";
import type { TimeUnit } from "~/hooks/useTimeUnit";
import { renderRewindImage } from "./rewindImage";

interface Props {
  open: boolean;
  setOpen: (open: boolean) => void;
  stats: RewindStats;
  timeUnit: TimeUnit;
}

// "Your November 2025 Rewind" → "koito-your-november-2025-rewind.png"
function fileNameFor(title: string) {
  const slug = title
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-|-$/g, "");
  return `koito-${slug || "rewind"}.png`;
}

// Previews the Rewind as an image, to download or, where the device supports it, to share.
export default function ShareRewindModal({ open, setOpen, stats, timeUnit }: Props) {
  const { theme } = useTheme();
  const { dateFormat, clockFormat } = useAppContext();
  const [file, setFile] = useState<File | null>(null);
  const [url, setUrl] = useState<string | null>(null);
  const [error, setError] = useState("");

  // The image is kept while the modal fades out, so closing doesn't flash the loading text. It is
  // cleared when the modal opens again, as the Rewind or the theme may have changed, and the last
  // one is released when the component goes away.
  const urlRef = useRef<string | null>(null);
  const replaceUrl = (next: string | null) => {
    if (urlRef.current) URL.revokeObjectURL(urlRef.current);
    urlRef.current = next;
    setUrl(next);
  };
  useEffect(() => () => replaceUrl(null), []);

  useEffect(() => {
    if (!open) return;
    let cancelled = false;
    setError("");
    setFile(null);
    replaceUrl(null);
    renderRewindImage({ stats, theme, timeUnit, dateFormat, clockFormat })
      .then((blob) => {
        if (cancelled) return;
        setFile(new File([blob], fileNameFor(stats.title), { type: "image/png" }));
        replaceUrl(URL.createObjectURL(blob));
      })
      .catch((err) => {
        if (!cancelled) setError(err instanceof Error ? err.message : String(err));
      });
    return () => {
      cancelled = true;
    };
  }, [open, stats, theme, timeUnit, dateFormat, clockFormat]);

  const canShare =
    file !== null &&
    typeof navigator !== "undefined" &&
    typeof navigator.canShare === "function" &&
    navigator.canShare({ files: [file] });

  // A link would not get the button style, so the download goes through a temporary one.
  const download = () => {
    if (!url || !file) return;
    const a = document.createElement("a");
    a.href = url;
    a.download = file.name;
    document.body.appendChild(a);
    a.click();
    a.remove();
  };

  const share = () => {
    if (!file) return;
    navigator
      .share({ files: [file], title: stats.title.replace(/\s+/g, " ").trim() })
      .catch((err) => {
        // Closing the share sheet is not an error.
        if (!(err instanceof DOMException && err.name === "AbortError")) {
          setError(err instanceof Error ? err.message : String(err));
        }
      });
  };

  return (
    <Modal isOpen={open} onClose={() => setOpen(false)} maxW={520}>
      <SubHeader>Share your Rewind</SubHeader>
      <div className="flex flex-col items-center gap-4">
        {url ? (
          <img
            src={url}
            alt={stats.title}
            className="max-h-[60vh] w-auto rounded-(--border-radius) border border-(--color-bg-tertiary)"
          />
        ) : !error ? (
          <p className="text-(--color-fg-secondary)">Creating the image…</p>
        ) : null}
        {error && <p className="error">{error}</p>}
        {url && file && (
          <div className="flex gap-3">
            <button className="large-button" onClick={download}>
              Download
            </button>
            {canShare && (
              <button className="large-button" onClick={share}>
                Share
              </button>
            )}
          </div>
        )}
      </div>
    </Modal>
  );
}
