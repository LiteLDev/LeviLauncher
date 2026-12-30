import { useModUpdatePreferences } from "@/utils/modUpdatePreferences";
import { useOpenedContentImport } from "@/hooks/useOpenedContentFiles";
import { openDirectory, openModsDirectory } from "@/utils/explorer";
import { toast, useOverlayState } from "@heroui/react";
import React, { useEffect, useMemo, useRef, useState } from "react";

import { useNavigate, useBlocker } from "react-router-dom";
import { Events } from "@wailsio/runtime";
import {
  InstallPackage,
  UpdatePackageTask,
  ListDir,
  UninstallPackage,
} from "bindings/github.com/liteldev/LeviLauncher/internal/app/minecraft";
import {
  GetVersionMeta,
  GetVersionsDir,
} from "bindings/github.com/liteldev/LeviLauncher/internal/app/versionservice";
import {
  DeleteMod,
  EnableMod,
  DisableMod,
  UpdateModManifest,
} from "bindings/github.com/liteldev/LeviLauncher/internal/app/modsservice";
import * as types from "bindings/github.com/liteldev/LeviLauncher/internal/types/models";
import {
  buildDefaultModPackageState,
  isLeviLaminaMod,
  normalizeIdentifierLookupKey,
  resolveModFolder,
  type PackageGroupItem,
  type PackageInstallState,
  type ModPackageState,
  type ModListItem,
} from "@/utils/modIntelligenceResolver";
import { readCurrentVersionName } from "@/utils/currentVersion";
import { useCurrentVersion } from "@/utils/CurrentVersionContext";
import { useModIntelligence } from "@/utils/ModIntelligenceContext";
import { usePackageTaskConsole } from "@/utils/PackageTaskConsoleContext";
import { useResourceImport } from "@/hooks/useResourceImport";
import { isExcludedFromUpdateAll } from "@/hooks/usePackageUpdates";
import { useResourcePackages } from "@/utils/resourcePackages";
import { ROUTES, routeTo } from "@/constants/routes";
import { normalizeDroppedFiles } from "@/utils/fs";
import { explainErrorDetail, splitErrorResult } from "@/utils/errorDetail";

const ERR_LL_MANAGED_IN_VERSION_SETTINGS = "ERR_LL_MANAGED_IN_VERSION_SETTINGS";
const ERR_NO_UPDATE_SOURCE = "ERR_NO_UPDATE_SOURCE";
const ERR_ALREADY_LATEST = "ERR_ALREADY_LATEST";
const ERR_PKG_REQUIRED_BY_DEPENDENTS =
  "ERR_PKG_REQUIRED_BY_DEPENDENTS";
const ERR_PKG_DEMOTED_TO_DEPENDENCY =
  "ERR_PKG_DEMOTED_TO_DEPENDENCY";
type TFunc = (key: string, opts?: Record<string, unknown>) => string;
export type TabKey = "all" | "normal" | "packages";
export type VisibleItem = ModListItem | PackageGroupItem;

type TaskLogLevel = "info" | "success" | "warning" | "error";
type TaskLogger = (level: TaskLogLevel, message: string) => void;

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

const resolveErrorText = (t: TFunc, value: unknown): string => {
  const code = parseErrorCode(value);
  if (!code) return t("common.error");

  const direct = t(code);
  if (direct !== code) {
    return direct;
  }

  const byErrorKey = t(`errors.${code}`);
  if (byErrorKey !== `errors.${code}`) {
    return byErrorKey;
  }

  return code;
};

export const useModsPage = (
  t: TFunc,
  scrollRef: React.RefObject<HTMLDivElement | null>,
) => {
  const navigate = useNavigate();
  const { runWithPackageTask, isItemBusy, tasks } = usePackageTaskConsole();
  const { refresh: refreshResourcePackages } = useResourcePackages();
  const { currentVersionName } = useCurrentVersion();
  const {
    ensureInstanceHydrated,
    getInstanceSnapshot,
    ensurePackageInstallState,
    patchEnabledStates,
    refreshInstance,
    snapshotRevision,
  } = useModIntelligence();

  const [modsInfo, setModsInfo] = useState<Array<types.ModInfo>>([]);
  const [query, setQuery] = useState("");
  const [loading, setLoading] = useState(false);
  const [errorMsg, setErrorMsg] = useState("");
  const [errorFile, setErrorFile] = useState("");
  const [resultSuccess, setResultSuccess] = useState<string[]>([]);
  const [resultFailed, setResultFailed] = useState<
    Array<{ name: string; err: string }>
  >([]);
  const [activeMod, setActiveMod] = useState<types.ModInfo | null>(null);
  const [editMod, setEditMod] = useState<types.ModInfo | null>(null);
  const [editName, setEditName] = useState("");
  const [editVersion, setEditVersion] = useState("");
  const [editType, setEditType] = useState("");
  const [editEntry, setEditEntry] = useState("");
  const [editAuthor, setEditAuthor] = useState("");
  const [editSaving, setEditSaving] = useState(false);
  const [activePackageIdentifier, setActivePackageIdentifier] = useState("");
  const [deleting, setDeleting] = useState<boolean>(false);
  const [batchUpdating, setBatchUpdating] = useState<boolean>(false);
  const [batchUninstalling, setBatchUninstalling] = useState<boolean>(false);
  const [demotedWarningNames, setDemotedWarningNames] = useState<string[]>([]);
  const [actionConfirmTitle, setActionConfirmTitle] = useState("");
  const [actionConfirmBody, setActionConfirmBody] = useState("");
  const [actionConfirming, setActionConfirming] = useState<boolean>(false);
  const [enabledByFolder, setEnabledByFolder] = useState<Map<string, boolean>>(
    new Map(),
  );
  const [onlyEnabled, setOnlyEnabled] = useState<boolean>(false);
  const [onlyUpdatable, setOnlyUpdatable] = useState<boolean>(false);
  const [selectedKeys, setSelectedKeys] = useState<Set<string>>(new Set());
  const [sortConfig, setSortConfig] = useState<{
    key: string;
    direction: "asc" | "desc";
  }>({ key: "name", direction: "asc" });
  const [tabKey, setTabKey] = useState<TabKey>("all");
  const [gameVersion, setGameVersion] = useState("");
  const [pkgInstallStateByIdentifier, setPackageInstallStateByIdentifier] =
    useState<Map<string, PackageInstallState>>(new Map());

  const actionConfirmRunnerRef = useRef<(() => Promise<void>) | null>(null);
  const lastScrollTopRef = useRef<number>(0);
  const restorePendingRef = useRef<boolean>(false);

  const {
    isOpen: delOpen,
    open: delOnOpen,
    setOpen: delOnOpenChange,
    close: delOnClose,
  } = useOverlayState();
  const {
    isOpen: delCfmOpen,
    open: delCfmOnOpen,
    setOpen: delCfmOnOpenChange,
    close: delCfmOnClose,
  } = useOverlayState();
  const {
    isOpen: infoOpen,
    open: infoOnOpen,
    setOpen: infoOnOpenChange,
    close: infoOnClose,
  } = useOverlayState();
  const {
    isOpen: editOpen,
    open: editOnOpen,
    close: editOnClose,
  } = useOverlayState();
  const {
    isOpen: batchUpdateOpen,
    open: batchUpdateOnOpen,
    setOpen: batchUpdateOnOpenChange,
    close: batchUpdateOnClose,
  } = useOverlayState();
  const {
    isOpen: batchUninstallOpen,
    open: batchUninstallOnOpen,
    setOpen: batchUninstallOnOpenChange,
    close: batchUninstallOnClose,
  } = useOverlayState();
  const {
    isOpen: demotedWarningOpen,
    open: demotedWarningOnOpen,
    close: demotedWarningOnClose,
  } = useOverlayState();
  const {
    isOpen: actionConfirmOpen,
    open: actionConfirmOnOpen,
    close: actionConfirmOnClose,
  } = useOverlayState();


  // Updates and promotions name the package without a variant ("<id>", not
  // "<id>#" or "<id>#<variant>"): the backend changes the installed package
  // in place whatever its variant, and only for a package that is not
  // installed picks the variant itself (the catalogue's rule A2: "client",
  // then the default "", then the others by name, among those with a
  // client entry for this platform).
  const resolvePackageIdentifierForRequest = (
    identifier: string,
    identifierKey?: string,
  ): string => {
    return String(identifier || identifierKey || "").trim();
  };

  const activeVersionName = useMemo(
    () => currentVersionName || readCurrentVersionName(),
    [currentVersionName],
  );
  const {isIgnored, toggleIgnored} = useModUpdatePreferences(activeVersionName);
  const updateTask = tasks.find((task) => task.status === "running" && task.action === "update" && task.target === activeVersionName);
  const currentSnapshot = useMemo(
    () => (activeVersionName ? getInstanceSnapshot(activeVersionName) : null),
    [activeVersionName, getInstanceSnapshot, snapshotRevision],
  );
  const pkgSyncStatus = currentSnapshot?.pkgSyncStatus || "idle";
  const pkgSyncError = String(currentSnapshot?.pkgSyncError || "").trim();
  const pkgSourceLoaded = pkgSyncStatus !== "idle";

  useEffect(() => {
    if (!activeVersionName) {
      setModsInfo([]);
      setEnabledByFolder(new Map());
      setPackageInstallStateByIdentifier(new Map());
      return;
    }
    void ensureInstanceHydrated(activeVersionName, {
      background: true,
      reason: "mods-page-enter",
    });
  }, [activeVersionName, ensureInstanceHydrated]);

  useEffect(() => {
    if (!activeVersionName) return;
    if (!currentSnapshot) {
      setModsInfo([]);
      setEnabledByFolder(new Map());
      setPackageInstallStateByIdentifier(new Map());
      return;
    }

    setModsInfo(
      Array.isArray(currentSnapshot.modsInfo) ? currentSnapshot.modsInfo : [],
    );
    setEnabledByFolder(
      currentSnapshot.enabledByFolder instanceof Map
        ? new Map(currentSnapshot.enabledByFolder)
        : new Map(),
    );
    setPackageInstallStateByIdentifier(
      currentSnapshot.pkgInstallStateByIdentifier instanceof Map
        ? new Map(currentSnapshot.pkgInstallStateByIdentifier)
        : new Map(),
    );
  }, [activeVersionName, currentSnapshot]);

  useEffect(() => {
    const fetchVersion = async () => {
      if (!activeVersionName) return;
      try {
        const meta = await GetVersionMeta(activeVersionName);
        if (meta && meta.gameVersion) {
          setGameVersion(meta.gameVersion);
        } else {
          setGameVersion(activeVersionName);
        }
      } catch {
        setGameVersion(activeVersionName);
      }
    };
    void fetchVersion();
  }, [activeVersionName]);

  const modPackageStateByFolder = useMemo(
    () =>
      currentSnapshot?.modPackageStateByFolder instanceof Map
        ? new Map(currentSnapshot.modPackageStateByFolder)
        : new Map<string, ModPackageState>(),
    [currentSnapshot],
  );

  const basePackageGroupItems = useMemo(
    () =>
      Array.isArray(currentSnapshot?.pkgGroupItems)
        ? currentSnapshot.pkgGroupItems
        : [],
    [currentSnapshot],
  );

  const baseNormalItems = useMemo(
    () =>
      Array.isArray(currentSnapshot?.normalItems)
        ? currentSnapshot.normalItems
        : [],
    [currentSnapshot],
  );

  const modsByFolder = useMemo(() => {
    const map = new Map<string, types.ModInfo>();
    for (const mod of modsInfo) {
      const folder = resolveModFolder(mod);
      if (!folder) continue;
      map.set(folder, mod);
    }
    return map;
  }, [modsInfo]);

  const allPackageGroupItems = useMemo(() => {
    return basePackageGroupItems.map((group) => {
      const installState = pkgInstallStateByIdentifier.get(
        normalizeIdentifierLookupKey(group.identifierKey),
      );
      const uniqueModVersions = Array.from(
        new Set(
          group.mods
            .map((mod) => String(mod.version || "").trim())
            .filter(Boolean),
        ),
      );
      const installedVersion =
        String(installState?.installedVersion || "").trim() ||
        (uniqueModVersions.length === 1
          ? uniqueModVersions[0]
          : group.installedVersion);
      const explicitInstalled = installState
        ? Boolean(installState.explicitInstalled)
        : group.explicitInstalled;

      if (!installState) return group;
      return {
        ...group,
        installedVersion,
        explicitInstalled,
      };
    });
  }, [
    basePackageGroupItems,
    pkgInstallStateByIdentifier,
  ]);

  const pkgGroupByIdentifier = useMemo(() => {
    const map = new Map<string, PackageGroupItem>();
    for (const group of allPackageGroupItems) {
      map.set(group.identifierKey, group);
    }
    return map;
  }, [allPackageGroupItems]);

  const pkgManagedFolderSet = useMemo(() => {
    const set = new Set<string>();
    for (const group of allPackageGroupItems) {
      for (const folder of group.folders) {
        set.add(folder);
      }
    }
    return set;
  }, [allPackageGroupItems]);

  const normalMods = useMemo(() => {
    return baseNormalItems.map((item) => item.mod);
  }, [baseNormalItems]);

  const filteredNormalMods = useMemo(() => {
    let list = normalMods;
    if (onlyEnabled) {
      list = list.filter((mod) => {
        const folder = resolveModFolder(mod);
        return folder ? Boolean(enabledByFolder.get(folder)) : false;
      });
    }

    const q = query.trim().toLowerCase();
    if (!q) return list;

    return list.filter(
      (mod) =>
        `${mod.name}`.toLowerCase().includes(q) ||
        `${mod.version}`.toLowerCase().includes(q),
    );
  }, [normalMods, onlyEnabled, enabledByFolder, query]);

  const sortedNormalMods = useMemo(() => {
    const items = [...filteredNormalMods];
    if (sortConfig.key === "name") {
      items.sort((a, b) => {
        const nameA = String(a.name || "").toLowerCase();
        const nameB = String(b.name || "").toLowerCase();
        if (nameA < nameB) return sortConfig.direction === "asc" ? -1 : 1;
        if (nameA > nameB) return sortConfig.direction === "asc" ? 1 : -1;
        return 0;
      });
    }
    return items;
  }, [filteredNormalMods, sortConfig]);

  const baseNormalItemsByFolder = useMemo(() => {
    const map = new Map<string, ModListItem>();
    for (const item of baseNormalItems) {
      map.set(item.folder, item);
    }
    return map;
  }, [baseNormalItems]);

  const normalItems = useMemo<ModListItem[]>(() => {
    return sortedNormalMods.map((mod) => {
      const folder = resolveModFolder(mod);
      const baseItem = baseNormalItemsByFolder.get(folder);
      const rawPkgState =
        baseItem?.pkgState ||
        (folder && modPackageStateByFolder.get(folder)) ||
        buildDefaultModPackageState();
      const item: ModListItem = {
        kind: "mod",
        key: baseItem?.key || `mod:${folder}`,
        folder,
        mod,
        pkgState: rawPkgState,
      };
      return item;
    });
  }, [
    baseNormalItemsByFolder,
    modPackageStateByFolder,
    sortedNormalMods,
  ]);

  const filteredPackageItems = useMemo(() => {
    let list = allPackageGroupItems;
    if (onlyEnabled) {
      list = list.filter((item) => item.anyEnabled);
    }

    const q = query.trim().toLowerCase();
    if (!q) return list;

    return list.filter((item) => {
      const haystacks = [
        item.packageName,
        item.identifier,
        item.childLabels.join(" "),
      ];
      return haystacks.some((text) =>
        String(text || "")
          .toLowerCase()
          .includes(q),
      );
    });
  }, [allPackageGroupItems, onlyEnabled, query]);

  const pkgGroupItems = useMemo(() => {
    const items = [...filteredPackageItems];
    items.sort((a, b) => {
      const nameA = String(a.packageName || "").toLowerCase();
      const nameB = String(b.packageName || "").toLowerCase();
      if (nameA < nameB) return sortConfig.direction === "asc" ? -1 : 1;
      if (nameA > nameB) return sortConfig.direction === "asc" ? 1 : -1;
      return 0;
    });
    return items;
  }, [filteredPackageItems, sortConfig.direction]);

  const eligible = React.useCallback((item: VisibleItem) => {
    const state = item.pkgState;
    return state.sourceType === "unique" && state.canUpdate && !isIgnored(state) &&
      !isExcludedFromUpdateAll(state.identifier) && !isExcludedFromUpdateAll(state.identifierKey) &&
      !isExcludedFromUpdateAll(item.kind === "mod" ? item.mod.name : item.packageName);
  }, [isIgnored]);

  const visibleItems = useMemo<VisibleItem[]>(() => {
    const base =
      tabKey === "normal"
        ? normalItems
        : tabKey === "packages"
          ? pkgGroupItems
          : [...normalItems, ...pkgGroupItems];
    if (!onlyUpdatable) return base;
    return base.filter(eligible);
  }, [pkgGroupItems, normalItems, tabKey, onlyUpdatable, eligible]);

  const allUpdatableItems = useMemo<VisibleItem[]>(() => {
    const unique = new Map<string, VisibleItem>();
    for (const item of [...baseNormalItems, ...allPackageGroupItems]) {
      if (!eligible(item)) continue;
      const id = normalizeIdentifierLookupKey(item.pkgState.identifierKey || item.pkgState.identifier);
      if (id) unique.set(id, item);
    }
    return [...unique.values()];
  }, [baseNormalItems, allPackageGroupItems, eligible]);

  const allUpdatableCount = allUpdatableItems.length;

  useEffect(() => { if (!allUpdatableCount) setOnlyUpdatable(false); }, [allUpdatableCount]);

  const itemKey = (item: VisibleItem) =>
      item.kind === "mod"
        ? item.pkgState.identifierKey || item.pkgState.identifier || item.key
        : item.identifierKey || item.identifier || item.key;
  const isItemUpdating = (item: VisibleItem) => isItemBusy(activeVersionName, itemKey(item));
  // Queued mods are locked too, but only the current download gets a spinner.
  const isCurrentUpdate = (item: VisibleItem) => {
    const key = normalizeIdentifierLookupKey(itemKey(item));
    return tasks.some((task) => task.status === "running" && task.action === "update" &&
      task.target === activeVersionName && task.itemKeys[task.outer?.completed ?? 0] === key);
  };

  const listHydrating =
    Boolean(activeVersionName) &&
    (!currentSnapshot || currentSnapshot.status === "loading");

  const pkgInfoPending =
    Boolean(activeVersionName) &&
    currentSnapshot?.status === "ready" &&
    pkgSyncStatus === "loading";

  const pkgInfoWarning = pkgSyncStatus === "error" ? pkgSyncError : "";

  const visibleItemMap = useMemo(() => {
    const map = new Map<string, VisibleItem>();
    for (const item of visibleItems) {
      map.set(item.key, item);
    }
    return map;
  }, [visibleItems]);

  const selectedItems = useMemo(
    () =>
      Array.from(selectedKeys)
        .map((key) => visibleItemMap.get(key))
        .filter((item): item is VisibleItem => Boolean(item)),
    [selectedKeys, visibleItemMap],
  );

  const selectedMods = useMemo(
    () =>
      selectedItems
        .filter((item): item is ModListItem => item.kind === "mod")
        .map((item) => item.mod),
    [selectedItems],
  );

  const selectedUpdatableCount = useMemo(
    () => selectedItems.filter(eligible).length,
    [selectedItems, eligible],
  );

  const activePackageGroup = useMemo(() => {
    if (!activePackageIdentifier) return null;
    return pkgGroupByIdentifier.get(activePackageIdentifier) || null;
  }, [activePackageIdentifier, pkgGroupByIdentifier]);

  const activePackageInstallState = useMemo(() => {
    if (!activePackageGroup) return null;
    return (
      pkgInstallStateByIdentifier.get(
        normalizeIdentifierLookupKey(activePackageGroup.identifierKey),
      ) || null
    );
  }, [activePackageGroup, pkgInstallStateByIdentifier]);

  const activeDeleteBlocked = useMemo(() => {
    if (!activePackageGroup || !activePackageInstallState) return false;
    return (
      Boolean(activePackageInstallState.installed) &&
      !Boolean(activePackageInstallState.explicitInstalled)
    );
  }, [activePackageGroup, activePackageInstallState]);

  const activeDeleteWarning = useMemo(() => {
    if (!activeDeleteBlocked) return "";
    return resolveErrorText(t, ERR_PKG_REQUIRED_BY_DEPENDENTS);
  }, [activeDeleteBlocked, t]);

  useEffect(() => {
    setSelectedKeys(new Set());
  }, [tabKey]);

  useEffect(() => {
    setSelectedKeys((prev) => {
      const next = new Set<string>();
      for (const key of prev) {
        if (visibleItemMap.has(key)) next.add(key);
      }
      return next;
    });
  }, [visibleItemMap]);

  const refreshEnabledStates = async (name: string) => {
    const normalized = String(name || "").trim();
    if (!normalized) return;
    await refreshInstance(normalized, "mods-refresh-enabled");
  };

  const refreshModsAndStates = async (name: string) => {
    const normalized = String(name || "").trim();
    if (!normalized) return;
    await refreshInstance(normalized, "mods-refresh-mods-and-states");
  };

  const refreshAll = async () => {
    setLoading(true);
    const name = activeVersionName;
    if (name) {
      try {
        await refreshInstance(name, "mods-refresh-all", { reloadSource: true });
      } catch {}
    }
    setLoading(false);
  };

  const setPackageInstallStateCache = (
    identifierKey: string,
    state: PackageInstallState,
  ) => {
    const lookupKey = normalizeIdentifierLookupKey(identifierKey);
    if (!lookupKey) return;
    setPackageInstallStateByIdentifier((prev) => {
      const next = new Map(prev);
      next.set(lookupKey, state);
      return next;
    });
  };

  const queryPackageGroupInstallState = async (
    group: PackageGroupItem,
  ): Promise<PackageInstallState> => {
    const name = activeVersionName;
    if (!name) {
      return {
        installed: false,
        explicitInstalled: false,
        installedVersion: "",
        error: "ERR_INVALID_NAME",
      };
    }

    try {
      const state = await ensurePackageInstallState(
        name,
        group.identifierKey || group.identifier,
      );
      setPackageInstallStateCache(group.identifierKey, state);
      return state;
    } catch (error) {
      return {
        installed: false,
        explicitInstalled: false,
        installedVersion: "",
        error: parseErrorCode(error) || "ERR_PKG_QUERY_FAILED",
      };
    }
  };

  const resolvePromoteInstallVersion = (group: PackageGroupItem): string => {
    const installState = pkgInstallStateByIdentifier.get(
      normalizeIdentifierLookupKey(group.identifierKey),
    );
    const installedVersion = String(
      installState?.installedVersion || "",
    ).trim();
    if (installedVersion) return installedVersion;
    return String(group.installedVersion || "").trim();
  };

  const isPackageGroupPromotable = (group: PackageGroupItem): boolean => {
    const installState = pkgInstallStateByIdentifier.get(
      normalizeIdentifierLookupKey(group.identifierKey),
    );
    if (!installState) {
      return Boolean(group.installedVersion) && !group.explicitInstalled;
    }
    return Boolean(installState.installed) && !installState.explicitInstalled;
  };

  const showActionToast = (
    type: "success" | "error",
    actionLabel: string,
    name: string,
    err?: unknown,
  ) => {
    if (type === "success") {
      toast(t("common.success"), {
        variant: "success",
        description: `${actionLabel}: ${name}`,
        timeout: 2000,
      });
      return;
    }

    // The backend appends the technical detail after the code; explain the
    // likeliest cause in words so the toast says why, not only that it failed.
    const { detail } = splitErrorResult(err);
    const cause = explainErrorDetail(detail)[0];
    const message = `${actionLabel}: ${resolveErrorText(t, err)}`;
    toast(t("common.error"), {
      variant: "danger",
      description: cause ? `${message}
${t(`errors.explain.${cause}`)}` : message,
      timeout: cause ? 8000 : 2000,
    });
  };

  const showActionResult = (
    success: string[],
    failed: Array<{ name: string; err: string }>,
  ) => {
    setResultSuccess(success);
    setResultFailed(failed);
    if (success.length > 0 || failed.length > 0) {
      delOnOpen();
    }
  };

  const populateEditForm = (mod: types.ModInfo) => {
    setEditName(String(mod.name || ""));
    setEditVersion(String(mod.version || ""));
    setEditType(String(mod.type || ""));
    setEditEntry(String(mod.entry || ""));
    setEditAuthor(String((mod as any).author || ""));
  };

  const openEditForMod = (mod: types.ModInfo) => {
    setActivePackageIdentifier("");
    setEditMod(mod);
    populateEditForm(mod);
    editOnOpen();
  };

  const resetEditForm = () => {
    setEditMod(null);
    setEditName("");
    setEditVersion("");
    setEditType("");
    setEditEntry("");
    setEditAuthor("");
  };

  const closeEditModal = () => {
    if (editSaving) return;
    editOnClose();
    resetEditForm();
  };

  const editOnOpenChange = (nextOpen: boolean) => {
    if (nextOpen) {
      editOnOpen();
      return;
    }
    closeEditModal();
  };

  const editFormValid = editName.trim().length > 0 && !editSaving;

  const handleSaveModEdit = async () => {
    const name = activeVersionName;
    const mod = editMod;
    const folder = mod ? resolveModFolder(mod) : "";
    const nextName = editName.trim();

    if (!name || !mod || !folder || !nextName) {
      toast(t("common.error"), {
        variant: "danger",
        description: t("mods.err_invalid_name"),
        timeout: 2000,
      });
      return;
    }

    const nextMod = {
      ...mod,
      name: nextName,
      version: editVersion.trim(),
      type: editType.trim(),
      entry: editEntry.trim(),
      author: editAuthor.trim(),
      folder,
    } as types.ModInfo;

    const pos = scrollRef.current?.scrollTop || 0;
    lastScrollTopRef.current = pos;
    restorePendingRef.current = true;
    setEditSaving(true);

    try {
      const err = await UpdateModManifest(
        name,
        folder,
        nextMod.name,
        nextMod.version,
        nextMod.type,
        nextMod.entry,
        String((nextMod as any).author || ""),
      );

      if (err) {
        showActionToast("error", t("common.save"), mod.name, err);
        return;
      }

      setModsInfo((prev) =>
        prev.map((item) =>
          resolveModFolder(item) === folder ? nextMod : item,
        ),
      );
      setActiveMod((current) =>
        current && resolveModFolder(current) === folder ? nextMod : current,
      );
      setEditMod(nextMod);
      await refreshInstance(name, "mods-edit");
      showActionToast("success", t("common.save"), nextMod.name);
      editOnClose();
      resetEditForm();
    } catch (error) {
      showActionToast(
        "error",
        t("common.save"),
        mod.name,
        parseErrorCode(error) || "ERR_WRITE_FILE",
      );
    } finally {
      setEditSaving(false);
    }
  };

  const openDemotedWarning = (names: string[]) => {
    const uniqueNames = Array.from(
      new Set(names.map((item) => String(item || "").trim()).filter(Boolean)),
    );
    if (uniqueNames.length === 0) return;
    setDemotedWarningNames(uniqueNames);
    demotedWarningOnOpen();
  };

  const closeDemotedWarning = () => {
    setDemotedWarningNames([]);
    demotedWarningOnClose();
  };

  const demotedWarningOnOpenChange = (nextOpen: boolean) => {
    if (nextOpen) {
      demotedWarningOnOpen();
      return;
    }
    closeDemotedWarning();
  };

  const importer = useResourceImport(t, {
    currentInstance: () => activeVersionName,
  });
  const doImportRef = useRef(importer.importFromPaths);
  doImportRef.current = importer.importFromPaths;
  const hasOpenedImport = useOpenedContentImport(importer.importFromPaths);
  useBlocker(() => importer.importing);

  useEffect(() => {
    if (!activeVersionName && !hasOpenedImport) {
      navigate(ROUTES.instances, { replace: true });
    }
  }, [activeVersionName, hasOpenedImport, navigate]);

  useEffect(() => {
    return Events.On("files-dropped", (event) => {
      const data = (event.data as { files: string[] }) || {};
      const files = normalizeDroppedFiles(data.files);
      if (files.length > 0) {
        void doImportRef.current(files);
      }
    });
  }, []);

  useEffect(() => {
    if (!restorePendingRef.current) return;
    requestAnimationFrame(() => {
      try {
        if (scrollRef.current)
          scrollRef.current.scrollTop = lastScrollTopRef.current;
      } catch {}
    });
    restorePendingRef.current = false;
  }, [modsInfo, scrollRef]);

  const filtered = filteredNormalMods;
  const sortedItems = sortedNormalMods;

  const handleSort = (key: string) => {
    let direction: "asc" | "desc" = "asc";
    if (sortConfig.key === key && sortConfig.direction === "asc") {
      direction = "desc";
    }
    setSortConfig({ key, direction });
  };

  const onSelectionChange = (itemKey: string) => {
    setSelectedKeys((prev) => {
      const next = new Set(prev);
      if (next.has(itemKey)) next.delete(itemKey);
      else next.add(itemKey);
      return next;
    });
  };

  const onSelectAll = (checked: boolean) => {
    if (checked) {
      setSelectedKeys(new Set(visibleItems.map((item) => item.key)));
      return;
    }
    setSelectedKeys(new Set());
  };

  // Whether uninstallModWithFallback runs a package task for this mod (the other
  // mods are deleted directly, with nothing for a progress bar to measure).
  const uninstallRunsPackageTask = (mod: types.ModInfo): boolean => {
    if (isLeviLaminaMod(mod)) return false;
    const folder = resolveModFolder(mod);
    if (!folder || !pkgManagedFolderSet.has(folder)) return false;
    const state = modPackageStateByFolder.get(folder);
    return state?.sourceType === "unique" && !!state.identifier;
  };

  const uninstallModWithFallback = async (
    mod: types.ModInfo,
    onLog?: TaskLogger,
  ): Promise<string> => {
    const name = activeVersionName;
    if (!name) return "ERR_INVALID_NAME";

    if (isLeviLaminaMod(mod)) {
      return ERR_LL_MANAGED_IN_VERSION_SETTINGS;
    }

    const folder = resolveModFolder(mod);
    if (!folder) return "ERR_INVALID_PACKAGE";

    const state = modPackageStateByFolder.get(folder);
    const isPackageManagedMod = pkgManagedFolderSet.has(folder);
    if (isPackageManagedMod && state?.sourceType === "unique" && state.identifier) {
      const requestIdentifier = resolvePackageIdentifierForRequest(
        state.identifier,
        state.identifierKey,
      );
      if (!requestIdentifier) return "ERR_PKG_INVALID_IDENTIFIER";
      try {
        onLog?.("info", t("mods.action_uninstall"));
        const uninstallErr = await UninstallPackage(
          name,
          requestIdentifier,
        );
        return String(uninstallErr || "").trim();
      } catch (error) {
        return parseErrorCode(error) || "ERR_PKG_UNINSTALL_FAILED";
      }
    }

    try {
      onLog?.("warning", t("catalog.task_console.stage_fallback_delete"));
      const deleteErr = await (DeleteMod as any)?.(name, folder);
      return String(deleteErr || "").trim();
    } catch (error) {
      return parseErrorCode(error) || "ERR_WRITE_FILE";
    }
  };

  const uninstallPackageGroupWithFallback = async (
    group: PackageGroupItem,
    onLog?: TaskLogger,
  ): Promise<string> => {
    const name = activeVersionName;
    if (!name) return "ERR_INVALID_NAME";
    const requestIdentifier = resolvePackageIdentifierForRequest(
      group.identifier,
      group.identifierKey,
    );
    if (!requestIdentifier) return "ERR_PKG_INVALID_IDENTIFIER";

    try {
      onLog?.("info", t("mods.action_uninstall"));
      const uninstallErr = await UninstallPackage(
        name,
        requestIdentifier,
      );
      return String(uninstallErr || "").trim();
    } catch (error) {
      return parseErrorCode(error) || "ERR_PKG_UNINSTALL_FAILED";
    }
  };

  const resetActionConfirm = () => {
    actionConfirmRunnerRef.current = null;
    setActionConfirmTitle("");
    setActionConfirmBody("");
  };

  const openInstallActionConfirm = (
    packageName: string,
    version: string,
    actionLabel: string,
    runner: () => Promise<void>,
  ) => {
    const name = activeVersionName;
    if (!name) {
      toast(t("common.error"), {
        variant: "danger",
        description: t("launcherpage.currentVersion_none"),
        timeout: 2000,
      });
      return;
    }

    actionConfirmRunnerRef.current = runner;
    setActionConfirmTitle(t("catalog.package.confirm_install_title"));
    setActionConfirmBody(
      t("catalog.package.confirm_install_body", {
        package: packageName,
        version: String(version || "").trim() || "-",
        instance: name,
        action: actionLabel,
      }),
    );
    actionConfirmOnOpen();
  };

  const confirmPendingAction = async () => {
    const runner = actionConfirmRunnerRef.current;
    if (!runner) {
      actionConfirmOnClose();
      resetActionConfirm();
      return;
    }

    setActionConfirming(true);
    try {
      await runner();
      actionConfirmOnClose();
      resetActionConfirm();
    } finally {
      setActionConfirming(false);
    }
  };

  const handleActionConfirmOpenChange = (nextOpen: boolean) => {
    if (!nextOpen && actionConfirming) return;
    if (nextOpen) {
      actionConfirmOnOpen();
      return;
    }
    actionConfirmOnClose();
    resetActionConfirm();
  };

  const closeActionConfirm = () => {
    if (actionConfirming) return;
    actionConfirmOnClose();
    resetActionConfirm();
  };

  const handleBatchEnable = async () => {
    const name = activeVersionName;
    if (!name) return;

    const folders = new Set<string>();
    for (const item of selectedItems) {
      if (item.kind === "mod") {
        folders.add(item.folder);
      } else {
        for (const folder of item.folders) folders.add(folder);
      }
    }

    const updates: Record<string, boolean> = {};
    for (const folder of folders) {
      try {
        const err = await (EnableMod as any)?.(name, folder);
        if (!err) updates[folder] = true;
      } catch {}
    }
    if (Object.keys(updates).length > 0) {
      patchEnabledStates(name, updates);
    }
  };

  const handleBatchDisable = async () => {
    const name = activeVersionName;
    if (!name) return;

    const folders = new Set<string>();
    for (const item of selectedItems) {
      if (item.kind === "mod") {
        folders.add(item.folder);
      } else {
        for (const folder of item.folders) folders.add(folder);
      }
    }

    const updates: Record<string, boolean> = {};
    for (const folder of folders) {
      try {
        const err = await (DisableMod as any)?.(name, folder);
        if (!err) updates[folder] = false;
      } catch {}
    }
    if (Object.keys(updates).length > 0) {
      patchEnabledStates(name, updates);
    }
  };

  const openBatchUpdateConfirm = () => {
    if (selectedItems.length === 0) return;
    batchUpdateOnOpen();
  };

  const openBatchUninstallConfirm = () => {
    if (selectedItems.length === 0) return;
    batchUninstallOnOpen();
  };

  const runBackgroundUpdateItems = (
    itemsToUpdate: VisibleItem[],
    opts?: { clearSelection?: boolean },
  ) => {
    const name = activeVersionName;
    if (!name) {
      toast(t("common.error"), {
        variant: "danger",
        description: t("launcherpage.currentVersion_none"),
        timeout: 2000,
      });
      return;
    }

    const seen = new Set<string>();
    const updatableItems = itemsToUpdate.filter((item) => {
      if (isItemUpdating(item) || (opts?.clearSelection && !eligible(item))) return false;
      const state = item.pkgState;
      if (state.sourceType !== "unique" || !state.canUpdate || !state.targetVersion ||
        isExcludedFromUpdateAll(state.identifier) || isExcludedFromUpdateAll(state.identifierKey) ||
        isExcludedFromUpdateAll(item.kind === "mod" ? item.mod.name : item.packageName) ||
        (item.kind === "mod" && isLeviLaminaMod(item.mod))) return false;
      const id = normalizeIdentifierLookupKey(state.identifierKey || state.identifier);
      if (!id || seen.has(id)) return false;
      seen.add(id);
      return true;
    });
    if (updatableItems.length === 0) return;

    if (opts?.clearSelection) {
      setSelectedKeys(new Set());
    }

    const isSingle = updatableItems.length === 1;
    const firstLabel =
      updatableItems[0].kind === "mod"
        ? updatableItems[0].mod.name
        : updatableItems[0].packageName;
    const taskTitle = isSingle
      ? `${t("mods.action_update")}: ${firstLabel}`
      : t("task_center.batch_update_title", { count: updatableItems.length });

    const itemKeys = updatableItems.map(itemKey);

    toast(t("task_center.started_in_background"), {
      description: taskTitle,
      variant: "default",
      timeout: 2200,
    });

    const success: string[] = [];
    const failedItems: VisibleItem[] = [];
    const failed: Array<{ name: string; err: string }> = [];

    void runWithPackageTask(
      {
        action: "update",
        title: taskTitle,
        target: name,
        methods: ["Install", "Update"],
        feedbackMode: "background",
        errorConsole: false,
        itemKeys,
        onRetry: () => {
          if (failedItems.length > 0) {
            runBackgroundUpdateItems([...failedItems]);
          } else {
            runBackgroundUpdateItems(updatableItems);
          }
        },
      },
      async ({ sessionId, addLog, setOuter, setSummary, signal }) => {
        for (const [index, item] of updatableItems.entries()) {
          if (signal.aborted) {
            throw new Error("ERR_PKG_TASK_CANCELLED");
          }
          const displayName =
            item.kind === "mod" ? item.mod.name : item.packageName;
          if (!isSingle) {
            setOuter(index, updatableItems.length, displayName);
          }

          const state = item.pkgState;
          const id = resolvePackageIdentifierForRequest(state.identifier, state.identifierKey);
          addLog("info", `${t("mods.action_update")}: ${displayName}`);
          const err = await UpdatePackageTask(sessionId, name, id, state.targetVersion)
            .catch((e) => parseErrorCode(e) || "ERR_PKG_INSTALL_FAILED");
          if (signal.aborted) throw new Error("ERR_PKG_TASK_CANCELLED");
          if (err) {
            addLog("error", `${displayName}: ${err}`);
            failed.push({name: displayName, err});
            failedItems.push(item);
          } else {
            success.push(displayName);
            addLog("success", `${displayName}: ok`);
          }
        }

        if (!isSingle) {
          setOuter(updatableItems.length, updatableItems.length);
        }

        if (success.length > 0 || failed.length > 0) {
          setSummary(
            failed.length > 0
              ? t("task_center.batch_partial_summary", {
                  success: success.length,
                  failed: failed.length,
                })
              : t("task_center.batch_done_summary", { count: success.length }),
          );
        }

        if (failed.length > 0) {
          throw new Error(failed[0].err || "ERR_PKG_INSTALL_FAILED");
        }
      },
    )
      .then(async () => {
        await Promise.allSettled([refreshInstance(name, "mods-bg-update"), refreshResourcePackages()]);
        toast(t("common.success"), {
          variant: "success",
          description: isSingle
            ? `${t("mods.action_update")}: ${firstLabel}`
            : `${t("mods.action_update")} x${success.length}`,
          timeout: 2500,
        });
      })
      .catch(async (error) => {
        await Promise.allSettled([refreshInstance(name, "mods-bg-update"), refreshResourcePackages()]);
        const code = parseErrorCode(error);
        if (code === "ERR_PKG_TASK_CANCELLED") {
          toast(t("common.cancelled"), {
            variant: "warning",
            description: taskTitle,
            timeout: 2200,
          });
          return;
        }
        toast(t("common.error"), {
          variant: "danger",
          description:
            failed.length > 0
              ? t("task_center.batch_partial_summary", {
                  success: success.length,
                  failed: failed.length,
                })
              : resolveErrorText(t, error),
          timeout: 4000,
        });
      });
  };

  const handleUpdateAll = () => {
    if (allUpdatableItems.length === 0) return;
    runBackgroundUpdateItems(allUpdatableItems);
  };

  const handleBatchUpdate = async () => {
    batchUpdateOnClose();
    runBackgroundUpdateItems(selectedItems, { clearSelection: true });
  };

  const handleBatchUninstall = async () => {
    const name = activeVersionName;
    if (!name) {
      toast(t("common.error"), {
        variant: "danger",
        description: t("launcherpage.currentVersion_none"),
        timeout: 2000,
      });
      return;
    }
    if (selectedItems.length === 0) return;

    setBatchUninstalling(true);
    const success: string[] = [];
    const failed: Array<{ name: string; err: string }> = [];
    const demoted: string[] = [];
    const handledIdentifiers = new Set<string>();
    let hasStateChanged = false;

    try {
      try {
        await runWithPackageTask(
          {
            action: "uninstall",
            target: name,
            methods: ["Uninstall"],
            feedbackMode: "progress",
            errorConsole: false,
          },
          async ({ addLog, setOuter }) => {
            for (const [index, item] of selectedItems.entries()) {
              setOuter(
                index,
                selectedItems.length,
                item.kind === "mod" ? item.mod.name : item.packageName,
              );
              if (item.kind === "mod") {
                addLog(
                  "info",
                  `${t("mods.action_uninstall")}: ${item.mod.name}`,
                );
                const err = await uninstallModWithFallback(item.mod, addLog);
                if (err) {
                  if (err === ERR_PKG_DEMOTED_TO_DEPENDENCY) {
                    addLog("warning", `${item.mod.name}: ${err}`);
                    demoted.push(item.mod.name);
                    hasStateChanged = true;
                  } else {
                    addLog("error", `${item.mod.name}: ${err}`);
                    failed.push({ name: item.mod.name, err });
                  }
                  continue;
                }
                hasStateChanged = true;
                success.push(item.mod.name);
                addLog("success", `${item.mod.name}: ok`);
                continue;
              }

              if (
                item.identifierKey &&
                handledIdentifiers.has(item.identifierKey)
              ) {
                continue;
              }

              const latestState = await queryPackageGroupInstallState(item);
              if (latestState.installed && !latestState.explicitInstalled) {
                const blockedErr = ERR_PKG_REQUIRED_BY_DEPENDENTS;
                addLog("warning", `${item.packageName}: ${blockedErr}`);
                failed.push({ name: item.packageName, err: blockedErr });
                continue;
              }

              addLog(
                "info",
                `${t("mods.action_uninstall")}: ${item.packageName}`,
              );
              const err = await uninstallPackageGroupWithFallback(item, addLog);
              if (err) {
                if (err === ERR_PKG_DEMOTED_TO_DEPENDENCY) {
                  addLog("warning", `${item.packageName}: ${err}`);
                  demoted.push(item.packageName);
                  hasStateChanged = true;
                } else {
                  addLog("error", `${item.packageName}: ${err}`);
                  failed.push({ name: item.packageName, err });
                }
                continue;
              }

              handledIdentifiers.add(item.identifierKey);
              hasStateChanged = true;
              success.push(item.packageName);
              addLog("success", `${item.packageName}: ok`);
            }
            setOuter(selectedItems.length, selectedItems.length);

            if (failed.length > 0) {
              throw new Error(
                failed[0].err || "ERR_PKG_UNINSTALL_FAILED",
              );
            }
          },
        );
      } catch {}

      if (hasStateChanged) await refreshAll();
      setSelectedKeys(new Set());
      batchUninstallOnClose();
      if (failed.length > 0) {
        showActionResult(success, failed);
      } else if (success.length > 0) {
        toast(t("common.success"), {
          variant: "success",
          description: `${t("mods.action_uninstall")} x${success.length}`,
          timeout: 2000,
        });
      }
      if (demoted.length > 0) {
        openDemotedWarning(demoted);
      }
    } finally {
      setBatchUninstalling(false);
    }
  };

  const openDetails = (mod: types.ModInfo) => {
    setActivePackageIdentifier("");
    setActiveMod(mod);
    infoOnOpen();
  };

  const openPackageDetails = (identifier: string) => {
    const target = String(identifier || "").trim();
    if (!target) return;
    navigate(routeTo.modPackage(target));
  };

  const openDeleteForMod = (mod: types.ModInfo) => {
    setActivePackageIdentifier("");
    setActiveMod(mod);
    delCfmOnOpen();
  };

  const openDeleteForPackageGroup = async (group: PackageGroupItem) => {
    setActiveMod(null);
    setActivePackageIdentifier(group.identifierKey);
    try {
      await queryPackageGroupInstallState(group);
    } catch {}
    delCfmOnOpen();
  };

  const executeUpdateMod = async (mod: types.ModInfo) => {
    const folder = resolveModFolder(mod);
    const pkgState = getModPackageState(mod);
    const modItem: ModListItem = {
      kind: "mod",
      key: `mod:${folder}`,
      folder,
      mod,
      pkgState,
    };
    runBackgroundUpdateItems([modItem]);
  };

  const handleUpdateMod = async (mod: types.ModInfo) => {
    const pkgState = getModPackageState(mod);
    if (pkgState.sourceType !== "unique") {
      showActionToast(
        "error",
        t("mods.action_update"),
        mod.name,
        ERR_NO_UPDATE_SOURCE,
      );
      return;
    }
    if (!pkgState.canUpdate) {
      showActionToast(
        "error",
        t("mods.action_update"),
        mod.name,
        ERR_ALREADY_LATEST,
      );
      return;
    }

    await executeUpdateMod(mod);
  };

  const executeUpdatePackageGroup = async (group: PackageGroupItem) => {
    runBackgroundUpdateItems([group]);
  };

  const handleUpdatePackageGroup = async (group: PackageGroupItem) => {
    if (group.pkgState.sourceType !== "unique") {
      showActionToast(
        "error",
        t("mods.action_update"),
        group.packageName,
        ERR_NO_UPDATE_SOURCE,
      );
      return;
    }
    if (!group.pkgState.canUpdate) {
      showActionToast(
        "error",
        t("mods.action_update"),
        group.packageName,
        ERR_ALREADY_LATEST,
      );
      return;
    }

    await executeUpdatePackageGroup(group);
  };

  const executePromotePackageGroup = async (
    group: PackageGroupItem,
    requestIdentifier: string,
    version: string,
  ) => {
    const name = activeVersionName;
    if (!name) {
      toast(t("common.error"), {
        variant: "danger",
        description: t("launcherpage.currentVersion_none"),
        timeout: 2000,
      });
      return;
    }

    try {
      await runWithPackageTask(
        {
          action: "install",
          target: name,
          methods: ["Install"],
          feedbackMode: "progress",
        },
        async ({ addLog }) => {
          addLog(
            "info",
            `${t("mods.action_promote_install")}: ${group.packageName}@${version}`,
          );
          const err = await InstallPackage(
            name,
            requestIdentifier,
            version,
          );
          if (err) throw new Error(String(err));
        },
      );
    } catch (error) {
      showActionToast(
        "error",
        t("mods.action_promote_install"),
        group.packageName,
        parseErrorCode(error) || "ERR_PKG_INSTALL_FAILED",
      );
      return;
    }

    await refreshAll();
    toast(t("common.success"), {
      variant: "success",
      description: t("mods.action_promote_install_success", {
        name: group.packageName,
      }),
      timeout: 2000,
    });
  };

  const handlePromotePackageGroup = async (group: PackageGroupItem) => {
    const name = activeVersionName;
    if (!name) {
      toast(t("common.error"), {
        variant: "danger",
        description: t("launcherpage.currentVersion_none"),
        timeout: 2000,
      });
      return;
    }

    const requestIdentifier = resolvePackageIdentifierForRequest(
      group.identifier,
      group.identifierKey,
    );
    if (!requestIdentifier) {
      showActionToast(
        "error",
        t("mods.action_promote_install"),
        group.packageName,
        "ERR_PKG_INVALID_IDENTIFIER",
      );
      return;
    }

    const installState = await queryPackageGroupInstallState(group);
    if (installState.error) {
      showActionToast(
        "error",
        t("mods.action_promote_install"),
        group.packageName,
        installState.error,
      );
      return;
    }
    const version = resolvePromoteInstallVersion({
      ...group,
      installedVersion: installState.installedVersion || group.installedVersion,
    });
    if (!version) {
      showActionToast(
        "error",
        t("mods.action_promote_install"),
        group.packageName,
        "mods.action_promote_install_failed_no_version",
      );
      return;
    }

    openInstallActionConfirm(
      group.packageName,
      version,
      t("mods.action_promote_install"),
      async () => {
        await executePromotePackageGroup(group, requestIdentifier, version);
      },
    );
  };

  const handleDeleteMod = async () => {
    if (!activeMod) return;
    const name = activeVersionName;
    if (!name) {
      toast(t("common.error"), {
        variant: "danger",
        description: t("launcherpage.currentVersion_none"),
        timeout: 2000,
      });
      return;
    }

    const pos = scrollRef.current?.scrollTop || 0;
    setDeleting(true);
    lastScrollTopRef.current = pos;
    restorePendingRef.current = true;
    let demotedToDependency = false;

    try {
      await runWithPackageTask(
        {
          action: "uninstall",
          target: name,
          methods: ["Uninstall"],
          feedbackMode: uninstallRunsPackageTask(activeMod)
            ? "progress"
            : "on_error",
        },
        async ({ addLog }) => {
          addLog("info", `${t("mods.action_uninstall")}: ${activeMod.name}`);
          const err = await uninstallModWithFallback(activeMod, addLog);
          if (err === ERR_PKG_DEMOTED_TO_DEPENDENCY) {
            demotedToDependency = true;
            addLog("warning", `${activeMod.name}: ${err}`);
            return;
          }
          if (err) throw new Error(err);
        },
      );
    } catch (error) {
      showActionToast(
        "error",
        t("mods.action_uninstall"),
        activeMod.name,
        parseErrorCode(error) || "ERR_PKG_UNINSTALL_FAILED",
      );
      setDeleting(false);
      return;
    }

    await refreshAll();
    requestAnimationFrame(() => {
      try {
        if (scrollRef.current) scrollRef.current.scrollTop = pos;
      } catch {}
    });
    if (demotedToDependency) {
      openDemotedWarning([activeMod.name]);
      infoOnClose();
      setDeleting(false);
      return;
    }
    showActionToast("success", t("mods.action_uninstall"), activeMod.name);
    infoOnClose();
    setDeleting(false);
  };

  const handleDeletePackageGroup = async () => {
    if (!activePackageGroup) return;

    const name = activeVersionName;
    if (!name) {
      toast(t("common.error"), {
        variant: "danger",
        description: t("launcherpage.currentVersion_none"),
        timeout: 2000,
      });
      return;
    }

    const latestState = await queryPackageGroupInstallState(activePackageGroup);
    if (latestState.installed && !latestState.explicitInstalled) {
      showActionToast(
        "error",
        t("mods.action_uninstall"),
        activePackageGroup.packageName,
        ERR_PKG_REQUIRED_BY_DEPENDENTS,
      );
      return;
    }

    const pos = scrollRef.current?.scrollTop || 0;
    setDeleting(true);
    lastScrollTopRef.current = pos;
    restorePendingRef.current = true;
    let demotedToDependency = false;

    try {
      await runWithPackageTask(
        {
          action: "uninstall",
          target: name,
          methods: ["Uninstall"],
          feedbackMode: "progress",
        },
        async ({ addLog }) => {
          addLog(
            "info",
            `${t("mods.action_uninstall")}: ${activePackageGroup.packageName}`,
          );
          const err = await uninstallPackageGroupWithFallback(
            activePackageGroup,
            addLog,
          );
          if (err === ERR_PKG_DEMOTED_TO_DEPENDENCY) {
            demotedToDependency = true;
            addLog("warning", `${activePackageGroup.packageName}: ${err}`);
            return;
          }
          if (err) throw new Error(err);
        },
      );
    } catch (error) {
      showActionToast(
        "error",
        t("mods.action_uninstall"),
        activePackageGroup.packageName,
        parseErrorCode(error) || "ERR_PKG_UNINSTALL_FAILED",
      );
      setDeleting(false);
      return;
    }

    await refreshAll();
    requestAnimationFrame(() => {
      try {
        if (scrollRef.current) scrollRef.current.scrollTop = pos;
      } catch {}
    });
    if (demotedToDependency) {
      openDemotedWarning([activePackageGroup.packageName]);
      setDeleting(false);
      return;
    }
    showActionToast(
      "success",
      t("mods.action_uninstall"),
      activePackageGroup.packageName,
    );
    setDeleting(false);
  };

  const handleDeleteCurrentTarget = async () => {
    if (activePackageIdentifier) {
      if (activeDeleteBlocked && activePackageGroup) {
        showActionToast(
          "error",
          t("mods.action_uninstall"),
          activePackageGroup.packageName,
          ERR_PKG_REQUIRED_BY_DEPENDENTS,
        );
        return;
      }
      await handleDeletePackageGroup();
      return;
    }
    await handleDeleteMod();
  };

  const openFolder = () => {
    const name = activeVersionName;
    if (!name) {
      navigate(ROUTES.instances);
      return;
    }
    void openModsDirectory(name);
  };

  const openModFolder = async (mod: types.ModInfo) => {
    const name = activeVersionName;
    if (!name) return;

    const folder = resolveModFolder(mod);
    if (!folder) return;

    let modPath: string;
    try {
      const versionsDir = await GetVersionsDir();
      const sep = versionsDir.includes("\\") ? "\\" : "/";
      modPath = `${versionsDir}${sep}${name}${sep}mods${sep}${folder}`;
      await ListDir(modPath);
    } catch {
      await openModsDirectory(name);
      return;
    }
    await openDirectory(modPath);
  };

  const toggleModEnabled = async (modFolder: string, val: boolean) => {
    const name = activeVersionName;
    if (!name || !modFolder) return;
    try {
      if (val) {
        const err = await (EnableMod as any)?.(name, modFolder);
        if (err) return;
      } else {
        const err = await (DisableMod as any)?.(name, modFolder);
        if (err) return;
      }
      patchEnabledStates(name, { [modFolder]: val });
    } catch {}
  };

  const togglePackageGroupEnabled = async (group: PackageGroupItem, val: boolean) => {
    const name = activeVersionName;
    if (!name) return;

    const updates: Record<string, boolean> = {};
    for (const folder of group.folders) {
      try {
        const err = val
          ? await (EnableMod as any)?.(name, folder)
          : await (DisableMod as any)?.(name, folder);
        if (!err) {
          updates[folder] = val;
        }
      } catch {}
    }
    if (Object.keys(updates).length > 0) {
      patchEnabledStates(name, updates);
    }
  };

  const getModPackageState = (mod: types.ModInfo): ModPackageState => {
    const folder = resolveModFolder(mod);
    const baseState =
      folder && pkgManagedFolderSet.has(folder)
        ? modPackageStateByFolder.get(folder) || buildDefaultModPackageState()
        : buildDefaultModPackageState();
    return baseState;
  };

  const activeDeleteName = activePackageGroup
    ? activePackageGroup.packageName
    : activeMod?.name || "";

  const activeDeleteKind: "mod" | "packages" | "none" = activePackageGroup
    ? "packages"
    : activeMod
      ? "mod"
      : "none";

  return {
    currentVersionName,
    modsInfo,
    query,
    setQuery,
    loading,
    importer,
    importing: importer.importing,
    errorMsg,
    setErrorMsg,
    errorFile,
    setErrorFile,
    resultSuccess,
    setResultSuccess,
    resultFailed,
    setResultFailed,
    activeMod,
    setActiveMod,
    editMod,
    editName,
    setEditName,
    editVersion,
    setEditVersion,
    editType,
    setEditType,
    editEntry,
    setEditEntry,
    editAuthor,
    setEditAuthor,
    editSaving,
    editFormValid,
    activePackageIdentifier,
    setActivePackageIdentifier,
    activePackageGroup,
    activeDeleteName,
    activeDeleteKind,
    activeDeleteBlocked,
    activeDeleteWarning,
    deleting,
    batchUpdating,
    batchUninstalling,
    demotedWarningNames,
    actionConfirmTitle,
    actionConfirmBody,
    actionConfirming,
    enabledByFolder,
    onlyEnabled,
    setOnlyEnabled,
    selectedKeys,
    sortConfig,
    tabKey,
    setTabKey,
    gameVersion,
    pkgSourceLoaded,
    pkgSyncStatus,
    pkgSyncError,
    pkgInfoPending,
    pkgInfoWarning,
    listHydrating,
    selectedMods,
    selectedItems,
    selectedUpdatableCount,
    allUpdatableCount,
    updateTask,
    isIgnored,
    toggleIgnored,
    onlyUpdatable,
    setOnlyUpdatable,
    isItemUpdating,
    isCurrentUpdate,
    handleUpdateAll,

    lastScrollTopRef,
    restorePendingRef,

    delOpen,
    delOnOpen,
    delOnClose,
    delOnOpenChange,
    delCfmOpen,
    delCfmOnOpen,
    delCfmOnClose,
    delCfmOnOpenChange,
    infoOpen,
    infoOnOpen,
    infoOnClose,
    infoOnOpenChange,
    editOpen,
    editOnOpen,
    editOnClose: closeEditModal,
    editOnOpenChange,
    batchUpdateOpen,
    batchUpdateOnOpen,
    batchUpdateOnClose,
    batchUpdateOnOpenChange,
    batchUninstallOpen,
    batchUninstallOnOpen,
    batchUninstallOnClose,
    batchUninstallOnOpenChange,
    demotedWarningOpen,
    demotedWarningOnOpenChange,
    closeDemotedWarning,
    actionConfirmOpen,
    actionConfirmOnClose: closeActionConfirm,
    actionConfirmOnOpenChange: handleActionConfirmOpenChange,

    ERR_LL_MANAGED_IN_VERSION_SETTINGS,
    ERR_NO_UPDATE_SOURCE,
    ERR_ALREADY_LATEST,

    filtered,
    sortedItems,
    normalItems,
    pkgGroupItems,
    visibleItems,
    hasInstalledItems: baseNormalItems.length > 0 || allPackageGroupItems.length > 0,
    modsByFolder,

    refreshAll,
    refreshEnabledStates,
    refreshModsAndStates,
    handleSort,
    onSelectionChange,
    onSelectAll,
    handleBatchEnable,
    handleBatchDisable,
    openBatchUpdateConfirm,
    openBatchUninstallConfirm,
    handleBatchUpdate,
    handleBatchUninstall,
    openDetails,
    openEditForMod,
    handleSaveModEdit,
    openPackageDetails,
    openDeleteForMod,
    openDeleteForPackageGroup,
    handleUpdateMod,
    handleUpdatePackageGroup,
    handlePromotePackageGroup,
    confirmPendingAction,
    handleDeleteMod,
    handleDeletePackageGroup,
    handleDeleteCurrentTarget,
    openFolder,
    openModFolder,
    toggleModEnabled,
    togglePackageGroupEnabled,
    getModPackageState,
    resolveModFolder,
    isLeviLaminaMod,
    isPackageGroupPromotable,

    navigate,
  };
};
