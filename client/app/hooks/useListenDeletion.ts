import { useCallback, useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { useRevalidator } from "react-router";
import { deleteListen, type Listen } from "api/api";

// A listen is one play of a track at one time: two listens can share a time, not a track.
export function listenKey(listen: Listen): string {
  return `${listen.track.id}@${listen.time}`;
}

// Deletes listens and hides the deleted ones from the lists shown, whatever data the lists get
// afterwards (another page, newer listens), for as long as the component is shown. Everything
// else loaded is refreshed, so it doesn't count them either: the cards' queries (stats, top
// lists, activity) and the page's own data (an album's play count, the Listens page, whose pages
// are counted by position, so that the next page skips no listen). handleDelete returns whether
// the listen was deleted.
export function useListenDeletion() {
  const queryClient = useQueryClient();
  const revalidator = useRevalidator();
  const [deleted, setDeleted] = useState<ReadonlySet<string>>(new Set());

  const handleDelete = useCallback(
    async (listen: Listen) => {
      try {
        const res = await deleteListen(listen);
        if (!res.ok) {
          console.error("Failed to delete listen:", res.status);
          return false;
        }
        setDeleted((prev) => new Set(prev).add(listenKey(listen)));
        queryClient.invalidateQueries();
        revalidator.revalidate();
        return true;
      } catch (err) {
        console.error("Error deleting listen:", err);
        return false;
      }
    },
    [queryClient, revalidator],
  );

  const visible = useCallback(
    (listens: Listen[]) => listens.filter((l) => !deleted.has(listenKey(l))),
    [deleted],
  );

  return { handleDelete, visible };
}
