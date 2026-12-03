import React, {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import { Events } from "@wailsio/runtime";
import {
  FetchLeviLaminaVersionDB,
  GetLIPPackageInstallStates,
} from "bindings/github.com/liteldev/LeviLauncher/internal/app/minecraft";
import { GetVersionMeta } from "bindings/github.com/liteldev/LeviLauncher/internal/app/versionservice";
import {
  GetMods,
  IsModEnabled,
} from "bindings/github.com/liteldev/LeviLauncher/internal/app/modsservice";
import * as types from "bindings/github.com/liteldev/LeviLauncher/internal/types/models";
import {
  fetchLIPModsSource,
  isLIPIndexCacheFresh,
  type LIPPackageBasicInfo,
} from "@/utils/content";
import { useCurrentVersion } from "@/utils/CurrentVersionContext";
import {
  buildListItems,
  buildModLIPStateByFolder,
  buildSelfVariantCandidates,
  collectCandidateLIPIdentifiers,
  filterVisibleMods,
  parseLIPPackageInstallState,
  type CandidateLIPIdentifier,
  type LIPPackageInstallState,
  type LipGroupItem,
  type ModLIPState,
  type ModListItem,
  normalizeIdentifierLookupKey,
  resolveCompatibleLLVersions,
} from "@/utils/modIntelligenceResolver";
import { useStartupInteractive } from "@/utils/startupState";

export type InstanceModSnapshot = {
  status: "idle" | "loading" | "ready" | "refreshing" | "error";
  lipSyncStatus: "idle" | "loading" | "ready" | "error";
  lipSyncError: string;
  modsInfo: types.ModInfo[];
  enabledByFolder: Map<string, boolean>;
  modLIPStateByFolder: Map<string, ModLIPState>;
  lipGroupItems: LipGroupItem[];
  normalItems: ModListItem[];
  // Keyed by package id (normalizeIdentifierLookupKey).
  lipInstallStateByIdentifier: Map<string, LIPPackageInstallState>;
  llState: LIPPackageInstallState;
  updatedAt: number;
  error?: string;
};

type ModIntelligenceContextValue = {
  lipSourceLoaded: boolean;
  snapshotRevision: number;
  ensureInstanceHydrated: (
    instanceName: string,
    opts?: { force?: boolean; background?: boolean; reason?: string },
  ) => Promise<void>;
  getInstanceSnapshot: (instanceName: string) => InstanceModSnapshot | null;
  ensurePackageInstallState: (
    instanceName: string,
    identifier: string,
  ) => Promise<LIPPackageInstallState>;
  invalidateInstance: (instanceName: string, reason?: string) => void;
  /** `reloadSource` also refetches the LIP index (the mods page's refresh button). */
  refreshInstance: (
    instanceName: string,
    reason?: string,
    opts?: { reloadSource?: boolean },
  ) => Promise<void>;
  /** Re-reads the LIP index (refetching it when stale or forced); instances re-sync against it. */
  reloadLIPSource: (opts?: { forceRefresh?: boolean }) => Promise<void>;
};

const ModIntelligenceContext = createContext<
  ModIntelligenceContextValue | undefined
>(undefined);

const INSTANCE_CACHE_TTL_MS = 30_000;
const PACKAGE_STATE_CACHE_TTL_MS = 30_000;
// Least time between automatic reloads of a stale LIP index, so an unreachable
// catalogue is not refetched on every hydration.
const LIP_SOURCE_RETRY_INTERVAL_MS = 60_000;
const LEVILAMINA_IDENTIFIER = "LiteLDev/LeviLamina";

const emptyInstallState = (): LIPPackageInstallState => ({
  installed: false,
  explicitInstalled: false,
  installedVersion: "",
  error: "",
});

const parseErrorCode = (value: unknown): string => {
  const source =
    typeof value === "string"
      ? value
      : value instanceof Error
        ? value.message
        : String(value || "");
  const trimmed = source.trim();
  if (!trimmed) return "";
  const match = trimmed.match(/ERR_[A-Z0-9_]+/);
  return match ? match[0] : trimmed;
};

// The LeviLamina version DB (game version -> LeviLamina versions), loaded
// once. A sync waits for it only briefly: until it arrives (or after it
// failed, retried at most once a minute) the installed LeviLamina version
// stands in for it.
const LL_VERSION_DB_WAIT_MS = 3_000;
const LL_VERSION_DB_RETRY_MS = 60_000;
let leviLaminaVersionDB: Record<string, string[]> | null = null;
let leviLaminaVersionDBPromise: Promise<void> | null = null;
let leviLaminaVersionDBFailedAt = 0;

const normalizeLeviLaminaVersionDB = (
  value: unknown,
): Record<string, string[]> => {
  const db: Record<string, string[]> = {};
  if (!value || typeof value !== "object" || Array.isArray(value)) return db;
  for (const [gameVersion, llVersions] of Object.entries(value)) {
    const key = String(gameVersion || "")
      .trim()
      .replace(/^v/i, "");
    const list = Array.isArray(llVersions)
      ? Array.from(
          new Set(
            llVersions.map((item) => String(item || "").trim()).filter(Boolean),
          ),
        )
      : [];
    if (key && list.length > 0) db[key] = list;
  }
  return db;
};

const loadLeviLaminaVersionDB = async (): Promise<Record<
  string,
  string[]
> | null> => {
  if (leviLaminaVersionDB) return leviLaminaVersionDB;
  if (
    !leviLaminaVersionDBPromise &&
    Date.now() - leviLaminaVersionDBFailedAt >= LL_VERSION_DB_RETRY_MS
  ) {
    leviLaminaVersionDBPromise = Promise.resolve()
      .then(() => FetchLeviLaminaVersionDB())
      .then((res) => {
        const db = normalizeLeviLaminaVersionDB(res);
        if (Object.keys(db).length > 0) {
          leviLaminaVersionDB = db;
        } else {
          leviLaminaVersionDBFailedAt = Date.now();
        }
      })
      .catch(() => {
        leviLaminaVersionDBFailedAt = Date.now();
      })
      .finally(() => {
        leviLaminaVersionDBPromise = null;
      });
  }
  const pending = leviLaminaVersionDBPromise;
  if (pending) {
    let timer: ReturnType<typeof setTimeout> | undefined;
    await Promise.race([
      pending,
      new Promise<void>((resolve) => {
        timer = setTimeout(resolve, LL_VERSION_DB_WAIT_MS);
      }),
    ]);
    clearTimeout(timer);
  }
  return leviLaminaVersionDB;
};

const loadInstanceGameVersion = async (
  instanceName: string,
): Promise<string> => {
  try {
    const meta: any = await GetVersionMeta(instanceName);
    return String(meta?.gameVersion || "").trim();
  } catch {
    return "";
  }
};

const buildInitialSnapshot = (): InstanceModSnapshot => ({
  status: "idle",
  lipSyncStatus: "idle",
  lipSyncError: "",
  modsInfo: [],
  enabledByFolder: new Map(),
  modLIPStateByFolder: new Map(),
  lipGroupItems: [],
  normalItems: [],
  lipInstallStateByIdentifier: new Map(),
  llState: emptyInstallState(),
  updatedAt: 0,
});

type PackageStateCacheValue = {
  at: number;
  state: LIPPackageInstallState;
};

type ParsedInstallStateEntry = {
  identifierKey: string;
  lookupKey: string;
  state: LIPPackageInstallState;
};

const parseInstallStateEntries = (
  value: unknown,
): ParsedInstallStateEntry[] => {
  if (!Array.isArray(value)) return [];

  return value
    .map((item) => {
      if (!item || typeof item !== "object" || Array.isArray(item)) {
        return null;
      }
      const record = item as Record<string, unknown>;
      const identifierKey = String(record.identifierKey ?? "").trim();
      if (!identifierKey) return null;

      return {
        identifierKey,
        lookupKey: normalizeIdentifierLookupKey(identifierKey),
        state: parseLIPPackageInstallState(record.state),
      } satisfies ParsedInstallStateEntry;
    })
    .filter((item): item is ParsedInstallStateEntry => Boolean(item));
};

const buildFallbackSnapshot = (args: {
  base: InstanceModSnapshot;
  modsInfo: types.ModInfo[];
  enabledByFolder: Map<string, boolean>;
  lipSyncStatus: InstanceModSnapshot["lipSyncStatus"];
  lipSyncError?: string;
}): InstanceModSnapshot => {
  const {
    base,
    modsInfo,
    enabledByFolder,
    lipSyncStatus,
    lipSyncError = "",
  } = args;
  const { normalItems } = buildListItems({
    modsInfo,
    modLIPStateByFolder: new Map(),
    lipInstallStateByIdentifier: new Map(),
    enabledByFolder,
    sortDirection: "asc",
  });

  return {
    ...base,
    status: "ready",
    lipSyncStatus,
    lipSyncError,
    modsInfo,
    enabledByFolder,
    modLIPStateByFolder: new Map(),
    lipGroupItems: [],
    normalItems,
    lipInstallStateByIdentifier: new Map(),
    updatedAt: Date.now(),
    error: "",
  };
};

export const ModIntelligenceProvider: React.FC<{
  children: React.ReactNode;
}> = ({ children }) => {
  const { currentVersionName } = useCurrentVersion();
  const startupInteractive = useStartupInteractive();
  const [lipSourceLoaded, setLipSourceLoaded] = useState(false);
  const [snapshotRevision, setRevision] = useState(0);

  const snapshotsRef = useRef<Map<string, InstanceModSnapshot>>(new Map());
  const inFlightRef = useRef<Map<string, Promise<void>>>(new Map());
  const packageStateCacheRef = useRef<Map<string, PackageStateCacheValue>>(
    new Map(),
  );

  const lipPackagesByNameRef = useRef<Record<string, LIPPackageBasicInfo[]>>(
    {},
  );
  const lipPackageByIdentifierRef = useRef<Record<string, LIPPackageBasicInfo>>(
    {},
  );
  const selfVariantCandidatesRef = useRef<
    ReturnType<typeof buildSelfVariantCandidates>
  >([]);
  const lipSourceErrorRef = useRef("");
  // Bumped each time the refs above are replaced; an instance synced against
  // an older version is re-synced on its next hydration.
  const lipSourceVersionRef = useRef(0);
  const syncedSourceVersionRef = useRef<Map<string, number>>(new Map());
  const lipSourceLoadRef = useRef<{
    promise: Promise<void>;
    forced: boolean;
  } | null>(null);
  const lipSourceAttemptAtRef = useRef(0);
  const mountedRef = useRef(true);
  const ensureInstanceHydratedRef = useRef<
    ModIntelligenceContextValue["ensureInstanceHydrated"] | null
  >(null);

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
    };
  }, []);

  const bumpRevision = useCallback(() => {
    setRevision((prev) => prev + 1);
  }, []);

  const setSnapshot = useCallback(
    (instanceName: string, next: InstanceModSnapshot) => {
      const key = String(instanceName || "").trim();
      if (!key) return;
      snapshotsRef.current.set(key, next);
      bumpRevision();
    },
    [bumpRevision],
  );

  const queryInstallStates = useCallback(
    async (
      instanceName: string,
      identifiers: CandidateLIPIdentifier[],
    ): Promise<Map<string, LIPPackageInstallState>> => {
      const normalizedName = String(instanceName || "").trim();
      if (!normalizedName || identifiers.length === 0) {
        return new Map();
      }

      const requestIdentifiers = identifiers
        .map((item) =>
          String(item.identifierKey || item.identifier || "").trim(),
        )
        .filter(Boolean);

      if (requestIdentifiers.length === 0) {
        return new Map();
      }

      try {
        const raw = await GetLIPPackageInstallStates(
          normalizedName,
          requestIdentifiers,
        );
        const parsedEntries = parseInstallStateEntries(raw);
        const nextMap = new Map<string, LIPPackageInstallState>();

        for (const entry of parsedEntries) {
          if (!entry.lookupKey || nextMap.has(entry.lookupKey)) {
            continue;
          }
          nextMap.set(entry.lookupKey, entry.state);
          packageStateCacheRef.current.set(
            `${normalizedName}::${entry.lookupKey}`,
            { at: Date.now(), state: entry.state },
          );
        }

        for (const request of identifiers) {
          const lookupKey = normalizeIdentifierLookupKey(
            request.identifierKey || request.identifier || "",
          );
          if (!lookupKey || nextMap.has(lookupKey)) continue;
          nextMap.set(lookupKey, {
            installed: false,
            explicitInstalled: false,
            installedVersion: "",
            error: "ERR_LIP_PACKAGE_QUERY_FAILED",
          });
        }

        return nextMap;
      } catch (error) {
        const errorCode =
          parseErrorCode(error) || "ERR_LIP_PACKAGE_QUERY_FAILED";
        const nextMap = new Map<string, LIPPackageInstallState>();

        for (const request of identifiers) {
          const lookupKey = normalizeIdentifierLookupKey(
            request.identifierKey || request.identifier || "",
          );
          if (!lookupKey || nextMap.has(lookupKey)) continue;

          const state: LIPPackageInstallState = {
            installed: false,
            explicitInstalled: false,
            installedVersion: "",
            error: errorCode,
          };
          nextMap.set(lookupKey, state);
          packageStateCacheRef.current.set(`${normalizedName}::${lookupKey}`, {
            at: Date.now(),
            state,
          });
        }

        return nextMap;
      }
    },
    [],
  );

  const queryInstallState = useCallback(
    async (
      instanceName: string,
      identifier: string,
    ): Promise<LIPPackageInstallState> => {
      const normalizedIdentifier = String(identifier || "").trim();
      if (!String(instanceName || "").trim() || !normalizedIdentifier) {
        return emptyInstallState();
      }

      const result = await queryInstallStates(instanceName, [
        {
          identifier: normalizedIdentifier,
          identifierKey: normalizedIdentifier,
        },
      ]);
      return (
        result.get(normalizeIdentifierLookupKey(normalizedIdentifier)) || {
          installed: false,
          explicitInstalled: false,
          installedVersion: "",
          error: "ERR_LIP_PACKAGE_QUERY_FAILED",
        }
      );
    },
    [queryInstallStates],
  );

  const syncInstanceLipState = useCallback(
    async (instanceName: string, baseSnapshot: InstanceModSnapshot) => {
      const normalizedName = String(instanceName || "").trim();
      if (!normalizedName) return;

      const currentBaseSnapshot =
        snapshotsRef.current.get(normalizedName) || baseSnapshot;

      if (!lipSourceLoaded) {
        // LeviLamina state only needs the local package state, not the remote index.
        const llState = await queryInstallState(
          normalizedName,
          LEVILAMINA_IDENTIFIER,
        );
        setSnapshot(normalizedName, {
          ...buildFallbackSnapshot({
            base: snapshotsRef.current.get(normalizedName) || baseSnapshot,
            modsInfo: currentBaseSnapshot.modsInfo,
            enabledByFolder: currentBaseSnapshot.enabledByFolder,
            lipSyncStatus: "loading",
          }),
          llState,
        });
        return;
      }

      const currentSnapshot =
        snapshotsRef.current.get(normalizedName) || baseSnapshot;

      if (lipSourceErrorRef.current) {
        const llState = await queryInstallState(
          normalizedName,
          LEVILAMINA_IDENTIFIER,
        );
        setSnapshot(normalizedName, {
          ...buildFallbackSnapshot({
            base: currentSnapshot,
            modsInfo: currentSnapshot.modsInfo,
            enabledByFolder: currentSnapshot.enabledByFolder,
            lipSyncStatus: "error",
            lipSyncError: lipSourceErrorRef.current,
          }),
          llState,
        });
        return;
      }

      const modLIPStateByFolder = buildModLIPStateByFolder({
        modsInfo: currentSnapshot.modsInfo,
        lipSourceLoaded: true,
        selfVariantCandidates: selfVariantCandidatesRef.current,
        lipPackagesByName: lipPackagesByNameRef.current,
        lipPackageByIdentifier: lipPackageByIdentifierRef.current,
      });

      const candidateIdentifiers =
        collectCandidateLIPIdentifiers(modLIPStateByFolder);
      const llCandidate: CandidateLIPIdentifier = {
        identifier: LEVILAMINA_IDENTIFIER,
        identifierKey: LEVILAMINA_IDENTIFIER,
      };
      const [allInstallStates, gameVersion, gameToLLVersions] =
        await Promise.all([
          queryInstallStates(normalizedName, [
            llCandidate,
            ...candidateIdentifiers,
          ]),
          loadInstanceGameVersion(normalizedName),
          loadLeviLaminaVersionDB(),
        ]);
      const llState =
        allInstallStates.get(
          normalizeIdentifierLookupKey(LEVILAMINA_IDENTIFIER),
        ) || emptyInstallState();
      // Offer only releases that run on this instance's game version (#320).
      const compatibleModLIPStateByFolder = buildModLIPStateByFolder({
        modsInfo: currentSnapshot.modsInfo,
        lipSourceLoaded: true,
        selfVariantCandidates: selfVariantCandidatesRef.current,
        lipPackagesByName: lipPackagesByNameRef.current,
        lipPackageByIdentifier: lipPackageByIdentifierRef.current,
        compatibleLLVersions: resolveCompatibleLLVersions({
          gameVersion,
          gameToLLVersions,
          installedLLVersion: llState.installed ? llState.installedVersion : "",
        }),
      });
      const lipInstallStateByIdentifier = new Map<
        string,
        LIPPackageInstallState
      >();
      for (const item of candidateIdentifiers) {
        const lookupKey = normalizeIdentifierLookupKey(item.identifierKey);
        const state = allInstallStates.get(lookupKey);
        if (!state) continue;
        lipInstallStateByIdentifier.set(lookupKey, state);
      }

      const llBlockingError = Boolean(llState.error);
      const hasBlockingError =
        llBlockingError ||
        Array.from(lipInstallStateByIdentifier.values()).some((state) =>
          Boolean(state.error),
        );

      if (hasBlockingError) {
        const firstError =
          (llBlockingError
            ? llState.error
            : Array.from(lipInstallStateByIdentifier.values()).find(
                (state) => Boolean(state.error),
              )?.error) || "ERR_LIP_PACKAGE_QUERY_FAILED";

        setSnapshot(normalizedName, {
          ...buildFallbackSnapshot({
            base: currentSnapshot,
            modsInfo: currentSnapshot.modsInfo,
            enabledByFolder: currentSnapshot.enabledByFolder,
            lipSyncStatus: "error",
            lipSyncError: String(firstError || "").trim(),
          }),
          llState,
        });
        return;
      }

      const { lipGroupItems, normalItems } = buildListItems({
        modsInfo: currentSnapshot.modsInfo,
        modLIPStateByFolder: compatibleModLIPStateByFolder,
        lipInstallStateByIdentifier,
        enabledByFolder: currentSnapshot.enabledByFolder,
        sortDirection: "asc",
      });

      setSnapshot(normalizedName, {
        ...currentSnapshot,
        status: "ready",
        lipSyncStatus: "ready",
        lipSyncError: "",
        modLIPStateByFolder: compatibleModLIPStateByFolder,
        lipGroupItems,
        normalItems,
        lipInstallStateByIdentifier,
        llState,
        updatedAt: Date.now(),
        error: "",
      });
    },
    [lipSourceLoaded, queryInstallState, queryInstallStates, setSnapshot],
  );

  /**
   * Loads the LIP index into the refs (content.ts refetches it once stale, or
   * when forced). Concurrent calls share one load; a forced call does not
   * settle for an unforced one already running.
   */
  const loadLIPSource = useCallback(
    async (forceRefresh: boolean): Promise<void> => {
      const pending = lipSourceLoadRef.current;
      if (pending && (pending.forced || !forceRefresh)) return pending.promise;

      const load = { forced: forceRefresh } as {
        promise: Promise<void>;
        forced: boolean;
      };
      load.promise = (async () => {
        if (pending) await pending.promise.catch(() => {});
        lipSourceAttemptAtRef.current = Date.now();
        try {
          const { packages, selfVariantRelations: relations } =
            await fetchLIPModsSource({ forceRefresh });
          if (!mountedRef.current) return;

          const groupedByName: Record<string, LIPPackageBasicInfo[]> = {};
          const groupedByIdentifier: Record<string, LIPPackageBasicInfo> = {};

          for (const pkg of packages || []) {
            const normalizedName = String(pkg?.name || "")
              .trim()
              .toLowerCase();
            if (normalizedName) {
              if (!Array.isArray(groupedByName[normalizedName])) {
                groupedByName[normalizedName] = [];
              }
              groupedByName[normalizedName].push(pkg);
            }

            const identifierLookupKey = normalizeIdentifierLookupKey(
              String(pkg?.identifier || ""),
            );
            if (
              identifierLookupKey &&
              !groupedByIdentifier[identifierLookupKey]
            ) {
              groupedByIdentifier[identifierLookupKey] = pkg;
            }
          }

          lipSourceErrorRef.current = "";
          lipPackagesByNameRef.current = groupedByName;
          lipPackageByIdentifierRef.current = groupedByIdentifier;
          selfVariantCandidatesRef.current = buildSelfVariantCandidates(
            Array.isArray(relations) ? relations : [],
          );
        } catch (error) {
          if (!mountedRef.current) return;
          // Only reached with no index loaded at all: content.ts keeps
          // serving a previously loaded one when a refetch fails.
          lipSourceErrorRef.current =
            parseErrorCode(error) || "ERR_LIP_PACKAGE_QUERY_FAILED";
          lipPackagesByNameRef.current = {};
          lipPackageByIdentifierRef.current = {};
          selfVariantCandidatesRef.current = [];
        } finally {
          if (lipSourceLoadRef.current === load) {
            lipSourceLoadRef.current = null;
          }
        }

        const reloaded = lipSourceVersionRef.current > 0;
        lipSourceVersionRef.current += 1;
        setLipSourceLoaded(true);
        bumpRevision();
        // On a reload, instances matched against the previous index are
        // re-synced (the first load is handled by the lipSourceLoaded effect).
        if (reloaded) {
          for (const name of Array.from(snapshotsRef.current.keys())) {
            void ensureInstanceHydratedRef.current?.(name, {
              background: true,
              reason: "lip-source-reloaded",
            });
          }
        }
      })();

      lipSourceLoadRef.current = load;
      return load.promise;
    },
    [bumpRevision],
  );

  /** Whether the loaded LIP index is stale and due for an automatic reload. */
  const shouldReloadLIPSource = useCallback(
    () =>
      lipSourceLoaded &&
      !lipSourceLoadRef.current &&
      !isLIPIndexCacheFresh() &&
      Date.now() - lipSourceAttemptAtRef.current >=
        LIP_SOURCE_RETRY_INTERVAL_MS,
    [lipSourceLoaded],
  );

  useEffect(() => {
    if (!startupInteractive) return;
    void loadLIPSource(false);
  }, [startupInteractive, loadLIPSource]);

  const ensureInstanceHydrated = useCallback<
    ModIntelligenceContextValue["ensureInstanceHydrated"]
  >(
    async (instanceName, opts) => {
      const normalizedName = String(instanceName || "").trim();
      if (!normalizedName) return;

      const force = opts?.force === true;
      const now = Date.now();
      const existing = snapshotsRef.current.get(normalizedName);
      // A stale index is reloaded in the background; its completion re-syncs
      // the instances matched against the previous one.
      if (shouldReloadLIPSource()) void loadLIPSource(false);
      const sourceOutdated =
        lipSourceLoaded &&
        syncedSourceVersionRef.current.get(normalizedName) !==
          lipSourceVersionRef.current;
      if (
        !force &&
        !sourceOutdated &&
        existing &&
        existing.status === "ready" &&
        now - existing.updatedAt < INSTANCE_CACHE_TTL_MS &&
        (!lipSourceLoaded ||
          existing.lipSyncStatus === "ready" ||
          existing.lipSyncStatus === "error")
      ) {
        return;
      }

      const pending = inFlightRef.current.get(normalizedName);
      if (pending) return pending;

      const run = (async () => {
        let syncedVersion: number | null = null;
        const previous =
          snapshotsRef.current.get(normalizedName) || buildInitialSnapshot();
        setSnapshot(normalizedName, {
          ...previous,
          status: previous.updatedAt > 0 ? "refreshing" : "loading",
          error: "",
        });

        try {
          const mods = filterVisibleMods(await GetMods(normalizedName));
          const enabledEntries = await Promise.all(
            mods.map(async (mod) => {
              const folder =
                String((mod as any)?.folder || "").trim() ||
                String(mod?.name || "").trim();
              if (!folder) return ["", false] as const;
              try {
                const enabled = await (IsModEnabled as any)?.(
                  normalizedName,
                  folder,
                );
                return [folder, Boolean(enabled)] as const;
              } catch {
                return [folder, false] as const;
              }
            }),
          );

          const enabledByFolder = new Map<string, boolean>();
          for (const [folder, enabled] of enabledEntries) {
            if (!folder) continue;
            enabledByFolder.set(folder, enabled);
          }

          const localSnapshot = buildFallbackSnapshot({
            base: previous,
            modsInfo: mods,
            enabledByFolder,
            lipSyncStatus: "loading",
          });
          setSnapshot(normalizedName, localSnapshot);

          syncedVersion = lipSourceVersionRef.current;
          syncedSourceVersionRef.current.set(normalizedName, syncedVersion);
          await syncInstanceLipState(normalizedName, localSnapshot);
        } catch (error) {
          const current = snapshotsRef.current.get(normalizedName) || previous;
          setSnapshot(normalizedName, {
            ...current,
            status: "error",
            error:
              parseErrorCode(error) || "ERR_MOD_INTELLIGENCE_REFRESH_FAILED",
            updatedAt: current.updatedAt || Date.now(),
          });
        } finally {
          inFlightRef.current.delete(normalizedName);
        }
        // The index was reloaded while this run matched against the old one.
        if (
          mountedRef.current &&
          syncedVersion !== null &&
          syncedVersion !== lipSourceVersionRef.current
        ) {
          void ensureInstanceHydratedRef.current?.(normalizedName, {
            background: true,
            reason: "lip-source-reloaded",
          });
        }
      })();

      inFlightRef.current.set(normalizedName, run);
      return run;
    },
    [
      lipSourceLoaded,
      loadLIPSource,
      setSnapshot,
      shouldReloadLIPSource,
      syncInstanceLipState,
    ],
  );

  ensureInstanceHydratedRef.current = ensureInstanceHydrated;

  const refreshInstance = useCallback<
    ModIntelligenceContextValue["refreshInstance"]
  >(
    async (instanceName, _reason, opts) => {
      if (opts?.reloadSource) await loadLIPSource(true);
      await ensureInstanceHydrated(instanceName, {
        force: true,
        background: false,
      });
    },
    [ensureInstanceHydrated, loadLIPSource],
  );

  // Instances matched against the previous index re-sync once it reloads.
  const reloadLIPSource = useCallback<
    ModIntelligenceContextValue["reloadLIPSource"]
  >(
    async (opts) => {
      await loadLIPSource(opts?.forceRefresh === true);
    },
    [loadLIPSource],
  );

  // A launcher left open picks up new mod versions: coming back to it
  // reloads an index older than its TTL, which re-syncs the instances.
  useEffect(() => {
    if (!startupInteractive) return;
    const onActive = () => {
      if (document.visibilityState === "hidden") return;
      if (shouldReloadLIPSource()) void loadLIPSource(false);
    };
    window.addEventListener("focus", onActive);
    document.addEventListener("visibilitychange", onActive);
    return () => {
      window.removeEventListener("focus", onActive);
      document.removeEventListener("visibilitychange", onActive);
    };
  }, [loadLIPSource, shouldReloadLIPSource, startupInteractive]);

  const invalidateInstance = useCallback<
    ModIntelligenceContextValue["invalidateInstance"]
  >(
    (instanceName, reason) => {
      const normalizedName = String(instanceName || "").trim();
      if (!normalizedName) return;
      const previous =
        snapshotsRef.current.get(normalizedName) || buildInitialSnapshot();
      setSnapshot(normalizedName, {
        ...previous,
        status: "idle",
        lipSyncStatus: "idle",
        lipSyncError: "",
        updatedAt: 0,
        error: reason ? String(reason) : "",
      });
    },
    [setSnapshot],
  );

  const getInstanceSnapshot = useCallback<
    ModIntelligenceContextValue["getInstanceSnapshot"]
  >((instanceName) => {
    const normalizedName = String(instanceName || "").trim();
    if (!normalizedName) return null;
    return snapshotsRef.current.get(normalizedName) || null;
  }, []);

  const ensurePackageInstallState = useCallback<
    ModIntelligenceContextValue["ensurePackageInstallState"]
  >(
    async (instanceName, identifier) => {
      const normalizedName = String(instanceName || "").trim();
      const rawIdentifier = String(identifier || "").trim();
      const lookupKey = normalizeIdentifierLookupKey(rawIdentifier);
      if (!normalizedName || !lookupKey) {
        return emptyInstallState();
      }

      const snapshot = snapshotsRef.current.get(normalizedName);
      if (snapshot) {
        const fromSnapshot = snapshot.lipInstallStateByIdentifier.get(lookupKey);
        if (fromSnapshot) return fromSnapshot;
      }

      const cacheKey = `${normalizedName}::${lookupKey}`;
      const cached = packageStateCacheRef.current.get(cacheKey);
      if (cached && Date.now() - cached.at < PACKAGE_STATE_CACHE_TTL_MS) {
        return cached.state;
      }

      const state = await queryInstallState(normalizedName, rawIdentifier);
      packageStateCacheRef.current.set(cacheKey, { at: Date.now(), state });

      if (snapshot) {
        const nextInstallMap = new Map(snapshot.lipInstallStateByIdentifier);
        nextInstallMap.set(lookupKey, state);
        setSnapshot(normalizedName, {
          ...snapshot,
          lipInstallStateByIdentifier: nextInstallMap,
        });
      }

      return state;
    },
    [queryInstallState, setSnapshot],
  );

  useEffect(() => {
    if (!currentVersionName) return;
    void ensureInstanceHydrated(currentVersionName, { background: true });
  }, [currentVersionName, lipSourceLoaded, ensureInstanceHydrated]);

  useEffect(() => {
    const off = Events.On("lip_task_finished", (event: unknown) => {
      const maybeEnvelope = event as { data?: unknown };
      const payload =
        maybeEnvelope &&
        typeof maybeEnvelope === "object" &&
        "data" in maybeEnvelope
          ? (maybeEnvelope.data as any)
          : (event as any);
      if (!payload || typeof payload !== "object") return;

      const success = Boolean((payload as any).success);
      if (!success) return;

      const target = String((payload as any).target || "").trim();
      if (target) {
        void refreshInstance(target, "lip-task-finished");
        return;
      }

      if (currentVersionName) {
        void refreshInstance(currentVersionName, "lip-task-finished-current");
      }
    });

    return () => {
      try {
        off && off();
      } catch {}
    };
  }, [currentVersionName, refreshInstance]);

  const value = useMemo<ModIntelligenceContextValue>(
    () => ({
      lipSourceLoaded,
      snapshotRevision,
      ensureInstanceHydrated,
      getInstanceSnapshot,
      ensurePackageInstallState,
      invalidateInstance,
      refreshInstance,
      reloadLIPSource,
    }),
    [
      lipSourceLoaded,
      snapshotRevision,
      ensureInstanceHydrated,
      getInstanceSnapshot,
      ensurePackageInstallState,
      invalidateInstance,
      refreshInstance,
      reloadLIPSource,
    ],
  );

  return (
    <ModIntelligenceContext.Provider value={value}>
      {children}
    </ModIntelligenceContext.Provider>
  );
};

export const useModIntelligence = (): ModIntelligenceContextValue => {
  const context = useContext(ModIntelligenceContext);
  if (!context) {
    throw new Error(
      "useModIntelligence must be used within ModIntelligenceProvider",
    );
  }
  return context;
};
