import React from "react";

// An order the user sets by dragging (the resource management entries, the
// resource market entries), kept in localStorage and shared by every list
// that shows the same entries (the content page and the home page).

const ORDER_EVENT = "launcher-order-change";

// normalizeOrder keeps the known ids of stored in their stored order and
// puts the known ids it lacks (new entries) where the default order has them.
export const normalizeOrder = (
  stored: unknown,
  defaults: readonly string[],
): string[] => {
  const known = new Set(defaults);
  const out: string[] = [];
  if (Array.isArray(stored)) {
    for (const id of stored) {
      if (typeof id === "string" && known.has(id) && !out.includes(id)) out.push(id);
    }
  }
  defaults.forEach((id, index) => {
    if (out.includes(id)) return;
    // After the entry that precedes it by default, else first.
    const before = defaults.slice(0, index).reverse().find((d) => out.includes(d));
    out.splice(before ? out.indexOf(before) + 1 : 0, 0, id);
  });
  return out;
};

const readOrder = (key: string, defaults: readonly string[]) => {
  try {
    return normalizeOrder(JSON.parse(localStorage.getItem(key) || "null"), defaults);
  } catch {
    return [...defaults];
  }
};

// useStoredOrder is the order stored under key, the defaults until the user
// changes it; every list using key follows a change.
export const useStoredOrder = (
  key: string,
  defaults: readonly string[],
): [string[], (next: string[]) => void] => {
  const defaultsKey = defaults.join("\u0000");
  const [order, setOrderState] = React.useState(() => readOrder(key, defaults));

  React.useEffect(() => {
    const sync = (event: Event) => {
      const changed = (event as CustomEvent<string>).detail ?? (event as StorageEvent).key;
      if (changed === key) setOrderState(readOrder(key, defaults));
    };
    window.addEventListener(ORDER_EVENT, sync);
    window.addEventListener("storage", sync);
    return () => {
      window.removeEventListener(ORDER_EVENT, sync);
      window.removeEventListener("storage", sync);
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key, defaultsKey]);

  const setOrder = React.useCallback(
    (next: string[]) => {
      const normalized = normalizeOrder(next, defaults);
      setOrderState(normalized);
      try {
        localStorage.setItem(key, JSON.stringify(normalized));
      } catch {}
      window.dispatchEvent(new CustomEvent(ORDER_EVENT, { detail: key }));
    },
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [key, defaultsKey],
  );
  return [order, setOrder];
};

const move = (order: string[], id: string, to: number) => {
  const from = order.indexOf(id);
  if (from < 0 || to < 0 || to >= order.length || from === to) return order;
  const next = [...order];
  next.splice(from, 1);
  next.splice(to, 0, id);
  return next;
};

// useSortable lets the user reorder the entries of a list or grid: drag an
// entry onto another to move it there (the list follows while dragging),
// or press Alt with an arrow key on a focused entry. The order is saved
// when the drag ends.
export const useSortable = (order: string[], setOrder: (next: string[]) => void) => {
  const [draft, setDraft] = React.useState<string[] | null>(null);
  const [dragging, setDragging] = React.useState<string | null>(null);
  const current = draft ?? order;

  const itemProps = (id: string) => ({
    draggable: true,
    "data-sortable-id": id,
    "aria-roledescription": "sortable",
    onDragStart: (e: React.DragEvent) => {
      setDragging(id);
      setDraft(order);
      try {
        e.dataTransfer.effectAllowed = "move";
        e.dataTransfer.setData("text/x-launcher-sortable", id);
      } catch {}
    },
    onDragEnter: (e: React.DragEvent) => {
      if (!dragging || dragging === id) return;
      e.preventDefault();
      setDraft((prev) => move(prev ?? order, dragging, (prev ?? order).indexOf(id)));
    },
    onDragOver: (e: React.DragEvent) => {
      if (!dragging) return;
      e.preventDefault();
      try {
        e.dataTransfer.dropEffect = "move";
      } catch {}
    },
    onDrop: (e: React.DragEvent) => {
      if (dragging) e.preventDefault();
    },
    onDragEnd: () => {
      if (draft && draft.join() !== order.join()) setOrder(draft);
      setDraft(null);
      setDragging(null);
    },
    onKeyDown: (e: React.KeyboardEvent) => {
      if (!e.altKey) return;
      const index = order.indexOf(id);
      const delta =
        e.key === "ArrowUp" || e.key === "ArrowLeft"
          ? -1
          : e.key === "ArrowDown" || e.key === "ArrowRight"
            ? 1
            : 0;
      if (!delta) return;
      e.preventDefault();
      setOrder(move(order, id, index + delta));
    },
  });

  return { order: current, dragging, itemProps };
};
