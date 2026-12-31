import DefaultAppIcon from "@/assets/images/appicon.png";
import { isContentTransferTarget } from "@/utils/content";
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

import { deleteContentItems } from "@/utils/contentDeletion";
import { DeleteConfirmModal } from "@/components/DeleteConfirmModal";
import { UnifiedModal } from "@/components/UnifiedModal";
import { useFreshResourcePackages } from "@/utils/resourcePackages";
import { useManagedContent } from "@/hooks/useManagedContent";
import { ContentResourceCard } from "@/components/resource/ContentResourceCard";
import {
  FaSync,
  FaFolderOpen,
  FaSortAmountDown,
  FaSortAmountUp,
  FaFilter,
  FaTrash,
  FaBox,
  FaCheckSquare,
  FaTimes,
  FaClock,
  FaHdd,
  FaTag,
  FaExchangeAlt
} from "react-icons/fa";
import {
  DeletePack,
  TransferPackToVersion,
} from "bindings/github.com/liteldev/LeviLauncher/internal/app/contentservice";
import { PackType } from "bindings/github.com/liteldev/LeviLauncher/internal/packages/models";
import {
  GetVersionLogoDataUrl,
  ListVersionMetas,
} from "bindings/github.com/liteldev/LeviLauncher/internal/app/versionservice";
import { readCurrentVersionName } from "@/utils/currentVersion";
import { usePackList, type ListedPack } from "@/hooks/usePackList";
import {
  RESOURCE_ACTION_BUTTON_CLASS,
  ResourcePageHeader,
  ResourceRefreshButton,
  ResourceSearchInput,
  ResourceSelectModeButton,
  ResourceSortDropdown,
} from "@/components/ResourcePageHeader";
import { PageContainer } from "@/components/PageContainer";
import { LAYOUT } from "@/constants/layout";
import { cn } from "@/utils/cn";
import { COMPONENT_STYLES } from "@/constants/componentStyles";
import { useScrollManager } from "@/hooks/useScrollManager";
import { useSelectionMode } from "@/hooks/useSelectionMode";
import { useContentSort } from "@/hooks/useContentSort";
import { formatBytes, formatDate } from "@/utils/formatting";
import { compareVersions } from "@/utils/version";
import { ImportResultModal } from "@/components/ImportResultModal";
import { SelectionBar } from "@/components/SelectionBar";
import { getPathBaseName } from "@/utils/fs";
import { stripMcText } from "@/utils/mcformat";

import { AdaptiveDropdownPopover, AdaptiveSelectPopover } from "@/components/AdaptivePopover";
const getNameFn = (p: ListedPack) => stripMcText(p.name || getPathBaseName(p.path));
const getTimeFn = (p: ListedPack) => p.modTime;
type TransferTargetVersion = {
  name: string;
  gameVersion: string;
  type: string;
  icon?: string;
};

export default function PackListPage({ kind }: { kind: "resource" | "behavior" }) {
  const { refresh: refreshPackages } = useFreshResourcePackages();
  const { uninstallInstead, guard, uninstallModal } = useManagedContent(() => void refreshAll());
  const { t } = useTranslation();
  const isResource = kind === "resource";
  const packType = isResource ? PackType.PackTypeResources : PackType.PackTypeBehavior;
  const { loading, currentVersionName, roots, packs, refreshAll } = usePackList(packType);
  const directory = isResource ? roots.resourcePacks : roots.behaviorPacks;
  const [activePack, setActivePack] = React.useState<ListedPack | null>(null);
  const activePackName = activePack?.name || (isResource ? activePack?.path : undefined);
  const deleteWarning = isResource ? t("contentpage.delete_warning") : undefined;

  const {
    isOpen: delOpen,
    open: delOnOpen,
    setOpen: delOnOpenChange,
  } = useOverlayState();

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
  const [transferResultSuccess, setTransferResultSuccess] = React.useState<
    string[]
  >([]);
  const [transferResultFailed, setTransferResultFailed] = React.useState<
    Array<{ name: string; err: string }>
  >([]);
  const dupResolveRef = React.useRef<((overwrite: boolean) => void) | null>(
    null,
  );
  const dupNameRef = React.useRef<string>("");

  const scrollRef = React.useRef<HTMLDivElement | null>(null);
  const sort = useContentSort(
    `content.${kind}.sort`,
    packs,
    getNameFn,
    getTimeFn,
  );
  useScrollManager(
    scrollRef,
    [packs],
    [sort.currentPage],
  );
  const contentScope = currentVersionName;
  const contentScopeRef = React.useRef(contentScope);
  contentScopeRef.current = contentScope;
  const selection = useSelectionMode(sort.filtered, (item) => item.path, currentVersionName, packs);

  const handleDelete = async () => {
    if (!activePack) return;
    setDeletingOne(true);
    try {
      const result = await DeletePack(currentVersionName, activePack.path);
      if (result) throw new Error(result);
      const message = isResource ? t("contentpage.deleted_name", { name: getNameFn(activePack) }) : t("common.success");
      toast(message, { variant: "success", timeout: 2000 });
      setActivePack(null);
      if (contentScopeRef.current === contentScope) void refreshAll(!isResource);
    } catch (e) {
      toast("Error", {
        description: String(e),
        variant: "danger",
        timeout: 2000,
      });
      throw e;
    } finally {
      setDeletingOne(false);
    }
  };

  const handleBatchDelete = async () => {
    const targets = selection.getSelectedKeys();
    if (!targets.length) return false;
    setDeletingMany(true);
    try {
      return await deleteContentItems(
        targets,
        guard((path) => DeletePack(currentVersionName, path)),
        selection.retainSelection,
        () => refreshAll(),
        t,
        () => contentScopeRef.current === contentScope,
      );
    } finally {
      setDeletingMany(false);
    }
  };

  const openTransferTargetModal = React.useCallback(async () => {
    if (transferring || selection.selectedCount === 0) return;

    const sourceVersionName = currentVersionName || readCurrentVersionName();
    if (!sourceVersionName) {
      toast(t("launcherpage.currentVersion_none") as string, {
        variant: "danger",
        timeout: 2000,
      });
      return;
    }

    try {
      const list = await ListVersionMetas();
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
            const icon = await GetVersionLogoDataUrl(target.name);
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
    currentVersionName,
    selection.selectedCount,
    t,
    transferring,
    transferTargetOnOpen,
    roots,
  ]);

  const transferSelectedPacksToTargets = React.useCallback(async () => {
    if (transferring) return;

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
      packs.map(pack => [pack.path, getNameFn(pack)]),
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
        setTransferResultSuccess(succFiles);
        setTransferResultFailed(errPairs);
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
    currentVersionName,
    selectedTransferTargets,
    selection,
    packs,
    t,
    transferring,
    refreshAll,
    transferTargetOnClose,
    transferResultOnOpen,
    dupOnOpen,
  ]);

  return (
    <PageContainer ref={scrollRef} className={LAYOUT.LIST_PAGE.PAGE}>
      <ResourcePageHeader
        title={isResource ? t("contentpage.resource_packs") : t("contentpage.behavior_packs")}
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
            <Button
              onPress={() => openDirectory(directory)}
              isDisabled={!directory}
              variant="secondary"
              className={RESOURCE_ACTION_BUTTON_CLASS}
            >
              <FaFolderOpen />
              {t("common.open")}
            </Button>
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
          selection.selectedCount === 0 || transferring
        }
      />

      <div className={LAYOUT.LIST_PAGE.SCROLL}>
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
            <div className="flex flex-col gap-3">
              {sort.paginatedItems.map((p, idx) => (
                <ContentResourceCard
                  key={`${p.path}-${idx}`}
                  testId="pack-card"
                  content={{
                    kind,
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
                                  delOnOpen();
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
                  : isResource ? t("contentpage.no_resource_packs") : t("contentpage.no_behavior_packs")}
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
      {/* Delete Confirmation Modal */}
      <DeleteConfirmModal
        isOpen={delOpen}
        onOpenChange={delOnOpenChange}
        title={t("common.confirm_delete")}
        description={t("contentpage.delete_pack_confirm", {
          name: activePackName || "",
        })}
        itemName={activePackName}
        warning={deleteWarning}
        isPending={deletingOne}
        onConfirm={handleDelete}
      />

      {/* Batch Delete Confirmation Modal */}
      <DeleteConfirmModal
        isOpen={delManyCfmOpen}
        onOpenChange={delManyCfmOnOpenChange}
        title={t("common.confirm_delete")}
        itemNames={packs.filter((item) => selection.selected[item.path]).map((item) => item.name || item.path)}
        confirmDisabled={selection.selectedCount === 0}
        description={t("contentpage.delete_selected_confirm", {
          count: selection.selectedCount,
        })}
        warning={deleteWarning}
        isPending={deletingMany}
        onConfirm={handleBatchDelete}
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
        results={{
          success: transferResultSuccess,
          failed: transferResultFailed,
        }}
        onConfirm={() => {
          setTransferResultSuccess([]);
          setTransferResultFailed([]);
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
