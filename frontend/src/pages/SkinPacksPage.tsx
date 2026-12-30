import DefaultAppIcon from "@/assets/images/appicon.png";
import { EMPTY_CONTENT_ROOTS, isContentTransferTarget } from "@/utils/content";
import { openDirectory } from "@/utils/explorer";
import { ModalDescription, ModalPanel, ModalProgress } from "@/components/ModalPrimitives";
import { PagePagination } from "@/components/PagePagination";
import {
  Button,
  Card,
  Dropdown,
  InputGroup,
  Label,
  ListBox, Select,
  Spinner,
  TextField,
  Tooltip,
  toast,
  useOverlayState
} from "@heroui/react";

import React from "react";
import { useTranslation } from "react-i18next";
import {
  RESOURCE_ACTION_BUTTON_CLASS,
  ResourcePageHeader,
  ResourceRefreshButton,
  ResourceSearchInput,
  ResourceSelectModeButton,
  ResourceSortDropdown,
} from "@/components/ResourcePageHeader";

import {
  FaSync,
  FaFolderOpen,
  FaFilter,
  FaUser,
  FaSortAmountDown,
  FaSortAmountUp,
  FaCheckSquare,
  FaTrash, FaClock,
  FaTimes,
  FaBox,
  FaHdd,
  FaTag,
  FaExchangeAlt
} from "react-icons/fa";
import { deleteContentItems } from "@/utils/contentDeletion";
import { DeleteConfirmModal } from "@/components/DeleteConfirmModal";
import { UnifiedModal } from "@/components/UnifiedModal";
import { useFreshResourcePackages } from "@/utils/resourcePackages";
import { useManagedContent } from "@/hooks/useManagedContent";
import { ContentResourceCard } from "@/components/resource/ContentResourceCard";
import { useLocation } from "react-router-dom";
import {
  GetVersionMeta,
  GetVersionLogoDataUrl,
  ListVersionMetas,
} from "bindings/github.com/liteldev/LeviLauncher/internal/app/versionservice";
import { GetLocalUserGamertag } from "bindings/github.com/liteldev/LeviLauncher/internal/app/userservice";
import {
  GetContentRoots,
  GetSkinPackDirectories,
  ListPackDetailsForVersion,
  DeletePack,
  TransferPackToVersion,
} from "bindings/github.com/liteldev/LeviLauncher/internal/app/contentservice";
import { PackType } from "bindings/github.com/liteldev/LeviLauncher/internal/packages/models";
import * as types from "bindings/github.com/liteldev/LeviLauncher/internal/types/models";
import { readCurrentVersionName } from "@/utils/currentVersion";
import {
  readSelectedPlayer,
  saveSelectedPlayer,
  subscribeSelectedPlayer,
} from "@/utils/selectedPlayer";
import { compareVersions } from "@/utils/version";
import {
  getPlayerGamertagMap,
  listPlayers,
} from "@/utils/content";
import * as minecraft from "bindings/github.com/liteldev/LeviLauncher/internal/app/minecraft";
import { PageContainer } from "@/components/PageContainer";
import { LAYOUT } from "@/constants/layout";
import { cn } from "@/utils/cn";
import { COMPONENT_STYLES } from "@/constants/componentStyles";
import { useScrollManager } from "@/hooks/useScrollManager";
import { useSelectionMode } from "@/hooks/useSelectionMode";
import { useContentSort } from "@/hooks/useContentSort";
import { formatBytes, formatDate } from "@/utils/formatting";
import { ImportResultModal } from "@/components/ImportResultModal";
import { getPathBaseName } from "@/utils/fs";

const getNameFn = (p: any) => String(p.name || getPathBaseName(p.path) || "");
const getTimeFn = (p: any) => Number(p.modTime || 0);
type TransferTargetVersion = {
  name: string;
  gameVersion: string;
  type: string;
  icon?: string;
};

import { SelectionBar } from "@/components/SelectionBar";

import { AdaptiveDropdownPopover, AdaptiveSelectPopover } from "@/components/AdaptivePopover";
export default function SkinPacksPage() {
  const { refresh: refreshPackages } = useFreshResourcePackages();
  const { uninstallInstead, guard, uninstallModal } = useManagedContent(() => void refreshAll());
  const { t } = useTranslation();
  const location = useLocation();
  const [loading, setLoading] = React.useState<boolean>(true);
  const [currentVersionName, setCurrentVersionName] =
    React.useState<string>("");
  const [roots, setRoots] = React.useState<types.ContentRoots>(EMPTY_CONTENT_ROOTS);
  const [selectedPlayer, setSelectedPlayer] = React.useState<string>("");
  const playerWasChosen = React.useRef(Boolean(location.state?.player));
  const [packs, setPacks] = React.useState<any[]>([]);
  const [skinPackDirectories, setSkinPackDirectories] = React.useState<string[]>([]);
  const packsLoadGeneration = React.useRef(0);
  const [resultSuccess, setResultSuccess] = React.useState<string[]>([]);
  const [resultFailed, setResultFailed] = React.useState<
    Array<{ name: string; err: string }>
  >([]);
  const [activePack, setActivePack] = React.useState<any | null>(null);
  const {
    isOpen: delCfmOpen,
    open: delCfmOnOpen,
    setOpen: delCfmOnOpenChange,
  } = useOverlayState();
  const [isSharedMode, setIsSharedMode] = React.useState<boolean>(false);
  const {
    isOpen: delManyCfmOpen,
    open: delManyCfmOnOpen,
    setOpen: delManyCfmOnOpenChange,
  } = useOverlayState();
  const {
    isOpen: transferTargetOpen,
    open: transferTargetOnOpen,
    close: transferTargetOnClose,
  } = useOverlayState();
  const {
    isOpen: transferResultOpen,
    open: transferResultOnOpen,
    setOpen: transferResultOnOpenChange,
  } = useOverlayState();
  const {
    isOpen: dupOpen,
    open: dupOnOpen,
    close: dupOnClose,
  } = useOverlayState();
  const [deletingOne, setDeletingOne] = React.useState<boolean>(false);
  const [deletingMany, setDeletingMany] = React.useState<boolean>(false);
  const [transferring, setTransferring] = React.useState<boolean>(false);
  const [currentTransferItem, setCurrentTransferItem] =
    React.useState<string>("");
  const [transferTargets, setTransferTargets] = React.useState<
    TransferTargetVersion[]
  >([]);
  const [selectedTransferTargets, setSelectedTransferTargets] = React.useState<
    string[]
  >([]);
  const dupResolveRef = React.useRef<((overwrite: boolean) => void) | null>(
    null,
  );
  const dupNameRef = React.useRef<string>("");

  const scrollRef = React.useRef<HTMLDivElement | null>(null);
  const sort = useContentSort("content.skin.sort", packs, getNameFn, getTimeFn);
  const { lastScrollTopRef, restorePendingRef } = useScrollManager(
    scrollRef,
    [packs],
    [sort.currentPage],
  );
  const contentScope = JSON.stringify([currentVersionName, selectedPlayer]);
  const contentScopeRef = React.useRef(contentScope);
  contentScopeRef.current = contentScope;
  const selection = useSelectionMode(sort.filtered, (item) => item.path, JSON.stringify([currentVersionName, selectedPlayer]), packs);
  React.useEffect(() => {
    delCfmOnOpenChange(false);
    delManyCfmOnOpenChange(false);
    setActivePack(null);
  }, [currentVersionName, selectedPlayer]);


  const refreshAll = React.useCallback(
    async (silent?: boolean, forcePlayer?: string) => {
      const generation = ++packsLoadGeneration.current;
      if (!silent) setLoading(true);
      const name = readCurrentVersionName();
      setCurrentVersionName(name);
      try {
        if (!name) {
          setRoots(EMPTY_CONTENT_ROOTS);
          setSelectedPlayer("");
          setPacks([]);
          setSkinPackDirectories([]);
        } else {
          const r = await GetContentRoots(name);
          if (generation !== packsLoadGeneration.current) return;
          const safe = r || EMPTY_CONTENT_ROOTS;
          setRoots(safe);

          let meta: any = {};
          try {
            meta = await GetVersionMeta(name);
          } catch {}
          if (generation !== packsLoadGeneration.current) return;
          const isShared =
            safe.packageType === "uwp" || (meta.gameVersion && compareVersions(meta.gameVersion, "1.26.0") > 0);
          setIsSharedMode(isShared);

          let nextPlayer = forcePlayer;
          let names: string[] = [];

          if (isShared) {
            setSelectedPlayer("");
            nextPlayer = "";
          } else {
            names = safe.usersRoot ? await listPlayers(safe.usersRoot) : [];
            if (generation !== packsLoadGeneration.current) return;

            if (nextPlayer === undefined) {
              const passedPlayer =
                location?.state?.player || readSelectedPlayer(name);
              if (passedPlayer && names.includes(passedPlayer)) {
                playerWasChosen.current = true;
              }
              nextPlayer =
                selectedPlayer && names.includes(selectedPlayer)
                  ? selectedPlayer
                  : names.includes(passedPlayer)
                    ? passedPlayer
                    : names[0] || "";
              setSelectedPlayer(nextPlayer || "");
              if (nextPlayer) saveSelectedPlayer(name, nextPlayer);
            }

            (async () => {
              if (safe.usersRoot) {
                const map = await getPlayerGamertagMap(safe.usersRoot);
                if (generation !== packsLoadGeneration.current) return;

                if (forcePlayer === undefined && !playerWasChosen.current) {
                  try {
                    const tag = await GetLocalUserGamertag();
                    if (generation !== packsLoadGeneration.current || playerWasChosen.current) return;
                    if (tag) {
                      for (const p of names) {
                        if (map[p] === tag) {
                          if (p !== nextPlayer) {
                            setSelectedPlayer(p);
                            saveSelectedPlayer(name, p);
                          }
                          break;
                        }
                      }
                    }
                  } catch {}
                }
              }
            })();
          }

          const player = nextPlayer || "";
          const [withTime, directories] = await Promise.all([
            ListPackDetailsForVersion(name, player, PackType.PackTypeSkins),
            GetSkinPackDirectories(name, player),
          ]);
          if (generation !== packsLoadGeneration.current) return;
          setPacks(withTime);
          setSkinPackDirectories(directories);
          Promise.resolve()
            .then(async () => {
              const readCache = () => {
                try {
                  return JSON.parse(
                    localStorage.getItem("content.size.cache") || "{}",
                  );
                } catch {
                  return {};
                }
              };
              const writeCache = (c: any) => {
                try {
                  localStorage.setItem("content.size.cache", JSON.stringify(c));
                } catch {}
              };
              const cache = readCache();
              const limit = 4;
              const items = withTime.slice();
              for (let i = 0; i < items.length; i += limit) {
                if (generation !== packsLoadGeneration.current) return;
                const chunk = items.slice(i, i + limit);
                await Promise.all(
                  chunk.map(async (p: any) => {
                    const key = p.path;
                    const c = cache[key];
                    if (
                      c &&
                      typeof c.size === "number" &&
                      Number(c.modTime || 0) === Number(p.modTime || 0)
                    ) {
                      setPacks((prev) =>
                        prev.map((it: any) =>
                          it.path === key ? { ...it, size: c.size } : it,
                        ),
                      );
                    } else {
                      let size = 0;
                      try {
                        if (
                          typeof (minecraft as any).GetPathSize === "function"
                        ) {
                          size = await (minecraft as any).GetPathSize(key);
                        }
                      } catch {}
                      if (generation !== packsLoadGeneration.current) return;
                      cache[key] = { modTime: p.modTime || 0, size };
                      setPacks((prev) =>
                        prev.map((it: any) =>
                          it.path === key ? { ...it, size } : it,
                        ),
                      );
                    }
                  }),
                );
                writeCache(cache);
              }
            })
            .catch(() => {});
        }
      } catch (e: any) {
        if (generation !== packsLoadGeneration.current) return;
        toast(t("contentpage.error_resolve_paths"), { description: String(e), variant: "danger" });
      } finally {
        if (!silent && generation === packsLoadGeneration.current) setLoading(false);
      }
    },
    [location?.state?.player, selectedPlayer, t],
  );

  React.useEffect(() => {
    setPacks([]);
    setSkinPackDirectories([]);
    refreshAll();
    if (selectedPlayer) {
      localStorage.setItem("content.selectedPlayer", selectedPlayer);
    }
    return () => { packsLoadGeneration.current++; };
  }, [refreshAll, selectedPlayer]);

  React.useEffect(() => {
    const name = currentVersionName || readCurrentVersionName();
    return subscribeSelectedPlayer(name, (next) => {
      playerWasChosen.current = true;
      setSelectedPlayer(next);
    });
  }, [currentVersionName]);

  const openTransferTargetModal = React.useCallback(async () => {
    if (!isSharedMode || transferring || selection.selectedCount === 0) return;

    const sourceVersionName = currentVersionName || readCurrentVersionName();
    if (!sourceVersionName) {
      toast(t("launcherpage.currentVersion_none") as string, {
        variant: "danger",
        timeout: 2000,
      });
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
            m.name !== sourceVersionName,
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

      await Promise.all(
        targets.map(async (target) => {
          try {
            const icon = await (GetVersionLogoDataUrl as any)?.(target.name);
            if (icon) target.icon = icon;
          } catch {}
        }),
      );

      setTransferTargets(targets);
      setSelectedTransferTargets(targets.length > 0 ? [targets[0].name] : []);
      transferTargetOnOpen();
    } catch (e) {
      toast("Error", {
        description: String(e),
        variant: "danger",
        timeout: 2000,
      });
    }
  }, [
    isSharedMode,
    transferring,
    selection.selectedCount,
    currentVersionName,
    t,
    transferTargetOnOpen,
    roots.packageType,
    roots.isPreview,
    roots.isIsolation,
  ]);

  const transferSelectedPacksToTargets = React.useCallback(async () => {
    if (transferring || !isSharedMode) return;

    const sourceVersionName = currentVersionName || readCurrentVersionName();
    if (!sourceVersionName) {
      toast(t("launcherpage.currentVersion_none") as string, {
        variant: "danger",
        timeout: 2000,
      });
      return;
    }

    const selectedPaths = selection.getSelectedKeys().filter(Boolean);
    const targetNames = selectedTransferTargets.filter(Boolean);
    if (selectedPaths.length === 0 || targetNames.length === 0) return;

    transferTargetOnClose();

    const packNameMap = new Map<string, string>(
      packs.map((pack: any) => {
        const path = String(pack?.path || "");
        const fallbackName = getPathBaseName(path);
        const displayName = String(pack?.name || fallbackName);
        return [path, displayName];
      }),
    );

    const succFiles: string[] = [];
    const errPairs: Array<{ name: string; err: string }> = [];

    try {
      setTransferring(true);
      setCurrentTransferItem("");

      for (const targetName of targetNames) {
        for (const packPath of selectedPaths) {
          const fallbackName = getPathBaseName(packPath);
          const packName = packNameMap.get(packPath) || fallbackName;
          const itemLabel = `${packName} -> ${targetName}`;
          setCurrentTransferItem(itemLabel);

          let err = await TransferPackToVersion(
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
              await new Promise<void>((resolve) => setTimeout(resolve, 0));
              dupOnOpen();
              const ok = await new Promise<boolean>((resolve) => {
                dupResolveRef.current = resolve;
              });
              if (ok) {
                err = await TransferPackToVersion(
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
        transferResultOnOpen();
      }
      if (succFiles.length > 0) {
        selection.clearSelection();
        await refreshAll(true);
      }
    } catch (e) {
      toast("Error", {
        description: String(e),
        variant: "danger",
        timeout: 2000,
      });
    } finally {
      setTransferring(false);
      setCurrentTransferItem("");
    }
  }, [
    transferring,
    isSharedMode,
    currentVersionName,
    t,
    selection,
    selectedTransferTargets,
    packs,
    transferTargetOnClose,
    transferResultOnOpen,
    refreshAll,
    dupOnOpen,
  ]);

  return (
    <PageContainer ref={scrollRef} className={LAYOUT.LIST_PAGE.PAGE}>
      <div className="w-full max-w-none shrink-0 flex flex-col gap-3">
        <ResourcePageHeader
          title={t("contentpage.skin_packs")}
          count={sort.filtered.length}
          actions={
            <>
              <ResourceSearchInput value={sort.query} onChange={sort.setQuery} />
              <ResourceSortDropdown
                sortKey={sort.sortKey}
                sortAsc={sort.sortAsc}
                onSortKeyChange={sort.setSortKey}
                onSortAscChange={sort.setSortAsc}
              />
              {skinPackDirectories.length > 1 ? (
                <Dropdown>
                  <Button
                    aria-label={t("common.open_folder")}
                    variant="secondary"
                    className={RESOURCE_ACTION_BUTTON_CLASS}
                  >
                    <FaFolderOpen />
                    {t("common.open")}
                  </Button>
                  <AdaptiveDropdownPopover className={COMPONENT_STYLES.dropdown.content}>
                    <Dropdown.Menu
                      aria-label={t("common.open_folder")}
                      onAction={(path) => void openDirectory(String(path))}
                    >
                      {skinPackDirectories.map((path) => {
                        const relative =
                          path.startsWith(roots.usersRoot + "/") ||
                          path.startsWith(roots.usersRoot + "\\");
                        const label = relative
                          ? path.slice(roots.usersRoot.length + 1)
                          : path;
                        return (
                          <Dropdown.Item key={path} id={path} textValue={label}>
                            <Label>{label}</Label>
                          </Dropdown.Item>
                        );
                      })}
                    </Dropdown.Menu>
                  </AdaptiveDropdownPopover>
                </Dropdown>
              ) : (
                <Button
                  aria-label={t("common.open_folder")}
                  onPress={() => void openDirectory(skinPackDirectories[0])}
                  isDisabled={!skinPackDirectories.length}
                  variant="secondary"
                  className={RESOURCE_ACTION_BUTTON_CLASS}
                >
                  <FaFolderOpen />
                  {t("common.open")}
                </Button>
              )}
              <ResourceSelectModeButton
                active={selection.isSelectMode}
                onPress={selection.toggleSelectMode}
              />
              <ResourceRefreshButton
                spinning={loading}
                isDisabled={loading}
                onPress={() => {
                  void refreshPackages({ markets: true });
                  refreshAll();
                }}
              />
            </>
          }
        />

        <SelectionBar
          hiddenSelectedCount={selection.hiddenSelectedCount}
        selectedCount={selection.selectedCount}
          totalCount={sort.filtered.length}
          onSelectAll={selection.selectAll}
          onDelete={delManyCfmOnOpen}
          isSelectMode={selection.isSelectMode}
          onTransfer={openTransferTargetModal}
          isTransferDisabled={
            !isSharedMode ||
            selection.selectedCount === 0 ||
            transferring
          }
        />

        <div className={cn(LAYOUT.LIST_PAGE.SCROLL, "pb-12")}>
        {loading ? (
          <div className="flex flex-col items-center justify-center py-20 gap-4">
            <Spinner size="lg" />
            <span className="text-muted dark:text-zinc-400">
              {t("common.loading")}
            </span>
          </div>
        ) : (
          <div className="flex flex-col gap-4">
            {sort.filtered.length ? (
              <div className="flex flex-col gap-3 pb-4">
                {sort.paginatedItems.map((p: any, idx: number) => (
                  <ContentResourceCard
                    key={`${p.path}-${idx}`}
                    testId="skin-pack-card"
                    content={{
                      kind: "skin",
                      path: p.path,
                      name: p.name || getPathBaseName(p.path),
                      description: p.description,
                      icon: p.iconDataUrl,
                    }}
                    selectMode={selection.isSelectMode}
                    selected={!!selection.selected[p.path]}
                    onToggleSelect={() => selection.toggleSelect(p.path)}
                    extraStats={[
                      { key: "size", icon: <FaHdd className="text-muted" />, value: formatBytes(p.size), title: t("resource.size") },
                      { key: "time", icon: <FaClock className="text-muted" />, value: formatDate(p.modTime), title: t("resource.modified") },
                      ...(p.version
                        ? [{ key: "version", icon: <FaTag className="text-muted" />, value: p.version, title: t("contentpage.version") }]
                        : []),
                    ]}
                    actions={
                      <div className="flex gap-2 opacity-0 group-hover:opacity-100 group-focus-within:opacity-100 transition-opacity">
                                <Tooltip>
                                  <Button
                                    isIconOnly
                        aria-label={t("common.open")}
                                    size="sm"
                                    variant={"secondary"}
                                    onClick={(event) => event.stopPropagation()}
                                    onPress={() => {
                                      openDirectory(p.path);
                                    }}
                                    className={cn(
                                      "rounded-full",
                                      "bg-surface-secondary hover:bg-surface-tertiary text-foreground dark:text-zinc-200",
                                    )}
                                  >
                                    <FaFolderOpen size={14} />
                                  </Button>
                                  <Tooltip.Content>
                                    {t("common.open")}
                                  </Tooltip.Content>
                                </Tooltip>
                                <Tooltip>
                                  <Button
                                    isIconOnly
                        aria-label={t("common.delete")}
                                    size="sm"
                                    variant={"danger-soft"}
                                    onClick={(event) => event.stopPropagation()}
                                    onPress={() => {
                                      if (uninstallInstead(p.path)) return;
                                      setActivePack(p);
                                      delCfmOnOpen();
                                    }}
                                    className={cn(
                                      "rounded-full",
                                      "bg-rose-50 hover:bg-rose-100 text-rose-500 dark:bg-rose-900/20 dark:hover:bg-rose-900/30",
                                    )}
                                  >
                                    <FaTrash size={14} />
                                  </Button>
                                  <Tooltip.Content>
                                    {t("common.delete")}
                                  </Tooltip.Content>
                                </Tooltip>

                      </div>
                    }
                  />
                ))}
              </div>
            ) : (
              <div className="flex flex-col items-center justify-center py-20 text-muted dark:text-zinc-500">
                <FaBox className="text-6xl mb-4 opacity-20" />
                <p>
                  {sort.query
                    ? t("common.no_results")
                    : t("contentpage.no_skin_packs")}
                </p>
              </div>
            )}
          </div>
        )}
        </div>

        {!loading && sort.totalPages > 1 && (
          <div className={LAYOUT.LIST_PAGE.FOOTER}>
            <PagePagination
              size="sm"
              pageCount={sort.totalPages}
              currentPage={sort.currentPage}
              onPageChange={sort.setCurrentPage}
            />
          </div>
        )}
      </div>

      <DeleteConfirmModal
        isOpen={delCfmOpen}
        onOpenChange={delCfmOnOpenChange}
        title={t("common.confirm_delete")}
        description={t("contentpage.delete_pack_confirm", {
          name: activePack?.name || activePack?.path,
        })}
        itemName={activePack?.name || activePack?.path}
        isPending={deletingOne}
        onConfirm={async () => {
          if (!activePack) return;
          const pos =
            scrollRef.current?.scrollTop ??
            (document.scrollingElement as any)?.scrollTop ??
            0;
          setDeletingOne(true);
          lastScrollTopRef.current = pos;
          restorePendingRef.current = true;
          try {
            const result = await DeletePack(currentVersionName, activePack.path);
            if (result) throw new Error(result);
            if (contentScopeRef.current === contentScope) refreshAll();
            toast(
              t("contentpage.deleted_name", {
                name: activePack.name,
              }),
              { variant: "success", timeout: 2000 },
            );
          } catch (err) {
            toast("Error", {
              description: String(err),
              variant: "danger",
              timeout: 2000,
            });
            throw err;
          } finally {
            setDeletingOne(false);
          }
        }}
      />

      <DeleteConfirmModal
        isOpen={delManyCfmOpen}
        onOpenChange={delManyCfmOnOpenChange}
        title={t("common.confirm_delete")}
        scopeLabel={t("contentpage.delete_scope", { instance: currentVersionName, player: selectedPlayer || t("contentpage.select_player") })}
        itemNames={packs.filter((item) => selection.selected[item.path]).map((item) => item.name || item.path)}
        confirmDisabled={selection.selectedCount === 0}
        description={t("contentpage.delete_selected_confirm", {
          count: Object.values(selection.selected).filter(Boolean).length,
        })}
        isPending={deletingMany}
        onConfirm={async () => {
          const targets = selection.getSelectedKeys();
    if (!targets.length) return false;
    setDeletingMany(true);
    try {
      return await deleteContentItems(targets, guard((path) => DeletePack(currentVersionName, path)), selection.retainSelection, () => refreshAll(), t, () => contentScopeRef.current === contentScope);
    } finally {
      setDeletingMany(false);
    }
        }}
      />

      <UnifiedModal
        isOpen={transferring}
        type="primary"
        title={t("contentpage.transfer_progress_title")}
        icon={<FaExchangeAlt className="w-6 h-6" />}
        isDismissable={false}
        showConfirmButton={false}
        showCancelButton={false}
      >
        <ModalProgress
          label={t("contentpage.transfer_progress_title")}
          description={<> {t("contentpage.transfer_progress_body")} </>}
          currentItem={currentTransferItem}
        />
      </UnifiedModal>

      <UnifiedModal
        size="wide"
        isOpen={transferTargetOpen}
        onOpenChange={(open) => {
          if (!open) transferTargetOnClose();
        }}
        type="primary"
        title={t("contentpage.transfer_resources_title")}
        confirmText={t("common.confirm")}
        cancelText={t("common.cancel")}
        showCancelButton
        onConfirm={() => void transferSelectedPacksToTargets()}
        onCancel={() => transferTargetOnClose()}
        confirmButtonProps={{
          isDisabled:
            selectedTransferTargets.length === 0 ||
            selection.selectedCount === 0 ||
            transferring,
        }}
      >
        <div className="flex flex-col gap-4">
          <ModalDescription>
            {t("contentpage.transfer_resources_body_simple")}
          </ModalDescription>

          {transferTargets.length > 0 ? (
            <Select
              placeholder={t("contentpage.transfer_target_placeholder")}
              value={Array.from(new Set(selectedTransferTargets))[0] ?? null}
              onChange={(keys) => {
                const selected = [keys].map(String);
                setSelectedTransferTargets(selected);
              }}
            >
              <Label>{t("mirror.target") || "Target Instance"}</Label>
              <Select.Trigger className={COMPONENT_STYLES.select.trigger}>
                <Select.Value />
                <Select.Indicator />
              </Select.Trigger>
              <AdaptiveSelectPopover
                className={COMPONENT_STYLES.select.popoverContent}
              >
                <ListBox
                  items={transferTargets}
                  className={COMPONENT_STYLES.select.listbox}
                >
                  {(item) => (
                    <ListBox.Item
                      key={item.name}
                      id={item.name}
                      textValue={item.name}
                    >
                      <Label>
                        <div className="flex gap-2 items-center">
                          <div className="w-8 h-8 rounded bg-surface-tertiary flex items-center justify-center overflow-hidden">
                            <img
                              src={
                                item.icon ||
                                DefaultAppIcon
                              }
                              alt="icon"
                              className="w-full h-full object-cover"
                              onError={(e) =>
                                (e.currentTarget.style.display = "none")
                              }
                            />
                          </div>
                          <div className="flex flex-col">
                            <span className="text-sm">{item.name}</span>
                            <span className="text-xs text-muted">
                              {item.gameVersion}
                            </span>
                          </div>
                        </div>
                      </Label>
                      <ListBox.ItemIndicator />
                    </ListBox.Item>
                  )}
                </ListBox>
              </AdaptiveSelectPopover>
            </Select>
          ) : (
            <div className="flex flex-col items-center justify-center py-8 text-muted dark:text-zinc-500">
              <FaExchangeAlt className="text-4xl mb-3 opacity-20" />
              <ModalDescription>{t("contentpage.transfer_no_targets")}</ModalDescription>
            </div>
          )}
        </div>
      </UnifiedModal>

      <ImportResultModal
        isOpen={transferResultOpen}
        onOpenChange={transferResultOnOpenChange}
        results={{ success: resultSuccess, failed: resultFailed }}
        onConfirm={() => {
          setResultSuccess([]);
          setResultFailed([]);
        }}
      />

      <UnifiedModal
        isOpen={dupOpen}
        onOpenChange={(open) => {
          if (!open) {
            dupOnClose();
            dupResolveRef.current?.(false);
          }
        }}
        type="warning"
        title={t("mods.overwrite_modal_title")}
        confirmText={t("common.confirm")}
        cancelText={t("common.cancel")}
        showCancelButton
        onConfirm={() => {
          dupResolveRef.current?.(true);
          dupOnClose();
        }}
        onCancel={() => {
          dupResolveRef.current?.(false);
          dupOnClose();
        }}
      >
        <ModalDescription>{t("mods.overwrite_modal_body")}</ModalDescription>
        {dupNameRef.current ? <ModalPanel className="font-mono">{dupNameRef.current}</ModalPanel> : null}
      </UnifiedModal>
      {uninstallModal}
    </PageContainer>
  );
}
