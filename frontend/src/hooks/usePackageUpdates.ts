import { useModUpdatePreferences } from "@/utils/modUpdatePreferences";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { toast } from "@heroui/react";
import { useTranslation } from "react-i18next";
import {
  GetCurseForgeModsByIDs,
  UpdateCurseForgeTask,
  UpdatePackageTask,
} from "bindings/github.com/liteldev/LeviLauncher/internal/app/minecraft";
import { GetVersionMeta } from "bindings/github.com/liteldev/LeviLauncher/internal/app/versionservice";
import { useModIntelligence } from "@/utils/ModIntelligenceContext";
import {
  isNewerVersion,
  normalizeIdentifierLookupKey,
} from "@/utils/modIntelligenceResolver";
import { usePackageTaskConsole } from "@/utils/PackageTaskConsoleContext";
import {
  curseForgeProjectOf,
  type InstalledPackageInfo,
  useResourcePackages,
} from "@/utils/resourcePackages";
import {
  LEVI_WINE_BRIDGE_IDENTIFIER,
  LEVI_WINE_BRIDGE_NAME,
} from "@/utils/wineBridge";

const LEVILAMINA_LOOKUP_KEYS = new Set([
  "levilamina",
  "liteldev/levilamina",
  "github.com/liteldev/levilamina",
]);

const WINE_BRIDGE_LOOKUP_KEYS = new Set([
  LEVI_WINE_BRIDGE_NAME.toLowerCase(),
  "wzyyyyyyy/leviwinebridge",
  LEVI_WINE_BRIDGE_IDENTIFIER.toLowerCase(),
]);

/**
 * Returns true for loader/bridge core components (LeviLamina & LeviWineBridge)
 * that must be excluded from "Update All".
 */
export function isExcludedFromUpdateAll(
  identifierOrName: string | undefined | null,
): boolean {
  const raw = String(identifierOrName || "")
    .trim()
    .toLowerCase()
    .replace(/^https?:\/\//, "")
    .split("@")[0]
    .split("#")[0]
    .replace(/^\/+|\/+$/g, "");
  if (!raw) return false;
  if (LEVILAMINA_LOOKUP_KEYS.has(raw) || WINE_BRIDGE_LOOKUP_KEYS.has(raw)) {
    return true;
  }
  const stripped = raw.replace(/^github\.com\//, "");
  return (
    LEVILAMINA_LOOKUP_KEYS.has(stripped) ||
    WINE_BRIDGE_LOOKUP_KEYS.has(stripped)
  );
}

export type ManagedPackageUpdate =
  | {
      kind: "catalog";
      identifier: string;
      identifierKey: string;
      name: string;
      currentVersion: string;
      targetVersion: string;
      targetLabel: string;
    }
  | {
      kind: "curseforge";
      identifier: string;
      identifierKey: string;
      name: string;
      currentVersion: string;
      projectId: number;
      fileId: number;
      releaseType: number;
      targetLabel: string;
    };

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

export const isCurseForgeFileInstallable = (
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

export const isCurseForgeFileGameCompatible = (
  rawGameVersions: unknown,
  instanceGameVersion: string,
  isShader: boolean,
): boolean => {
  if (isShader || !instanceGameVersion) return true;
  const game = parseClientGameLine(instanceGameVersion);
  if (!game) return true;
  const lines = parseCurseForgeGameLines(rawGameVersions);
  if (lines.length === 0) return true;
  return lines.some(
    (line) =>
      game.minor === line.minor &&
      game.from >= line.from &&
      game.from < line.from + 10,
  );
};

export const pickCurseForgeUpdateFile = <
  T extends {
    id?: number;
    releaseType?: number;
    downloadUrl?: string;
    isAvailable?: boolean;
    fileName?: string;
    gameVersions?: unknown;
  },
>(
  files: readonly T[],
  installedVersion: string,
  instanceGameVersion: string,
  isShader: boolean,
): T | null => {
  const installed = parseCurseForgeInstalled(installedVersion);
  if (!installed) return null;
  let best: T | null = null;
  let bestId = installed.fileId;
  for (const f of files) {
    const fid = Number(f?.id || 0);
    const relType = Number(f?.releaseType || 1);
    const url = String(f?.downloadUrl || "");
    if (f?.isAvailable === false || !url.startsWith("https://")) continue;
    if (fid <= bestId || relType > installed.releaseType) continue;
    if (!isCurseForgeFileInstallable(f?.fileName, isShader)) continue;
    if (!isCurseForgeFileGameCompatible(f?.gameVersions, instanceGameVersion, isShader)) {
      continue;
    }
    best = f;
    bestId = fid;
  }
  return best;
};

export const findSnapshotPackageUpdate = (
  snapshot:
    | {
        pkgGroupItems?: Array<{
          identifier?: string;
          identifierKey?: string;
          pkgState?: {
            sourceType?: string;
            canUpdate?: boolean;
            targetVersion?: string;
            identifier?: string;
            identifierKey?: string;
          };
        }>;
        normalItems?: Array<{
          pkgState?: {
            sourceType?: string;
            canUpdate?: boolean;
            targetVersion?: string;
            identifier?: string;
            identifierKey?: string;
          };
        }>;
      }
    | null
    | undefined,
  identifiers: readonly string[],
  installedVersion: string,
): { found: boolean; targetVersion: string } => {
  if (!snapshot || !installedVersion) return { found: false, targetVersion: "" };
  const targetKeys = new Set(
    identifiers.map((id) => normalizeIdentifierLookupKey(id)).filter(Boolean),
  );
  if (targetKeys.size === 0) return { found: false, targetVersion: "" };

  const resolve = (s?: {
    sourceType?: string;
    canUpdate?: boolean;
    targetVersion?: string;
  }) =>
    s?.sourceType === "unique" &&
    s.canUpdate &&
    s.targetVersion &&
    isNewerVersion(s.targetVersion, installedVersion)
      ? s.targetVersion
      : "";

  for (const group of snapshot.pkgGroupItems || []) {
    const keys = [
      normalizeIdentifierLookupKey(
        group.pkgState?.identifierKey || group.pkgState?.identifier || "",
      ),
      normalizeIdentifierLookupKey(group.identifierKey || group.identifier || ""),
    ];
    if (keys.some((k) => k && targetKeys.has(k))) {
      return { found: true, targetVersion: resolve(group.pkgState) };
    }
  }
  for (const item of snapshot.normalItems || []) {
    const key = normalizeIdentifierLookupKey(
      item.pkgState?.identifierKey || item.pkgState?.identifier || "",
    );
    if (key && targetKeys.has(key)) {
      return { found: true, targetVersion: resolve(item.pkgState) };
    }
  }
  return { found: false, targetVersion: "" };
};

export function usePackageUpdates(instanceName: string) {
  const { t } = useTranslation();
  const { packages, refresh: refreshPackages, metaFor } = useResourcePackages();
  const {
    ensureInstanceHydrated,
    getInstanceSnapshot,
    refreshInstance,
    snapshotRevision,
  } = useModIntelligence();
  const { runWithPackageTask, isItemBusy, tasks } = usePackageTaskConsole();

  const [cfUpdates, setCfUpdates] = useState<Map<string, ManagedPackageUpdate>>(
    () => new Map(),
  );
  const [checkingCf, setCheckingCf] = useState(false);
  const checkSeqRef = useRef(0);

  const normalizedInstance = String(instanceName || "").trim();
  const { isIgnored } = useModUpdatePreferences(normalizedInstance);
  const updateTask = tasks.find(
    (task) =>
      task.status === "running" &&
      task.action === "update" &&
      task.target === normalizedInstance,
  );
  useEffect(() => {
    setCfUpdates(new Map());
  }, [normalizedInstance]);

  useEffect(() => {
    if (!normalizedInstance) return;
    void ensureInstanceHydrated(normalizedInstance, {
      background: true,
      reason: "packages-update-check",
    });
  }, [ensureInstanceHydrated, normalizedInstance]);

  // Catalog package updates come from ModIntelligenceContext (already game/LL-compatible).
  const catalogUpdates = useMemo(() => {
    const map = new Map<string, ManagedPackageUpdate>();
    if (!normalizedInstance) return map;
    const snapshot = getInstanceSnapshot(normalizedInstance);
    if (!snapshot) return map;

    const addFromState = (
      identifier: string,
      identifierKey: string,
      name: string,
      currentVersion: string,
      targetVersion: string,
    ) => {
      if (
        !targetVersion ||
        isExcludedFromUpdateAll(identifier) ||
        isExcludedFromUpdateAll(identifierKey) ||
        isExcludedFromUpdateAll(name)
      ) {
        return;
      }
      const key = normalizeIdentifierLookupKey(identifierKey || identifier);
      if (!key || map.has(key)) return;
      map.set(key, {
        kind: "catalog",
        identifier,
        identifierKey: identifierKey || identifier,
        name: name || identifier,
        currentVersion,
        targetVersion,
        targetLabel: targetVersion.replace(/^v/i, ""),
      });
    };

    const groupedKeys = new Set<string>();
    for (const group of snapshot.pkgGroupItems || []) {
      const groupKey = normalizeIdentifierLookupKey(
        group.pkgState?.identifierKey ||
          group.pkgState?.identifier ||
          group.identifierKey ||
          group.identifier,
      );
      if (groupKey) groupedKeys.add(groupKey);
      if (
        group.pkgState?.sourceType === "unique" &&
        group.pkgState?.canUpdate
      ) {
        addFromState(
          group.pkgState.identifier || group.identifier,
          group.pkgState.identifierKey || group.identifierKey,
          group.packageName,
          group.installedVersion,
          group.pkgState.targetVersion,
        );
      }
    }
    for (const item of snapshot.normalItems || []) {
      const state = item.pkgState;
      if (state.sourceType !== "unique" || !state.canUpdate) continue;
      const key = normalizeIdentifierLookupKey(
        state.identifierKey || state.identifier,
      );
      if (key && groupedKeys.has(key)) continue;
      addFromState(
        state.identifier,
        state.identifierKey,
        state.packageName,
        item.mod?.version || "",
        state.targetVersion,
      );
    }
    return map;
  }, [getInstanceSnapshot, normalizedInstance, snapshotRevision]);

  const checkCurseForgeUpdates = useCallback(async () => {
    const seq = ++checkSeqRef.current;
    const cfEntries: Array<{
      pkg: InstalledPackageInfo;
      projectId: number;
      installed: { fileId: number; releaseType: number };
    }> = [];

    for (const pkg of packages) {
      if (!pkg.explicit) continue;
      if (isExcludedFromUpdateAll(pkg.identifier)) continue;
      const projectIdStr = curseForgeProjectOf(pkg.identifier);
      if (!projectIdStr) continue;
      const projectId = Number.parseInt(projectIdStr, 10);
      const installed = parseCurseForgeInstalled(pkg.version);
      if (!Number.isFinite(projectId) || projectId <= 0 || !installed) continue;
      cfEntries.push({ pkg, projectId, installed });
    }

    if (cfEntries.length === 0) {
      setCheckingCf(false);
      setCfUpdates(new Map());
      return;
    }

    setCheckingCf(true);
    try {
      const projectIds = Array.from(
        new Set(cfEntries.map((item) => item.projectId)),
      );
      const [res, versionMeta]: [any, any] = await Promise.all([
        GetCurseForgeModsByIDs(projectIds),
        normalizedInstance
          ? GetVersionMeta(normalizedInstance).catch(() => null)
          : Promise.resolve(null),
      ]);
      if (seq !== checkSeqRef.current) return;

      const instanceGameVersion = String(versionMeta?.gameVersion || "").trim();

      const byId = new Map<number, any>();
      for (const mod of Array.isArray(res?.data) ? res.data : []) {
        const id = Number(mod?.id || 0);
        if (id > 0) byId.set(id, mod);
      }

      const next = new Map<string, ManagedPackageUpdate>();
      for (const { pkg, projectId } of cfEntries) {
        const mod = byId.get(projectId);
        const isShader =
          Number(mod?.gameId || 0) === 432 &&
          Number(mod?.classId || 0) === 6552;
        const latestFiles: any[] = Array.isArray(mod?.latestFiles)
          ? mod.latestFiles
          : [];
        const best = pickCurseForgeUpdateFile(
          latestFiles,
          pkg.version,
          instanceGameVersion,
          isShader,
        );
        if (!best) continue;
        const key = normalizeIdentifierLookupKey(pkg.identifier);
        const meta = metaFor(pkg.identifier);
        const fileId = Number(best.id);
        const releaseType = Number(best.releaseType || 1);
        next.set(key, {
          kind: "curseforge",
          identifier: pkg.identifier,
          identifierKey: pkg.identifier,
          name: meta?.name || pkg.name || pkg.identifier,
          currentVersion: pkg.version,
          projectId,
          fileId,
          releaseType,
          targetLabel: t("packagespage.file_label", { id: String(fileId) }),
        });
      }
      setCfUpdates(next);
    } catch {
      // Keep previous results on transient network error.
    } finally {
      if (seq === checkSeqRef.current) {
        setCheckingCf(false);
      }
    }
  }, [metaFor, normalizedInstance, packages, t]);

  useEffect(() => {
    void checkCurseForgeUpdates();
  }, [checkCurseForgeUpdates]);

  // Combine catalog + CurseForge updates keyed by normalized package identifier,
  // matching only packages actually installed in this instance.
  const updatesByIdentifier = useMemo(() => {
    const map = new Map<string, ManagedPackageUpdate>();
    for (const pkg of packages) {
      if (
        isExcludedFromUpdateAll(pkg.identifier) ||
        isExcludedFromUpdateAll(pkg.name)
      ) {
        continue;
      }
      const key = normalizeIdentifierLookupKey(pkg.identifier);
      const cf = cfUpdates.get(key);
      if (cf && cf.currentVersion === pkg.version) {
        map.set(key, cf);
        continue;
      }
      const cat = catalogUpdates.get(key);
      if (cat?.kind === "catalog" && !isIgnored(cat)) {
        const currentVersion = pkg.version || cat.currentVersion;
        if (!isNewerVersion(cat.targetVersion, currentVersion)) {
          continue;
        }
        map.set(key, {
          ...cat,
          name: metaFor(pkg.identifier)?.name || pkg.name || cat.name,
          currentVersion,
        });
        continue;
      }
    }
    return map;
  }, [catalogUpdates, isIgnored, cfUpdates, metaFor, packages]);

  const updatablePackages = useMemo(
    () => Array.from(updatesByIdentifier.values()),
    [updatesByIdentifier],
  );

  const executeSingleUpdate = useCallback(
    async (sessionId: string, item: ManagedPackageUpdate): Promise<string> => {
      if (!normalizedInstance) return "ERR_INVALID_NAME";
      if (item.kind === "curseforge") {
        const err = await UpdateCurseForgeTask(
          sessionId,
          normalizedInstance,
          item.projectId,
          item.fileId,
          item.releaseType,
        );
        return String(err || "").trim();
      }
      const reqId = String(item.identifier || item.identifierKey || "").trim();
      if (!reqId || !item.targetVersion) return "ERR_NO_UPDATE_SOURCE";
      const err = await UpdatePackageTask(
        sessionId,
        normalizedInstance,
        reqId,
        item.targetVersion,
      );
      return String(err || "").trim();
    },
    [normalizedInstance],
  );

  const runUpdatesInBackground = useCallback(
    (items: ManagedPackageUpdate[]) => {
      items = items.filter(
        (item) => !isItemBusy(normalizedInstance, item.identifier),
      );
      if (!normalizedInstance || items.length === 0) return;

      const isSingle = items.length === 1;
      const taskTitle = isSingle
        ? `${t("mods.action_update")}: ${items[0].name}`
        : t("task_center.batch_update_title", { count: items.length });

      toast(isSingle ? t("mods.action_update") : taskTitle, {
        description: isSingle ? items[0].name : undefined,
        variant: "default",
        timeout: 2200,
      });

      const failedItems: ManagedPackageUpdate[] = [];
      let succeededCount = 0;

      void runWithPackageTask(
        {
          action: "update",
          title: taskTitle,
          target: normalizedInstance,
          methods: ["Install", "Update"],
          feedbackMode: "background",
          itemKeys: items.map((item) => item.identifier),
          onRetry: () => {
            if (failedItems.length > 0) {
              runUpdatesInBackground([...failedItems]);
            } else {
              runUpdatesInBackground(items);
            }
          },
        },
        async ({ sessionId, addLog, setOuter, setSummary, signal }) => {
          for (const [index, item] of items.entries()) {
            if (signal.aborted) {
              throw new Error("ERR_PKG_TASK_CANCELLED");
            }
            if (!isSingle) {
              setOuter(index, items.length, item.name);
            }
            addLog("info", `${t("mods.action_update")}: ${item.name}`);
            const err = await executeSingleUpdate(sessionId, item).catch((e) =>
              String(e?.message || e || "ERR_PKG_INSTALL_FAILED"),
            );
            if (signal.aborted) {
              throw new Error("ERR_PKG_TASK_CANCELLED");
            }
            if (err) {
              addLog("error", `${item.name}: ${err}`);
              failedItems.push(item);
              continue;
            }
            succeededCount++;
            addLog("success", `${item.name}: ok`);
          }
          if (!isSingle) {
            setOuter(items.length, items.length);
          }

          if (succeededCount > 0) {
            setSummary(
              failedItems.length > 0
                ? t("task_center.batch_partial_summary", {
                    success: succeededCount,
                    failed: failedItems.length,
                  })
                : t("task_center.batch_done_summary", {
                    count: succeededCount,
                  }),
            );
          }

          if (failedItems.length > 0) {
            throw new Error(`${failedItems[0].name}: ERR_PKG_INSTALL_FAILED`);
          }
        },
      )
        .then(async () => {
          await Promise.allSettled([
            refreshPackages(),
            refreshInstance(normalizedInstance, "packages-bg-update"),
          ]);
          toast(t("common.success"), {
            description: isSingle
              ? `${t("mods.action_update")}: ${items[0].name}`
              : `${t("mods.action_update")} x${succeededCount}`,
            variant: "success",
            timeout: 2500,
          });
        })
        .catch(async (err) => {
          await Promise.allSettled([
            refreshPackages(),
            refreshInstance(normalizedInstance, "packages-bg-update-partial"),
          ]);
          const msg = String(err?.message || err || "");
          if (msg.includes("ERR_PKG_TASK_CANCELLED")) {
            toast(t("common.cancelled"), {
              description: taskTitle,
              variant: "warning",
              timeout: 2200,
            });
            return;
          }
          toast(t("common.error"), {
            description:
              failedItems.length > 0
                ? t("task_center.batch_partial_summary", {
                    success: succeededCount,
                    failed: failedItems.length,
                  })
                : msg || t("common.error"),
            variant: "danger",
            timeout: 4000,
          });
        });
    },
    [
      isItemBusy,
      executeSingleUpdate,
      normalizedInstance,
      refreshInstance,
      refreshPackages,
      runWithPackageTask,
      t,
    ],
  );

  const updatePackage = useCallback(
    (item: ManagedPackageUpdate) => {
      runUpdatesInBackground([item]);
    },
    [runUpdatesInBackground],
  );

  const updateAllPackages = useCallback(() => {
    if (updatablePackages.length === 0) return;
    runUpdatesInBackground(updatablePackages);
  }, [runUpdatesInBackground, updatablePackages]);

  const isPackageUpdating = useCallback(
    (identifier: string) => isItemBusy(normalizedInstance, identifier),
    [isItemBusy, normalizedInstance],
  );

  return {
    updateTask,
    updatesByIdentifier,
    updatablePackages,
    checking: checkingCf,
    recheck: checkCurseForgeUpdates,
    updatePackage,
    updateAllPackages,
    isPackageUpdating,
  };
}
