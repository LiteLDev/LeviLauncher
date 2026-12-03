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
import { GetPackageInstallStates } from "bindings/github.com/liteldev/LeviLauncher/internal/app/minecraft";
import {
  GetMods,
  IsModEnabled,
} from "bindings/github.com/liteldev/LeviLauncher/internal/app/modsservice";
import * as types from "bindings/github.com/liteldev/LeviLauncher/internal/types/models";
import {
  fetchPackagesIndex,
  fetchPackageSelfVariantRelations,
  type PackageBasicInfo,
} from "@/utils/content";
import { useCurrentVersion } from "@/utils/CurrentVersionContext";
import {
  buildListItems,
  buildModPackageStateByFolder,
  buildSelfVariantCandidates,
  collectCandidatePackageIdentifiers,
  filterVisibleMods,
  parsePackageInstallState,
  type CandidatePackageIdentifier,
  type PackageInstallState,
  type PackageGroupItem,
  type ModPackageState,
  type ModListItem,
  normalizeIdentifierLookupKey,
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
  refreshInstance: (instanceName: string, reason?: string) => Promise<void>;
};

const ModIntelligenceContext = createContext<
  ModIntelligenceContextValue | undefined
>(undefined);

const INSTANCE_CACHE_TTL_MS = 30_000;
const PACKAGE_STATE_CACHE_TTL_MS = 30_000;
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

  const pkgPackagesByNameRef = useRef<Record<string, PackageBasicInfo[]>>(
    {},
  );
  const pkgPackageByIdentifierRef = useRef<Record<string, PackageBasicInfo>>(
    {},
  );
  const selfVariantCandidatesRef = useRef<
    ReturnType<typeof buildSelfVariantCandidates>
  >([]);
  const pkgSourceErrorRef = useRef("");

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
        const errorCode =
          parseErrorCode(error) || "ERR_PKG_QUERY_FAILED";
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

  const syncInstancePackageState = useCallback(
    async (instanceName: string, baseSnapshot: InstanceModSnapshot) => {
      const normalizedName = String(instanceName || "").trim();
      if (!normalizedName) return;

      const currentBaseSnapshot =
        snapshotsRef.current.get(normalizedName) || baseSnapshot;

      if (!pkgSourceLoaded) {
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
            enabledByFolder: currentSnapshot.enabledByFolder,
            pkgSyncStatus: "error",
            pkgSyncError: pkgSourceErrorRef.current,
          }),
          llState,
        });
        return;
      }

      const modPackageStateByFolder = buildModPackageStateByFolder({
        modsInfo: currentSnapshot.modsInfo,
        pkgSourceLoaded: true,
        selfVariantCandidates: selfVariantCandidatesRef.current,
        pkgPackagesByName: pkgPackagesByNameRef.current,
        pkgPackageByIdentifier: pkgPackageByIdentifierRef.current,
      });

      const candidateIdentifiers =
        collectCandidatePackageIdentifiers(modPackageStateByFolder);
      const llCandidate: CandidatePackageIdentifier = {
        identifier: LEVILAMINA_IDENTIFIER,
        identifierKey: LEVILAMINA_IDENTIFIER,
      };
      const allInstallStates = await queryInstallStates(normalizedName, [
        llCandidate,
        ...candidateIdentifiers,
      ]);
      const llState =
        allInstallStates.get(
          normalizeIdentifierLookupKey(LEVILAMINA_IDENTIFIER),
        ) || emptyInstallState();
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
            : Array.from(pkgInstallStateByIdentifier.values()).find(
                (state) => Boolean(state.error),
              )?.error) || "ERR_PKG_QUERY_FAILED";

        setSnapshot(normalizedName, {
          ...buildFallbackSnapshot({
            base: currentSnapshot,
            modsInfo: currentSnapshot.modsInfo,
            enabledByFolder: currentSnapshot.enabledByFolder,
            pkgSyncStatus: "error",
            pkgSyncError: String(firstError || "").trim(),
          }),
          llState,
        });
        return;
      }

      const { pkgGroupItems, normalItems } = buildListItems({
        modsInfo: currentSnapshot.modsInfo,
        modPackageStateByFolder,
        pkgInstallStateByIdentifier,
        enabledByFolder: currentSnapshot.enabledByFolder,
        sortDirection: "asc",
      });

      setSnapshot(normalizedName, {
        ...currentSnapshot,
        status: "ready",
        pkgSyncStatus: "ready",
        pkgSyncError: "",
        modPackageStateByFolder,
        pkgGroupItems,
        normalItems,
        pkgInstallStateByIdentifier,
        llState,
        updatedAt: Date.now(),
        error: "",
      });
    },
    [pkgSourceLoaded, queryInstallState, queryInstallStates, setSnapshot],
  );

  useEffect(() => {
    if (!startupInteractive) return;
    let cancelled = false;

    const loadPackageSource = async () => {
      pkgSourceErrorRef.current = "";
      try {
        const [packages, relations] = await Promise.all([
          fetchPackagesIndex(),
          fetchPackageSelfVariantRelations(),
        ]);
        if (cancelled) return;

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
          if (
            identifierLookupKey &&
            !groupedByIdentifier[identifierLookupKey]
          ) {
            groupedByIdentifier[identifierLookupKey] = pkg;
          }
        }

        pkgPackagesByNameRef.current = groupedByName;
        pkgPackageByIdentifierRef.current = groupedByIdentifier;
        selfVariantCandidatesRef.current = buildSelfVariantCandidates(
          Array.isArray(relations) ? relations : [],
        );
      } catch (error) {
        if (cancelled) return;
        pkgSourceErrorRef.current =
          parseErrorCode(error) || "ERR_PKG_QUERY_FAILED";
        pkgPackagesByNameRef.current = {};
        pkgPackageByIdentifierRef.current = {};
        selfVariantCandidatesRef.current = [];
      } finally {
        if (!cancelled) setPackageSourceLoaded(true);
      }
    };

    void loadPackageSource();
    return () => {
      cancelled = true;
    };
  }, [startupInteractive]);

  const ensureInstanceHydrated = useCallback<
    ModIntelligenceContextValue["ensureInstanceHydrated"]
  >(
    async (instanceName, opts) => {
      const normalizedName = String(instanceName || "").trim();
      if (!normalizedName) return;

      const force = opts?.force === true;
      const now = Date.now();
      const existing = snapshotsRef.current.get(normalizedName);
      if (
        !force &&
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
      if (pending) return pending;

      const run = (async () => {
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
            pkgSyncStatus: "loading",
          });
          setSnapshot(normalizedName, localSnapshot);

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
      })();

      inFlightRef.current.set(normalizedName, run);
      return run;
    },
    [pkgSourceLoaded, setSnapshot, syncInstancePackageState],
  );

  const refreshInstance = useCallback<
    ModIntelligenceContextValue["refreshInstance"]
  >(
    async (instanceName) => {
      await ensureInstanceHydrated(instanceName, {
        force: true,
        background: false,
      });
    },
    [ensureInstanceHydrated],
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
        const fromSnapshot = snapshot.pkgInstallStateByIdentifier.get(lookupKey);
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
      refreshInstance,
    }),
    [
      pkgSourceLoaded,
      snapshotRevision,
      ensureInstanceHydrated,
      getInstanceSnapshot,
      ensurePackageInstallState,
      invalidateInstance,
      refreshInstance,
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
