import type { File as ModFile, ModData } from "bindings/github.com/liteldev/LeviLauncher/internal/curseforge/client/types";
import { GetVersionMeta } from "bindings/github.com/liteldev/LeviLauncher/internal/app/versionservice";
import { isCurseForgeShader } from "@/utils/curseForgeShaders";

export async function getInstanceGameVersion(instance: string): Promise<string> {
  if (!instance) return "";
  const meta = await GetVersionMeta(instance).catch(() => null);
  return String(meta?.gameVersion || "").trim();
}

export const parseCurseForgeInstalled = (
  version: string,
): { fileId: number; releaseType: number } | null => {
  const m = /^([0-9]+)\.0\.0(?:-(beta|alpha))?/i.exec(
    String(version || "").trim(),
  );
  if (!m) return null;
  const fileId = Number.parseInt(m[1], 10);
  if (!Number.isFinite(fileId) || fileId <= 0) return null;
  const tag = String(m[2] || "").toLowerCase();
  const releaseType = tag === "alpha" ? 3 : tag === "beta" ? 2 : 1;
  return { fileId, releaseType };
};

const isCurseForgeFileInstallable = (
  fileName: unknown,
  isShader: boolean,
): boolean => {
  const lower = String(fileName || "").trim().toLowerCase();
  if (!lower) return false;
  if (isShader) return lower.endsWith(".zip") && lower.length > 4;
  return (
    lower.endsWith(".mcaddon") ||
    lower.endsWith(".mcpack") ||
    lower.endsWith(".mcworld")
  );
};

type GameLine = { minor: number; from: number };

const parseClientGameLine = (version: string): GameLine | null => {
  const parts = String(version || "").trim().split(".");
  if (parts.length < 3 || parts[0] !== "1") return null;
  if (!/^\d+$/.test(parts[1]) || !/^\d+$/.test(parts[2])) return null;
  const minor = Number.parseInt(parts[1], 10);
  let patch = Number.parseInt(parts[2], 10);
  if (!Number.isFinite(minor) || !Number.isFinite(patch)) return null;
  if (patch >= 1000) patch = Math.floor(patch / 100);
  return { minor, from: patch };
};

const parseCurseForgeGameLines = (rawVersions: unknown): GameLine[] => {
  if (!Array.isArray(rawVersions)) return [];
  const lines: GameLine[] = [];
  for (const v of rawVersions) {
    if (typeof v !== "string") continue;
    const m = /^([0-9]+)\.([0-9]+)(?:\.([0-9]+))?$/.exec(v.trim());
    if (!m) continue;
    const first = Number.parseInt(m[1], 10);
    const second = Number.parseInt(m[2], 10);
    const third = m[3] ? Number.parseInt(m[3], 10) : 0;
    if (!Number.isFinite(first) || !Number.isFinite(second) || !Number.isFinite(third)) {
      continue;
    }
    const minor = first === 1 ? second : first;
    const patch = first === 1 ? third : second;
    lines.push({ minor, from: Math.floor(patch / 10) * 10 });
  }
  return lines;
};

const matchesGame = (rawGameVersions: unknown, game: GameLine): boolean => {
  const lines = parseCurseForgeGameLines(rawGameVersions);
  if (lines.length === 0) return true;
  return lines.some(
    (line) =>
      game.minor === line.minor &&
      game.from >= line.from &&
      game.from < line.from + 10,
  );
};

// undefined asks the caller for the project file listing. null is a final
// decision, including when the instance version cannot be verified.
export function resolveCurseForgeUpdate(
  mod: ModData,
  installedVersion: string,
  instanceGameVersion: string,
  files?: readonly ModFile[],
): ModFile | null | undefined {
  const installed = parseCurseForgeInstalled(installedVersion);
  const isShader = isCurseForgeShader(mod);
  const game = parseClientGameLine(instanceGameVersion);
  if (!installed || (!isShader && !game)) return null;

  const latest = mod.latestFiles ?? [];
  const pick = (pool: readonly ModFile[]) => {
    let best: ModFile | null = null;
    let bestId = installed.fileId;
    for (const file of pool) {
      if (file.isAvailable === false || !file.downloadUrl?.startsWith("https://")) continue;
      if (!Number.isSafeInteger(file.id) || file.id <= bestId || file.releaseType > installed.releaseType) continue;
      if (!isCurseForgeFileInstallable(file.fileName, isShader)) continue;
      if (!isShader && game && !matchesGame(file.gameVersions, game)) continue;
      best = file;
      bestId = file.id;
    }
    return best;
  };

  // The summary can contain only a newer, incompatible game line. Both
  // views use the same fallback, including when the summary is empty.
  const candidate = pick(latest);
  if (candidate) return candidate;
  if (latest.length && latest.every((file) => file.id <= installed.fileId)) return null;
  return files ? pick(files) : undefined;
}
