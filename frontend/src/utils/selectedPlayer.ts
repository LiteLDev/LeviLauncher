const PLAYER_KEY = "ll.selectedPlayerByInstance.v1";
const LAST_ROUTE_KEY = "ll.lastInstanceManageRoute.v1";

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
    if (map[key] === value) return;
    map[key] = value;
    localStorage.setItem(PLAYER_KEY, JSON.stringify(map));
  } catch {}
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
