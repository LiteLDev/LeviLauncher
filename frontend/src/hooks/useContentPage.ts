import { useOpenedContentImport } from "@/hooks/useOpenedContentFiles";
import { setNavLockReason } from "@/hooks/useAppNavigation";
import { useResourceImport } from "@/hooks/useResourceImport";
import { useOverlayState } from "@heroui/react";
import React from "react";

import { Events } from "@wailsio/runtime";
import { useNavigate } from "react-router-dom";
import {
  GetVersionMeta,
  ListVersionMetas,
  GetVersionLogoDataUrl,
} from "bindings/github.com/liteldev/LeviLauncher/internal/app/versionservice";
import { PackType } from "bindings/github.com/liteldev/LeviLauncher/internal/packages/models";
import { readCurrentVersionName } from "@/utils/currentVersion";
import { useInstancePlayer } from "@/utils/InstancePlayerContext";
import { compareVersions } from "@/utils/version";
import {
  countDirectories,
  getPathBaseName,
  normalizeDroppedFiles,
} from "@/utils/fs";
import { isContentTransferTarget, resolveContentPath, usesSharedSkinPacks } from "@/utils/content";
import * as minecraft from "bindings/github.com/liteldev/LeviLauncher/internal/app/minecraft";
import * as contentService from "bindings/github.com/liteldev/LeviLauncher/internal/app/contentservice";

type TFunc = (key: string, opts?: Record<string, unknown>) => string;
type TransferTargetVersion = {
  name: string;
  gameVersion: string;
  type: string;
  icon?: string;
};

const countPacksByType = async (versionName: string, player: string) => {
  if (!versionName) {
    return { resources: 0, behavior: 0, skins: 0 };
  }
  try {
    const list = await contentService.ListPacksForVersion(versionName, player);
    const packs = Array.isArray(list) ? list : [];
    let resources = 0;
    let behavior = 0;
    let skins = 0;
    for (const pack of packs) {
      const packType = Number(pack?.manifest?.pack_type || 0);
      if (packType === PackType.PackTypeResources) resources += 1;
      else if (packType === PackType.PackTypeBehavior) behavior += 1;
      else if (packType === PackType.PackTypeSkins) skins += 1;
    }
    return { resources, behavior, skins };
  } catch {
    return { resources: 0, behavior: 0, skins: 0 };
  }
};

export const useContentPage = (t: TFunc) => {
  const navigate = useNavigate();

  // --- State ---
  const [loading, setLoading] = React.useState<boolean>(true);
  const [error, setError] = React.useState<string>("");
  const {
    currentVersionName, roots, selectedPlayer, selectPlayer, playersLoading, playerLoadError, refreshPlayers,
  } = useInstancePlayer();
  const [worldsCount, setWorldsCount] = React.useState<number>(0);
  const [resCount, setResCount] = React.useState<number>(0);
  const [bpCount, setBpCount] = React.useState<number>(0);
  const [skinCount, setSkinCount] = React.useState<number>(0);
  const [serversCount, setServersCount] = React.useState<number>(0);
  const [screenshotsCount, setScreenshotsCount] = React.useState<number>(0);
  const [importing, setImporting] = React.useState(false);
  const [errorMsg, setErrorMsg] = React.useState("");
  const [currentFile, setCurrentFile] = React.useState("");
  const [resultSuccess, setResultSuccess] = React.useState<string[]>([]);
  const [resultFailed, setResultFailed] = React.useState<
    Array<{ name: string; err: string }>
  >([]);
  const [transferring, setTransferring] = React.useState(false);
  const [transferTargets, setTransferTargets] = React.useState<
    TransferTargetVersion[]
  >([]);
  const [selectedTransferTargets, setSelectedTransferTargets] = React.useState<
    string[]
  >([]);

  // --- Refs ---
  const dupResolveRef = React.useRef<((overwrite: boolean) => void) | null>(
    null,
  );
  const dupNameRef = React.useRef<string>("");

  // --- Disclosures ---
  const {
    isOpen: errOpen,
    open: errOnOpen,
    close: errOnClose,
    setOpen: errOnOpenChange,
  } = useOverlayState();
  const {
    isOpen: dupOpen,
    open: dupOnOpen,
    close: dupOnClose,
    setOpen: dupOnOpenChange,
  } = useOverlayState();
  const {
    isOpen: transferTargetOpen,
    open: transferTargetOnOpen,
    close: transferTargetOnClose,
    setOpen: transferTargetOnOpenChange,
  } = useOverlayState();

  // --- Handlers ---
  React.useEffect(() => {
    if (playersLoading) return;
    let cancelled = false;
    const loadCounts = async () => {
      setLoading(true);
      setError("");
      try {
        const name = currentVersionName;
        const uwp = roots.packageType === "uwp";
        const hasPlayer = Boolean(name && (uwp || selectedPlayer));
        const worldsPath = resolveContentPath(roots, "minecraftWorlds", selectedPlayer);
        const [packs, meta, worlds, servers, shots] = await Promise.all([
          countPacksByType(name, ""),
          name && !uwp ? GetVersionMeta(name).catch(() => null) : null,
          worldsPath ? countDirectories(worldsPath) : 0,
          hasPlayer ? minecraft.ListServers(name, selectedPlayer) : [],
          hasPlayer ? contentService.ListScreenshots(name, selectedPlayer).catch(() => []) : [],
        ]);
        const sharedSkins = usesSharedSkinPacks(roots.packageType, meta?.gameVersion);
        const skins = !sharedSkins && selectedPlayer
          ? (await countPacksByType(name, selectedPlayer)).skins
          : packs.skins;
        if (cancelled) return;
        setWorldsCount(worlds);
        setResCount(packs.resources);
        setBpCount(packs.behavior);
        setSkinCount(skins);
        setServersCount(servers?.length || 0);
        setScreenshotsCount(shots?.length || 0);
      } catch {
        if (!cancelled) setError(t("contentpage.error_resolve_paths"));
      } finally {
        if (!cancelled) setLoading(false);
      }
    };
    void loadCounts();
    return () => { cancelled = true; };
  }, [currentVersionName, roots, selectedPlayer, playersLoading, t]);

  const openResourceTransferModal = async () => {
    if (importing) return;
    const name = currentVersionName || readCurrentVersionName();
    if (!name) {
      setErrorMsg(t("launcherpage.currentVersion_none") as string);
      return;
    }
    try {
      const list = await (ListVersionMetas as any)?.();
      const metas = Array.isArray(list) ? list : [];
      const targets: TransferTargetVersion[] = metas
        .filter(
          (m: any) =>
            m &&
            typeof m.name === "string" &&
            m.name &&
            isContentTransferTarget(roots, m) &&
            m.name !== name,
        )
        .sort((a: any, b: any) => {
          const byVersion = compareVersions(
            String(b.gameVersion || "0"),
            String(a.gameVersion || "0"),
          );
          if (byVersion !== 0) return byVersion;
          return String(a.name || "").localeCompare(String(b.name || ""));
        })
        .map((m: any) => ({
          name: String(m.name || ""),
          gameVersion: String(m.gameVersion || ""),
          type: String(m.type || ""),
        }));

      // Fetch icons for targets
      await Promise.all(
        targets.map(async (t) => {
          try {
            const getter = GetVersionLogoDataUrl as any;
            if (typeof getter === "function") {
              const url = await getter(t.name);
              if (url) {
                t.icon = url;
              }
            }
          } catch (e) {
            console.warn("Failed to fetch logo for", t.name, e);
          }
        }),
      );

      setTransferTargets(targets);
      setSelectedTransferTargets(targets.length > 0 ? [targets[0].name] : []);
      transferTargetOnOpen();
    } catch (e: any) {
      setErrorMsg(String(e?.message || e || "LOAD_TARGETS_FAILED"));
    }
  };

  const transferResourcesToTargets = async () => {
    const sourceVersionName = currentVersionName || readCurrentVersionName();
    if (!sourceVersionName) {
      setErrorMsg(t("launcherpage.currentVersion_none") as string);
      return;
    }
    const targetNames = selectedTransferTargets.filter(Boolean);
    if (targetNames.length === 0) return;

    transferTargetOnClose();

    const transferFn = (contentService as any)?.TransferPackToVersion;
    if (typeof transferFn !== "function") {
      setResultSuccess([]);
      setResultFailed([
        {
          name: t("contentpage.resource_packs"),
          err: t("common.feature_unavailable"),
        },
      ]);
      errOnOpen();
      return;
    }

    try {
      setTransferring(true);
      setImporting(true);
      setCurrentFile("");

      const allPacks = await (contentService as any)?.ListPacksForVersion?.(
        sourceVersionName,
        "",
      );
      const packs = (Array.isArray(allPacks) ? allPacks : []).filter(
        (p: any) => {
          const packType = Number(p?.manifest?.pack_type || 0);
          const path = String(p?.path || "").trim();
          return path && (packType === 6 || packType === 4);
        },
      );

      if (packs.length === 0) {
        setResultSuccess([]);
        setResultFailed([
          {
            name: sourceVersionName,
            err: t("contentpage.no_resource_packs"),
          },
        ]);
        errOnOpen();
        return;
      }

      const succFiles: string[] = [];
      const errPairs: Array<{ name: string; err: string }> = [];

      for (const targetName of targetNames) {
        for (const pack of packs) {
          const packPath = String(pack?.path || "").trim();
          if (!packPath) continue;
          const fallbackName = getPathBaseName(packPath);
          const packName = String(pack?.manifest?.name || fallbackName);
          const itemLabel = `${packName} -> ${targetName}`;
          setCurrentFile(itemLabel);

          let err = await transferFn(
            sourceVersionName,
            packPath,
            targetName,
            false,
          );
          if (err) {
            if (
              String(err) === "ERR_DUPLICATE_FOLDER" ||
              String(err) === "ERR_DUPLICATE_UUID"
            ) {
              dupNameRef.current = itemLabel;
              await new Promise<void>((r) => setTimeout(r, 0));
              dupOnOpen();
              const ok = await new Promise<boolean>((resolve) => {
                dupResolveRef.current = resolve;
              });
              if (ok) {
                err = await transferFn(
                  sourceVersionName,
                  packPath,
                  targetName,
                  true,
                );
                if (!err) {
                  succFiles.push(itemLabel);
                  continue;
                }
              } else {
                continue;
              }
            }
            errPairs.push({ name: itemLabel, err: String(err) });
            continue;
          }
          succFiles.push(itemLabel);
        }
      }

      if (succFiles.length > 0 || errPairs.length > 0) {
        setResultSuccess(succFiles);
        setResultFailed(errPairs);
        errOnOpen();
      }
    } catch (e: any) {
      setErrorMsg(String(e?.message || e || "TRANSFER_ERROR"));
    } finally {
      setTransferring(false);
      setImporting(false);
      setCurrentFile("");
    }
  };

  // --- Import ---
  const importer = useResourceImport(t, {
    currentInstance: () => currentVersionName || readCurrentVersionName(),
    onImported: async ({ instance, player }) => {
      const current = currentVersionName || readCurrentVersionName();
      if (instance !== current) return;
      if (player) selectPlayer(player);
      await refreshPlayers();
    },
  });
  const doImportRef = React.useRef(importer.importFromPaths);
  doImportRef.current = importer.importFromPaths;
  useOpenedContentImport(importer.importFromPaths);

  // --- Effects ---
  React.useEffect(() => {
    if (!importing) return;
    setNavLockReason("content-import", true);
    return () => setNavLockReason("content-import", false);
  }, [importing]);

  React.useEffect(() => {
    return Events.On("files-dropped", (event) => {
      const data = (event.data as { files: string[] }) || {};
      const files = normalizeDroppedFiles(data.files);
      if (files.length > 0) {
        void doImportRef.current(files);
      }
    });
  }, []);

  return {
    // state
    loading: loading || playersLoading,
    error: playerLoadError || error,
    currentVersionName,
    roots,
    selectedPlayer,
    worldsCount,
    resCount,
    bpCount,
    skinCount,
    serversCount,
    screenshotsCount,
    importing,
    transferring,
    errorMsg,
    currentFile,
    resultSuccess,
    resultFailed,
    transferTargets,
    selectedTransferTargets,

    // setters needed by JSX callbacks
    setErrorMsg,
    setResultSuccess,
    setResultFailed,
    setSelectedTransferTargets,

    // refs (for modal JSX)
    dupResolveRef,
    dupNameRef,

    // disclosures
    errOpen,
    errOnOpen,
    errOnClose,
    errOnOpenChange,
    dupOpen,
    dupOnOpen,
    dupOnClose,
    dupOnOpenChange,
    transferTargetOpen,
    transferTargetOnOpen,
    transferTargetOnClose,
    transferTargetOnOpenChange,

    // handlers
    refreshAll: refreshPlayers,
    importer,
    openResourceTransferModal,
    transferResourcesToTargets,

    // navigation
    navigate,
  };
};
