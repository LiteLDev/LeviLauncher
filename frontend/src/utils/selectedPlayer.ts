const PLAYER_KEY = "ll.selectedPlayerByInstance.v1";
const LAST_ROUTE_KEY = "ll.lastInstanceManageRoute.v1";
const PLAYER_EVENT = "ll:selected-player-changed";

const readMap = (): Record<string, string> => {
  try {
    const raw = localStorage.getItem(PLAYER_KEY);
    const parsed = raw ? JSON.parse(raw) : null;
    return parsed && typeof parsed === "object" ? parsed : {};
  } catch {
    return {};
  }
};

export const readSelectedPlayer = (instanceName: string): string => {
  const key = String(instanceName || "").trim();
  if (!key) return "";
  return String(readMap()[key] || "").trim();
};

export const saveSelectedPlayer = (instanceName: string, player: string): void => {
  const key = String(instanceName || "").trim();
  const value = String(player || "").trim();
  if (!key || !value) return;
  try {
    const map = readMap();
    const changed = map[key] !== value;
    map[key] = value;
    localStorage.setItem(PLAYER_KEY, JSON.stringify(map));
    localStorage.setItem("content.selectedPlayer", value);
    if (changed && typeof window !== "undefined") {
      window.dispatchEvent(
        new CustomEvent(PLAYER_EVENT, {
          detail: { instanceName: key, player: value },
        }),
      );
    }
  } catch {}
};

export const subscribeSelectedPlayer = (
  instanceName: string,
  listener: (player: string) => void,
): (() => void) => {
  const key = String(instanceName || "").trim();
  if (!key || typeof window === "undefined") return () => {};
  const handler = (event: Event) => {
    const detail = (event as CustomEvent<{ instanceName?: string; player?: string }>).detail;
    if (detail?.instanceName === key && detail.player) {
      listener(detail.player);
    }
  };
  window.addEventListener(PLAYER_EVENT, handler);
  return () => window.removeEventListener(PLAYER_EVENT, handler);
};

export const readLastManageRoute = (): string => {
  try {
    return String(localStorage.getItem(LAST_ROUTE_KEY) || "").trim();
  } catch {
    return "";
  }
};

export const saveLastManageRoute = (route: string): void => {
  const value = String(route || "").trim();
  if (!value) return;
  try {
    localStorage.setItem(LAST_ROUTE_KEY, value);
  } catch {}
};
