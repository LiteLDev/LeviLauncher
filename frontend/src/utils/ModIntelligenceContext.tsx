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
  GetInstalledPackageStates,
  GetPackageInstallStates,
} from "bindings/github.com/liteldev/LeviLauncher/internal/app/minecraft";
import { GetVersionMeta } from "bindings/github.com/liteldev/LeviLauncher/internal/app/versionservice";
import { GetMods } from "bindings/github.com/liteldev/LeviLauncher/internal/app/modsservice";
import * as types from "bindings/github.com/liteldev/LeviLauncher/internal/types/models";
import {
  fetchPackageModsSource,
  isPackageIndexCacheFresh,
  type PackageBasicInfo,
} from "@/utils/content";
import { LAUNCHER_PLATFORM } from "@/utils/modCatalog";
import { useCurrentVersion } from "@/utils/CurrentVersionContext";
import {
  buildInstalledPackageFolders,
  buildListItems,
  buildModPackageStateByFolder,
  buildSelfVariantCandidates,
  collectCandidatePackageIdentifiers,
  filterVisibleMods,
  parsePackageInstallState,
  type CandidatePackageIdentifier,
  type InstalledPackageFolderBinding,
  type PackageInstallState,
  type PackageGroupItem,
  type ModPackageState,
  type ModListItem,
  normalizeIdentifierLookupKey,
  resolveCompatibleLLVersions,
} from "@/utils/modIntelligenceResolver";
import { useStartupInteractive } from "@/utils/startupState";

export type InstanceModSnapshot = {
  status: "idle" | "loading" | "ready" | "refreshing" | "error";
  pkgSyncStatus: "idle" | "loading" | "ready" | "error";
  pkgSyncError: string;
  modsInfo: types.ModInfo[];
  enabledByFolder: Map<string, boolean>;
  modPackageStateByFolder: Map<string, ModPackageState>;
  pkgGroupItems: PackageGroupItem[];
  normalItems: ModListItem[];
  // Keyed by package id (normalizeIdentifierLookupKey).
  pkgInstallStateByIdentifier: Map<string, PackageInstallState>;
  llState: PackageInstallState;
  updatedAt: number;
  error?: string;
};

type ModIntelligenceContextValue = {
  pkgSourceLoaded: boolean;
  snapshotRevision: number;
  ensureInstanceHydrated: (
    instanceName: string,
    opts?: { force?: boolean; background?: boolean; reason?: string },
  ) => Promise<void>;
  getInstanceSnapshot: (instanceName: string) => InstanceModSnapshot | null;
  ensurePackageInstallState: (
    instanceName: string,
    identifier: string,
  ) => Promise<PackageInstallState>;
  invalidateInstance: (instanceName: string, reason?: string) => void;
  patchEnabledStates: (
    instanceName: string,
    updates: Record<string, boolean>,
  ) => void;
  /** `reloadSource` also refetches the package index (the mods page's refresh button). */
  refreshInstance: (
    instanceName: string,
    reason?: string,
    opts?: { reloadSource?: boolean },
  ) => Promise<void>;
  /** Re-reads the package index (refetching it when stale or forced); instances re-sync against it. */
  reloadPackageSource: (opts?: { forceRefresh?: boolean }) => Promise<void>;
};

const ModIntelligenceContext = createContext<
  ModIntelligenceContextValue | undefined
>(undefined);

const INSTANCE_CACHE_TTL_MS = 30_000;
const PACKAGE_STATE_CACHE_TTL_MS = 30_000;
// Least time between automatic reloads of a stale package index, so an unreachable
// catalogue is not refetched on every hydration.
const PKG_SOURCE_RETRY_INTERVAL_MS = 60_000;
const LEVILAMINA_IDENTIFIER = "LiteLDev/LeviLamina";

const emptyInstallState = (): PackageInstallState => ({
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
  pkgSyncStatus: "idle",
  pkgSyncError: "",
  modsInfo: [],
  enabledByFolder: new Map(),
  modPackageStateByFolder: new Map(),
  pkgGroupItems: [],
  normalItems: [],
  pkgInstallStateByIdentifier: new Map(),
  llState: emptyInstallState(),
  updatedAt: 0,
});

type PackageStateCacheValue = {
  at: number;
  state: PackageInstallState;
};

type ParsedInstallStateEntry = {
  identifierKey: string;
  lookupKey: string;
  state: PackageInstallState;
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
        state: parsePackageInstallState(record.state),
      } satisfies ParsedInstallStateEntry;
    })
    .filter((item): item is ParsedInstallStateEntry => Boolean(item));
};

const buildFallbackSnapshot = (args: {
  base: InstanceModSnapshot;
  modsInfo: types.ModInfo[];
  enabledByFolder: Map<string, boolean>;
  pkgSyncStatus: InstanceModSnapshot["pkgSyncStatus"];
  pkgSyncError?: string;
}): InstanceModSnapshot => {
  const {
    base,
    modsInfo,
    enabledByFolder,
    pkgSyncStatus,
    pkgSyncError = "",
  } = args;
  const { normalItems } = buildListItems({
    modsInfo,
    modPackageStateByFolder: new Map(),
    pkgInstallStateByIdentifier: new Map(),
    enabledByFolder,
    sortDirection: "asc",
  });

  return {
    ...base,
    status: "ready",
    pkgSyncStatus,
    pkgSyncError,
    modsInfo,
    enabledByFolder,
    modPackageStateByFolder: new Map(),
    pkgGroupItems: [],
    normalItems,
    pkgInstallStateByIdentifier: new Map(),
    updatedAt: Date.now(),
    error: "",
  };
};

// Only keep the data needed for version matching. Recheck against the online
// catalogue on every launch, even when the local snapshot is still usable.
const indexKey = "ll.modSource.v1." + LAUNCHER_PLATFORM;
type ModSource = Awaited<ReturnType<typeof fetchPackageModsSource>>;

function cacheModSource(source: ModSource) {
  try {
    const packages = source.packages.map(
      ({ name, identifier, versions, files }) => ({
        name,
        identifier,
        versions,
        files: files?.map(
          ({ version, llDependencyRanges, gameDependencyRanges }) => ({
            version,
            llDependencyRanges,
            gameDependencyRanges,
          }),
        ),
      }),
    );
    localStorage.setItem(
      indexKey,
      JSON.stringify({
        at: Date.now(),
        packages,
        selfVariantRelations: source.selfVariantRelations,
      }),
    );
  } catch {
    /* The live catalogue also works when storage is full. */
  }
}

export const ModIntelligenceProvider: React.FC<{
  children: React.ReactNode;
}> = ({ children }) => {
  const { currentVersionName } = useCurrentVersion();
  const startupInteractive = useStartupInteractive();
  const [pkgSourceLoaded, setPackageSourceLoaded] = useState(false);
  const [snapshotRevision, setRevision] = useState(0);

  const snapshotsRef = useRef<Map<string, InstanceModSnapshot>>(new Map());
  const inFlightRef = useRef<Map<string, Promise<void>>>(new Map());
  const packageStateCacheRef = useRef<Map<string, PackageStateCacheValue>>(
    new Map(),
  );

  const pkgPackagesByNameRef = useRef<Record<string, PackageBasicInfo[]>>({});
  const pkgPackageByIdentifierRef = useRef<Record<string, PackageBasicInfo>>(
    {},
  );
  const selfVariantCandidatesRef = useRef<
    ReturnType<typeof buildSelfVariantCandidates>
  >([]);
  const pkgSourceErrorRef = useRef("");
  // Bumped each time the refs above are replaced; an instance synced against
  // an older version is re-synced on its next hydration.
  const pkgSourceVersionRef = useRef(0);
  const syncedSourceVersionRef = useRef<Map<string, number>>(new Map());
  const pkgSourceLoadRef = useRef<{
    promise: Promise<void>;
    forced: boolean;
  } | null>(null);
  const pkgSourceAttemptAtRef = useRef(0);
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
      identifiers: CandidatePackageIdentifier[],
    ): Promise<Map<string, PackageInstallState>> => {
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
        const raw = await GetPackageInstallStates(
          normalizedName,
          requestIdentifiers,
        );
        const parsedEntries = parseInstallStateEntries(raw);
        const nextMap = new Map<string, PackageInstallState>();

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
            error: "ERR_PKG_QUERY_FAILED",
          });
        }

        return nextMap;
      } catch (error) {
        const errorCode = parseErrorCode(error) || "ERR_PKG_QUERY_FAILED";
        const nextMap = new Map<string, PackageInstallState>();

        for (const request of identifiers) {
          const lookupKey = normalizeIdentifierLookupKey(
            request.identifierKey || request.identifier || "",
          );
          if (!lookupKey || nextMap.has(lookupKey)) continue;

          const state: PackageInstallState = {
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
    ): Promise<PackageInstallState> => {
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
          error: "ERR_PKG_QUERY_FAILED",
        }
      );
    },
    [queryInstallStates],
  );

  /**
   * The mod folders the package manager records for the instance's installed
   * packages, keyed case-insensitively. Empty when the records cannot be
   * read; the catalogue name matching then applies as before.
   */
  const loadInstalledPackageFolders = useCallback(
    async (
      instanceName: string,
    ): Promise<Map<string, InstalledPackageFolderBinding>> => {
      try {
        const raw = await GetInstalledPackageStates(instanceName);
        const states = parseInstallStateEntries(raw).map(
          (entry) => entry.state,
        );
        return buildInstalledPackageFolders(states);
      } catch {
        return new Map();
      }
    },
    [],
  );

  const syncInstancePackageState = useCallback(
    async (instanceName: string, baseSnapshot: InstanceModSnapshot) => {
      const normalizedName = String(instanceName || "").trim();
      if (!normalizedName) return;

      const currentBaseSnapshot =
        snapshotsRef.current.get(normalizedName) || baseSnapshot;

      if (!pkgSourceLoaded && !pkgSourceVersionRef.current) {
        // LeviLamina state only needs the local package state, not the remote index.
        const llState = await queryInstallState(
          normalizedName,
          LEVILAMINA_IDENTIFIER,
        );
        setSnapshot(normalizedName, {
          ...buildFallbackSnapshot({
            base: snapshotsRef.current.get(normalizedName) || baseSnapshot,
            modsInfo: currentBaseSnapshot.modsInfo,
            enabledByFolder:
              snapshotsRef.current.get(normalizedName)?.enabledByFolder ||
              currentBaseSnapshot.enabledByFolder,
            pkgSyncStatus: "loading",
          }),
          llState,
        });
        return;
      }

      const currentSnapshot =
        snapshotsRef.current.get(normalizedName) || baseSnapshot;

      if (pkgSourceErrorRef.current) {
        const llState = await queryInstallState(
          normalizedName,
          LEVILAMINA_IDENTIFIER,
        );
        setSnapshot(normalizedName, {
          ...buildFallbackSnapshot({
            base: currentSnapshot,
            modsInfo: currentSnapshot.modsInfo,
            enabledByFolder:
              snapshotsRef.current.get(normalizedName)?.enabledByFolder ||
              currentSnapshot.enabledByFolder,
            pkgSyncStatus: "error",
            pkgSyncError: pkgSourceErrorRef.current,
          }),
          llState,
        });
        return;
      }

      // The package manager's install records name the mod folders of each
      // package, whatever the catalogue calls it.
      const installedPackageFolders =
        await loadInstalledPackageFolders(normalizedName);

      const modPackageStateByFolder = buildModPackageStateByFolder({
        modsInfo: currentSnapshot.modsInfo,
        pkgSourceLoaded: true,
        selfVariantCandidates: selfVariantCandidatesRef.current,
        pkgPackagesByName: pkgPackagesByNameRef.current,
        pkgPackageByIdentifier: pkgPackageByIdentifierRef.current,
        installedPackageFolders,
      });

      const candidateIdentifiers = collectCandidatePackageIdentifiers(
        modPackageStateByFolder,
      );
      const llCandidate: CandidatePackageIdentifier = {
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
      const compatibleModPackageStateByFolder = buildModPackageStateByFolder({
        modsInfo: currentSnapshot.modsInfo,
        pkgSourceLoaded: true,
        selfVariantCandidates: selfVariantCandidatesRef.current,
        pkgPackagesByName: pkgPackagesByNameRef.current,
        pkgPackageByIdentifier: pkgPackageByIdentifierRef.current,
        installedPackageFolders,
        compatibleLLVersions: resolveCompatibleLLVersions({
          gameVersion,
          gameToLLVersions,
          installedLLVersion: llState.installed ? llState.installedVersion : "",
        }),
        gameVersion,
      });
      const pkgInstallStateByIdentifier = new Map<
        string,
        PackageInstallState
      >();
      for (const item of candidateIdentifiers) {
        const lookupKey = normalizeIdentifierLookupKey(item.identifierKey);
        const state = allInstallStates.get(lookupKey);
        if (!state) continue;
        pkgInstallStateByIdentifier.set(lookupKey, state);
      }

      const llBlockingError = Boolean(llState.error);
      const hasBlockingError =
        llBlockingError ||
        Array.from(pkgInstallStateByIdentifier.values()).some((state) =>
          Boolean(state.error),
        );

      if (hasBlockingError) {
        const firstError =
          (llBlockingError
            ? llState.error
            : Array.from(pkgInstallStateByIdentifier.values()).find((state) =>
                Boolean(state.error),
              )?.error) || "ERR_PKG_QUERY_FAILED";

        setSnapshot(normalizedName, {
          ...buildFallbackSnapshot({
            base: currentSnapshot,
            modsInfo: currentSnapshot.modsInfo,
            enabledByFolder:
              snapshotsRef.current.get(normalizedName)?.enabledByFolder ||
              currentSnapshot.enabledByFolder,
            pkgSyncStatus: "error",
            pkgSyncError: String(firstError || "").trim(),
          }),
          llState,
        });
        return;
      }

      const latest =
        snapshotsRef.current.get(normalizedName) || currentSnapshot;
      const { pkgGroupItems, normalItems } = buildListItems({
        modsInfo: latest.modsInfo,
        modPackageStateByFolder: compatibleModPackageStateByFolder,
        pkgInstallStateByIdentifier,
        enabledByFolder: latest.enabledByFolder,
        sortDirection: "asc",
      });

      setSnapshot(normalizedName, {
        ...latest,
        status: "ready",
        pkgSyncStatus: "ready",
        pkgSyncError: "",
        modPackageStateByFolder: compatibleModPackageStateByFolder,
        pkgGroupItems,
        normalItems,
        pkgInstallStateByIdentifier,
        llState,
        updatedAt: Date.now(),
        error: "",
      });
    },
    [
      pkgSourceLoaded,
      loadInstalledPackageFolders,
      queryInstallState,
      queryInstallStates,
      setSnapshot,
    ],
  );

  const installSource = useCallback(
    ({ packages, selfVariantRelations: relations }: ModSource) => {
      const groupedByName: Record<string, PackageBasicInfo[]> = {};
      const groupedByIdentifier: Record<string, PackageBasicInfo> = {};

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
        if (identifierLookupKey && !groupedByIdentifier[identifierLookupKey]) {
          groupedByIdentifier[identifierLookupKey] = pkg;
        }
      }

      pkgSourceErrorRef.current = "";
      pkgPackagesByNameRef.current = groupedByName;
      pkgPackageByIdentifierRef.current = groupedByIdentifier;
      selfVariantCandidatesRef.current = buildSelfVariantCandidates(
        Array.isArray(relations) ? relations : [],
      );
    },
    [],
  );

  /**
   * Loads the package index into the refs (content.ts refetches it once stale, or
   * when forced). Concurrent calls share one load; a forced call does not
   * settle for an unforced one already running.
   */
  const loadPackageSource = useCallback(
    async (forceRefresh: boolean): Promise<void> => {
      const pending = pkgSourceLoadRef.current;
      if (pending && (pending.forced || !forceRefresh)) return pending.promise;

      const load = { forced: forceRefresh } as {
        promise: Promise<void>;
        forced: boolean;
      };
      load.promise = (async () => {
        if (pending) await pending.promise.catch(() => {});
        pkgSourceAttemptAtRef.current = Date.now();
        if (!pkgSourceVersionRef.current) {
          try {
            const cached = JSON.parse(localStorage.getItem(indexKey) || "null");
            if (
              Array.isArray(cached?.packages) &&
              Date.now() - cached.at < 86400000
            ) {
              installSource(cached);
              pkgSourceVersionRef.current++;
              setPackageSourceLoaded(true);
            }
          } catch {
            /* Ignore a damaged or unavailable cache. */
          }
        }
        try {
          const source = await fetchPackageModsSource({ forceRefresh });
          if (!mountedRef.current) return;

          installSource(source);
          cacheModSource(source);
        } catch (error) {
          if (!mountedRef.current) return;
          if (pkgSourceVersionRef.current > 0) return;
          pkgSourceErrorRef.current =
            parseErrorCode(error) || "ERR_PKG_PACKAGE_QUERY_FAILED";
          pkgPackagesByNameRef.current = {};
          pkgPackageByIdentifierRef.current = {};
          selfVariantCandidatesRef.current = [];
        } finally {
          if (pkgSourceLoadRef.current === load) {
            pkgSourceLoadRef.current = null;
          }
        }

        const reloaded = pkgSourceVersionRef.current > 0;
        pkgSourceVersionRef.current += 1;
        setPackageSourceLoaded(true);
        bumpRevision();
        // On a reload, instances matched against the previous index are
        // re-synced (the first load is handled by the pkgSourceLoaded effect).
        if (reloaded) {
          for (const name of Array.from(snapshotsRef.current.keys())) {
            void ensureInstanceHydratedRef.current?.(name, {
              background: true,
              reason: "pkg-source-reloaded",
            });
          }
        }
      })();

      pkgSourceLoadRef.current = load;
      return load.promise;
    },
    [bumpRevision, installSource],
  );

  /** Whether the loaded package index is stale and due for an automatic reload. */
  const shouldReloadPackageSource = useCallback(
    () =>
      pkgSourceLoaded &&
      !pkgSourceLoadRef.current &&
      !isPackageIndexCacheFresh() &&
      Date.now() - pkgSourceAttemptAtRef.current >=
        PKG_SOURCE_RETRY_INTERVAL_MS,
    [pkgSourceLoaded],
  );

  useEffect(() => {
    if (!startupInteractive) return;
    void loadPackageSource(false);
  }, [startupInteractive, loadPackageSource]);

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
      if (shouldReloadPackageSource()) void loadPackageSource(false);
      const sourceOutdated =
        pkgSourceVersionRef.current > 0 &&
        syncedSourceVersionRef.current.get(normalizedName) !==
          pkgSourceVersionRef.current;
      if (
        !force &&
        !sourceOutdated &&
        existing &&
        existing.status === "ready" &&
        now - existing.updatedAt < INSTANCE_CACHE_TTL_MS &&
        (!pkgSourceLoaded ||
          existing.pkgSyncStatus === "ready" ||
          existing.pkgSyncStatus === "error")
      ) {
        return;
      }

      const pending = inFlightRef.current.get(normalizedName);
      if (pending) {
        if (!force) return pending;
        await pending;
        const followUp = inFlightRef.current.get(normalizedName);
        if (followUp) return followUp;
      }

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
          const enabledByFolder = new Map<string, boolean>();
          const latest = snapshotsRef.current.get(normalizedName);
          for (const mod of mods) {
            const folder = (mod.folder || mod.name || "").trim();
            if (!folder) continue;
            // Preserve toggles committed while the filesystem scan was in flight.
            const changed = latest?.enabledByFolder.get(folder);
            enabledByFolder.set(
              folder,
              changed !== undefined &&
                changed !== previous.enabledByFolder.get(folder)
                ? changed
                : !!mod.enabled,
            );
          }

          const preserveSyncedState = previous.pkgSyncStatus === "ready";
          const localSnapshot: InstanceModSnapshot = preserveSyncedState
            ? {
                ...previous,
                status: "ready",
                modsInfo: mods,
                enabledByFolder,
                pkgGroupItems: previous.pkgGroupItems.map((group) => ({
                  ...group,
                  allEnabled:
                    group.folders.length > 0 &&
                    group.folders.every((folder) =>
                      Boolean(enabledByFolder.get(folder)),
                    ),
                  anyEnabled: group.folders.some((folder) =>
                    Boolean(enabledByFolder.get(folder)),
                  ),
                })),
                error: "",
              }
            : buildFallbackSnapshot({
                base: previous,
                modsInfo: mods,
                enabledByFolder,
                pkgSyncStatus: "loading",
              });
          setSnapshot(normalizedName, localSnapshot);

          syncedVersion = pkgSourceVersionRef.current;
          syncedSourceVersionRef.current.set(normalizedName, syncedVersion);
          await syncInstancePackageState(normalizedName, localSnapshot);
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
          syncedVersion !== pkgSourceVersionRef.current
        ) {
          void ensureInstanceHydratedRef.current?.(normalizedName, {
            background: true,
            reason: "pkg-source-reloaded",
          });
        }
      })();

      inFlightRef.current.set(normalizedName, run);
      return run;
    },
    [
      pkgSourceLoaded,
      loadPackageSource,
      setSnapshot,
      shouldReloadPackageSource,
      syncInstancePackageState,
    ],
  );

  ensureInstanceHydratedRef.current = ensureInstanceHydrated;

  const refreshInstance = useCallback<
    ModIntelligenceContextValue["refreshInstance"]
  >(
    async (instanceName, _reason, opts) => {
      if (opts?.reloadSource) await loadPackageSource(true);
      await ensureInstanceHydrated(instanceName, {
        force: true,
        background: false,
      });
    },
    [ensureInstanceHydrated, loadPackageSource],
  );

  // Instances matched against the previous index re-sync once it reloads.
  const reloadPackageSource = useCallback<
    ModIntelligenceContextValue["reloadPackageSource"]
  >(
    async (opts) => {
      await loadPackageSource(opts?.forceRefresh === true);
    },
    [loadPackageSource],
  );

  // A launcher left open picks up new mod versions: coming back to it
  // reloads an index older than its TTL, which re-syncs the instances.
  useEffect(() => {
    if (!startupInteractive) return;
    const onActive = () => {
      if (document.visibilityState === "hidden") return;
      if (shouldReloadPackageSource()) void loadPackageSource(false);
    };
    window.addEventListener("focus", onActive);
    document.addEventListener("visibilitychange", onActive);
    return () => {
      window.removeEventListener("focus", onActive);
      document.removeEventListener("visibilitychange", onActive);
    };
  }, [loadPackageSource, shouldReloadPackageSource, startupInteractive]);

  const patchEnabledStates = useCallback<
    ModIntelligenceContextValue["patchEnabledStates"]
  >(
    (instanceName, updates) => {
      const normalizedName = String(instanceName || "").trim();
      if (!normalizedName) return;
      const entries = Object.entries(updates || {});
      if (entries.length === 0) return;

      const previous = snapshotsRef.current.get(normalizedName);
      if (!previous) return;

      const nextEnabled = new Map(previous.enabledByFolder);
      for (const [folder, enabled] of entries) {
        if (!folder) continue;
        nextEnabled.set(folder, Boolean(enabled));
      }

      const nextPkgGroupItems = previous.pkgGroupItems.map((group) => ({
        ...group,
        allEnabled:
          group.folders.length > 0 &&
          group.folders.every((folder) => Boolean(nextEnabled.get(folder))),
        anyEnabled: group.folders.some((folder) =>
          Boolean(nextEnabled.get(folder)),
        ),
      }));

      setSnapshot(normalizedName, {
        ...previous,
        enabledByFolder: nextEnabled,
        pkgGroupItems: nextPkgGroupItems,
      });
    },
    [setSnapshot],
  );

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
        pkgSyncStatus: "idle",
        pkgSyncError: "",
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
        const fromSnapshot =
          snapshot.pkgInstallStateByIdentifier.get(lookupKey);
        if (fromSnapshot) return fromSnapshot;
      }

      const cacheKey = `${normalizedName}::${lookupKey}`;
      const cached = packageStateCacheRef.current.get(cacheKey);
      if (cached && Date.now() - cached.at < PACKAGE_STATE_CACHE_TTL_MS) {
        return cached.state;
      }

      const state = await queryInstallState(normalizedName, rawIdentifier);
      packageStateCacheRef.current.set(cacheKey, { at: Date.now(), state });

      if (snapshot && snapshot === snapshotsRef.current.get(normalizedName)) {
        const nextInstallMap = new Map(snapshot.pkgInstallStateByIdentifier);
        nextInstallMap.set(lookupKey, state);
        setSnapshot(normalizedName, {
          ...snapshot,
          pkgInstallStateByIdentifier: nextInstallMap,
        });
      }

      return state;
    },
    [queryInstallState, setSnapshot],
  );

  useEffect(() => {
    if (!currentVersionName) return;
    void ensureInstanceHydrated(currentVersionName, { background: true });
  }, [currentVersionName, pkgSourceLoaded, ensureInstanceHydrated]);

  useEffect(() => {
    const off = Events.On("package_task_finished", (event: unknown) => {
      const maybeEnvelope = event as { data?: unknown };
      const payload =
        maybeEnvelope &&
        typeof maybeEnvelope === "object" &&
        "data" in maybeEnvelope
          ? (maybeEnvelope.data as any)
          : (event as any);
      if (!payload || typeof payload !== "object") return;

      // A background batch refreshes once after its final item, including
      // partial success and cancellation.
      if (String(payload.taskId || "").startsWith("pkg-session-")) return;
      const success = Boolean((payload as any).success);
      if (!success) return;

      const target = String((payload as any).target || "").trim();
      if (target) {
        void refreshInstance(target, "pkg-task-finished");
        return;
      }

      if (currentVersionName) {
        void refreshInstance(currentVersionName, "pkg-task-finished-current");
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
      pkgSourceLoaded,
      snapshotRevision,
      ensureInstanceHydrated,
      getInstanceSnapshot,
      ensurePackageInstallState,
      invalidateInstance,
      patchEnabledStates,
      refreshInstance,
      reloadPackageSource,
    }),
    [
      pkgSourceLoaded,
      snapshotRevision,
      ensureInstanceHydrated,
      getInstanceSnapshot,
      ensurePackageInstallState,
      invalidateInstance,
      patchEnabledStates,
      refreshInstance,
      reloadPackageSource,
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
