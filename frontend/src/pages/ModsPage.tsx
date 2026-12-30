import { ModalDescription, ModalAction, ModalNotice, ModalDetails } from "@/components/ModalPrimitives";
import {
  Button,
  Card,
  Checkbox,
  Chip,
  Dropdown,
  Input,
  InputGroup,
  Label, Spinner,
  Switch,
  TextField,
  Tooltip
} from "@heroui/react";

import React, { useMemo, useRef } from "react";

import { DeleteConfirmModal } from "@/components/DeleteConfirmModal";
import { ImportResultModal } from "@/components/ImportResultModal";
import { ModConfigModal } from "@/components/ModConfigModal";
import { useModConfigFiles } from "@/hooks/useModConfigFiles";
import { UnifiedModal } from "@/components/UnifiedModal";
import { useTranslation } from "react-i18next";
import {
  FaPuzzlePiece,
  FaTrash,
  FaEllipsisVertical,
  FaChevronUp,
  FaChevronDown,
  FaBan,
  FaCheck,
  FaPen,
  FaSliders,
} from "react-icons/fa6";
import {
  FaSync,
  FaSearch,
  FaTimes,
  FaInfoCircle,
} from "react-icons/fa";
import { ModListRow } from "@/components/ModListRow";
import { UpdateAllButton } from "@/components/UpdateAllButton";
import { LuDownload } from "react-icons/lu";
import { FiAlertTriangle } from "react-icons/fi";
import { FileDropOverlay } from "@/components/FileDropOverlay";
import { useFileDrag } from "@/hooks/useFileDrag";
import { useModsPage } from "@/hooks/useModsPage";
import { ImportResourceButton } from "@/components/ImportResourceButton";
import { ResourceImportModals } from "@/components/ResourceImportModals";
import type { PackageGroupItem, ModListItem } from "@/utils/modIntelligenceResolver";
import { resourceFromPackage } from "@/utils/resourceItem";
import {
  useFreshResourcePackages,
  useModResource,
} from "@/utils/resourcePackages";
import { PageHeader } from "@/components/PageHeader";
import { useOpenResource } from "@/components/resource/ResourceItemCard";
import { PageContainer } from "@/components/PageContainer";
import { LAYOUT } from "@/constants/layout";
import { cn } from "@/utils/cn";
import { displayPackageId } from "@/utils/modCatalog";
import { COMPONENT_STYLES } from "@/constants/componentStyles";

import { AdaptiveDropdownPopover } from "@/components/AdaptivePopover";
const resolvePackageChildrenSummary = (
  t: (key: string, opts?: Record<string, unknown>) => string,
  item: PackageGroupItem,
): string => {
  if (!item.childPreview) {
    return item.childLabels.join(", ");
  }
  if (item.extraChildrenCount <= 0) {
    return item.childPreview;
  }
  return t("mods.pkg_children_summary", {
    children: item.childPreview,
    count: item.extraChildrenCount,
  });
};

export const ModsPage: React.FC = () => {
  const { t } = useTranslation();
  const scrollRef = useRef<HTMLDivElement | null>(null);
  const isDragActive = useFileDrag(scrollRef as React.RefObject<HTMLElement>);
  const mp = useModsPage(t as any, scrollRef);
  const [dismissedWarning, setDismissedWarning] = React.useState("");
  React.useEffect(() => setDismissedWarning(""), [mp.currentVersionName, mp.pkgInfoWarning]);
  const ignoreAction = (state: ModListItem["pkgState"], busy: boolean) => {
    if (!state.canUpdate || state.sourceType !== "unique") return null;
    const ignored = mp.isIgnored(state);
    const label = t(ignored ? "mods.unignore_version" : "settings.body.version.ignore");
    return (
      <Dropdown.Item id="ignore-version" textValue={label} isDisabled={busy}
        onAction={() => mp.toggleIgnored(state)}>
        {ignored ? <FaCheck /> : <FaBan />}
        <Label>{label}</Label>
        <Dropdown.ItemIndicator />
      </Dropdown.Item>
    );
  };
  const [configOpen, setConfigOpen] = React.useState(false);
  const activeModFolder = mp.activeMod ? mp.resolveModFolder(mp.activeMod) : "";
  const configFiles = useModConfigFiles(
    mp.currentVersionName || "",
    activeModFolder,
    mp.infoOpen,
  );

  const visibleCount = mp.visibleItems.length;
  const allSelected = visibleCount > 0 && mp.selectedKeys.size === visibleCount;
  const indeterminate =
    mp.selectedKeys.size > 0 && mp.selectedKeys.size < visibleCount;

  const selectedCount = mp.selectedItems.length;

  const selectedCountLabel = useMemo(() => {
    return String(selectedCount);
  }, [selectedCount]);
  const {
    metaFor,
    packageFor,
    refresh: refreshPackages,
  } = useFreshResourcePackages();
  const openResource = useOpenResource();
  const modResource = useModResource();
  // packageGroupResource is a package of mods as its market describes it.
  const packageGroupResource = (group: PackageGroupItem) =>
    resourceFromPackage(
      packageFor(group.identifier) ?? {
        identifier: group.identifier,
        name: group.packageName,
        version: group.installedVersion,
        explicit: group.explicitInstalled,
        folders: group.folders,
        content: [],
        logo: "",
        description: "",
        tags: [],
      },
      metaFor(group.identifier),
    );

  return (
    <PageContainer
      ref={scrollRef}
      id="mods-drop-zone"
      {...({ "data-file-drop-target": true } as any)}
      className="relative min-h-0 gap-3 custom-scrollbar"
    >
      <FileDropOverlay isDragActive={isDragActive} text={t("import.drop_hint")} />

      <ResourceImportModals importer={mp.importer} />

      <ImportResultModal
        isOpen={mp.delOpen}
        onOpenChange={mp.delOnOpenChange}
        results={{ success: mp.resultSuccess, failed: mp.resultFailed }}
        titleDone={t("mods.action_result_title_done")}
        titlePartial={t("mods.action_result_title_partial")}
        titleFailed={t("mods.action_result_title_failed")}
        onConfirm={() => {
          mp.setErrorMsg("");
          mp.setErrorFile("");
          mp.setResultSuccess([]);
          mp.setResultFailed([]);
          mp.delOnClose();
        }}
      />

      <Card className={cn("shrink-0", LAYOUT.GLASS_CARD.BASE)}>
        <Card.Content className="p-6 flex flex-col gap-6">
          <PageHeader
            title={t("moddedcard.title")}
            description={
              <div className="flex items-center gap-2 min-w-0">
                <span className="truncate" title={mp.currentVersionName}>
                  {mp.currentVersionName || "No Version Selected"}
                </span>
                <Chip
                  size="sm"
                  variant="soft"
                  className="h-5 text-xs bg-surface-secondary shrink-0"
                >
                  <Chip.Label>{mp.visibleItems.length}</Chip.Label>
                </Chip>
              </div>
            }
            endContent={
              <div className="flex flex-wrap items-center justify-end gap-2">
                <TextField
                  aria-label={t("common.search_placeholder")}
                  className={cn(
                    "group",
                    COMPONENT_STYLES.input.mainWrapper,
                    "w-44 min-w-0 sm:w-48",
                  )}
                  value={mp.query}
                  onChange={mp.setQuery}
                >
                  <InputGroup
                    className={cn(
                      COMPONENT_STYLES.input.inputWrapper,
                      COMPONENT_STYLES.input.innerWrapper,
                      "h-8 rounded-full",
                    )}
                  >
                    <InputGroup.Prefix>
                      <FaSearch size={13} className="text-muted" />
                    </InputGroup.Prefix>
                    <InputGroup.Input
                      placeholder={t("common.search_placeholder")}
                      className={cn(COMPONENT_STYLES.input.input, "min-w-0 text-sm")}
                    />
                    <InputGroup.Suffix>
                      {mp.query && (
                        <button
                          type="button"
                          aria-label={t("audit.mods.clear_search")}
                          title={t("audit.mods.clear_search")}
                          onClick={() => mp.setQuery("")}
                        >
                          <FaTimes />
                        </button>
                      )}
                    </InputGroup.Suffix>
                  </InputGroup>
                </TextField>
                <ImportResourceButton
                  onImport={(paths) => mp.importer.importFromPaths(paths)}
                  isDisabled={mp.importing}
                />
                <Button
                  onPress={mp.openFolder}
                  variant={"secondary"}
                  className={"bg-surface-secondary "}
                >
                  {t("downloadmodal.open_folder")}
                </Button>
              </div>
            }
          />
        </Card.Content>
      </Card>

      {(mp.pkgInfoPending || (mp.pkgInfoWarning && mp.pkgInfoWarning !== dismissedWarning)) && (
        <div
          className={cn(
            "mx-2 shrink-0 rounded-2xl border px-3.5 py-2.5 flex items-start gap-3 launcher-material-blur",
            mp.pkgInfoWarning
              ? "border-amber-200/60 bg-amber-50/70 dark:border-amber-900/30 dark:bg-amber-900/10"
              : "border-brand-200/60 bg-brand-50/70 dark:border-brand-900/30 dark:bg-brand-900/10",
          )}
        >
          <div className="pt-0.5 shrink-0">
            {mp.pkgInfoWarning ? (
              <FiAlertTriangle className="text-amber-600 dark:text-amber-400" />
            ) : (
              <Spinner size="sm" color={"accent"} />
            )}
          </div>
          <div className="min-w-0">
            <p
              className={cn(
                "text-sm font-medium",
                mp.pkgInfoWarning
                  ? "text-amber-700 dark:text-amber-300"
                  : "text-brand-700 dark:text-brand-300",
              )}
            >
              {mp.pkgInfoWarning
                ? t("mods.pkg_sync_error")
                : t("mods.pkg_sync_loading")}
            </p>
            {mp.pkgInfoWarning && (
              <p className="mt-1 text-xs text-amber-700/80 dark:text-amber-300/80 font-mono break-all">
                {mp.pkgInfoWarning}
              </p>
            )}
          </div>
          {mp.pkgInfoWarning && (
            <Button isIconOnly size="sm" variant="ghost" className="ml-auto"
              aria-label={t("common.close")} onPress={() => setDismissedWarning(mp.pkgInfoWarning)}>
              <FaTimes />
            </Button>
          )}
        </div>
      )}

      <div className="flex shrink-0 flex-col">
        <div className="shrink-0 px-4 py-1 text-sm text-muted dark:text-zinc-400 font-semibold">
          {selectedCount > 0 ? (
            <div className="flex flex-wrap items-center gap-2">
              <div className="flex justify-center">
                <Checkbox
                  aria-label={t("common.select_all")}
                  isSelected={allSelected}
                  isIndeterminate={indeterminate}
                  onChange={mp.onSelectAll}
                  className={"group"}
                >
                  <Checkbox.Content>
                    <Checkbox.Control className={"after:bg-brand-500"}>
                      <Checkbox.Indicator />
                    </Checkbox.Control>
                    <span></span>
                  </Checkbox.Content>
                </Checkbox>
              </div>
              <Chip size="sm" variant="soft" className={"h-8 px-3"}>
                <Chip.Label>{selectedCountLabel}</Chip.Label>
              </Chip>
              <Button
                size="sm"
                onPress={mp.openBatchUpdateConfirm}
                variant={"secondary"}
                className={
                  "bg-brand-500/10 text-brand-600 dark:text-brand-400 h-8 min-w-0 px-3"
                }
              >
                {<FaSync />}
                {t("mods.action_update")}
              </Button>
              <Button
                size="sm"
                onPress={mp.handleBatchEnable}
                variant={"secondary"}
                className={
                  "bg-surface-secondary h-8 min-w-0 px-3"
                }
              >
                {<FaCheck />}
                {t("common.enable")}
              </Button>
              <Button
                size="sm"
                onPress={mp.handleBatchDisable}
                variant={"secondary"}
                className={
                  "bg-surface-secondary h-8 min-w-0 px-3"
                }
              >
                {<FaBan />}
                {t("common.disable")}
              </Button>
              <Button
                size="sm"
                onPress={mp.openBatchUninstallConfirm}
                variant={"danger-soft"}
                className={"bg-rose-500/10 text-danger h-8 min-w-0 px-3"}
              >
                {<FaTrash />}
                {t("mods.action_uninstall")}
              </Button>
            </div>
          ) : (
            <div className="flex flex-wrap items-center gap-3">
              <div className="flex justify-center">
                <Checkbox
                  aria-label={t("common.select_all")}
                  isSelected={allSelected}
                  isIndeterminate={indeterminate}
                  onChange={mp.onSelectAll}
                  className={"group"}
                >
                  <Checkbox.Content>
                    <Checkbox.Control className={"after:bg-brand-500"}>
                      <Checkbox.Indicator />
                    </Checkbox.Control>
                    <span></span>
                  </Checkbox.Content>
                </Checkbox>
              </div>
              <button
                type="button"
                className="min-w-0 cursor-pointer flex items-center gap-1 hover:text-foreground dark:hover:text-zinc-300 transition-colors select-none text-left"
                onClick={() => mp.handleSort("name")}
              >
                {t("mods.field_name")}{" "}
                {mp.sortConfig.key === "name" &&
                  (mp.sortConfig.direction === "asc" ? (
                    <FaChevronUp className="text-xs" />
                  ) : (
                    <FaChevronDown className="text-xs" />
                  ))}
              </button>
              <div className="flex flex-wrap items-center gap-x-3 gap-y-1 font-normal">
                <Checkbox
                  isSelected={mp.onlyEnabled}
                  onChange={mp.setOnlyEnabled}
                  className={cn("group", "m-0")}
                >
                  <Checkbox.Content>
                    <Checkbox.Control>
                      <Checkbox.Indicator />
                    </Checkbox.Control>
                    <span className={"text-muted dark:text-zinc-400"}>
                      {t("mods.only_enabled") as string}
                    </span>
                  </Checkbox.Content>
                </Checkbox>
                {(mp.allUpdatableCount > 0 || mp.onlyUpdatable) && (
                  <Checkbox
                    isSelected={mp.onlyUpdatable}
                    onChange={mp.setOnlyUpdatable}
                    className={cn("group", "m-0")}
                  >
                    <Checkbox.Content>
                      <Checkbox.Control>
                        <Checkbox.Indicator />
                      </Checkbox.Control>
                      <span
                        className="text-muted"
                      >
                        {t("mods.only_updatable")}
                      </span>
                    </Checkbox.Content>
                  </Checkbox>
                )}
              </div>
              <div className="ml-auto flex items-center gap-3">
                <UpdateAllButton count={mp.allUpdatableCount} task={mp.updateTask} onPress={mp.handleUpdateAll}/>
                <Tooltip>
                <Button isIconOnly size="sm" variant="ghost" aria-label={t("common.refresh")}
                  className="text-muted hover:text-foreground"
                  onPress={() => { setDismissedWarning(""); void refreshPackages({markets: true}); void mp.refreshAll(); }}
                  isDisabled={mp.loading}>
                  <FaSync className={mp.loading ? "animate-spin" : ""} size={14} />
                </Button>
                <Tooltip.Content>{t("common.refresh")}</Tooltip.Content>
                </Tooltip>
              </div>
            </div>
          )}
        </div>

        <div className="flex flex-col px-2">
          {!mp.currentVersionName ? (
            <div className="flex flex-col items-center justify-center min-h-40 text-muted gap-2">
              <FiAlertTriangle className="w-8 h-8 opacity-50" />
              <p>{t("launcherpage.currentVersion_none")}</p>
            </div>
          ) : mp.listHydrating ? (
            <div className="flex flex-col items-center justify-center min-h-40 text-muted gap-3">
              <Spinner size="lg" color={"accent"} />
              <p>{t("common.loading")}</p>
            </div>
          ) : mp.visibleItems.length === 0 ? (
            <div role="status" className="flex flex-col items-center justify-center min-h-40 text-muted gap-2">
              <FaPuzzlePiece className="w-8 h-8 opacity-50" />
              <p>
                {t(
                  mp.hasInstalledItems
                    ? "audit.mods.no_filtered_results"
                    : "moddedcard.content.none",
                )}
              </p>
              {mp.hasInstalledItems && (
                <Button
                  variant="secondary"
                  onPress={() => {
                    mp.setQuery("");
                    mp.setOnlyEnabled(false);
                    mp.setOnlyUpdatable(false);
                  }}
                >
                  {t("audit.mods.clear_filters")}
                </Button>
              )}
            </div>
          ) : (
            mp.visibleItems.map((item, idx) => {
              if (item.kind === "mod") {
                const modItem = item as ModListItem;
                const mod = modItem.mod;
                const folder = modItem.folder;
                const pkgState = modItem.pkgState;
                const updating = mp.isItemUpdating(modItem);
                const resource = modResource(mod, folder);
                const canOpenDetails =
                  Boolean(resource.packageId) && resource.source !== "unmanaged";

                return (
                  <ModListRow
                    key={item.key || `${mod.name}-${mod.version}-${idx}`}
                    item={resource}
                    version={mod.version}
                    nextVersion={pkgState.sourceType === "unique" && pkgState.canUpdate ? pkgState.targetVersion : undefined}
                    ignored={mp.isIgnored(pkgState)}
                    selected={mp.selectedKeys.has(item.key)}
                    onSelect={() => mp.onSelectionChange(item.key)}
                    onOpen={canOpenDetails ? () => openResource(resource) : undefined}
                    onFolder={() => mp.openModFolder(mod)}
                    busy={updating}
                    active={mp.isCurrentUpdate(modItem)}
                    enabled={!!mp.enabledByFolder.get(folder)}
                    onToggle={(value) => void mp.toggleModEnabled(folder, value)}
                    onUpdate={() => void mp.handleUpdateMod(mod)}
                    menu={
                        <Dropdown>
                          <Tooltip>
                            <Button
                              isIconOnly
                              size="sm"
                              variant={"ghost"}
                              className={"text-muted"}
                              aria-label={t("audit.mods.more_actions", {
                                name: mod.name,
                              })}
                            >
                              <FaEllipsisVertical />
                            </Button>
                            <Tooltip.Content>
                              {t("audit.mods.more_actions", { name: mod.name })}
                            </Tooltip.Content>
                          </Tooltip>
                          <AdaptiveDropdownPopover
                            className={COMPONENT_STYLES.dropdown.content}
                          >
                            <Dropdown.Menu aria-label="mod actions">
                              <Dropdown.Item
                                key="update"
                                isDisabled={
                                  pkgState.sourceType !== "unique" ||
                                  updating || !pkgState.canUpdate
                                }
                                id={"update"}
                                textValue={t("mods.action_update")}
                                onAction={() => void mp.handleUpdateMod(mod)}
                              >
                                {<FaSync />}
                                <Label>{t("mods.action_update")}</Label>
                                <Dropdown.ItemIndicator />
                              </Dropdown.Item>
                              {ignoreAction(pkgState, updating)}
                              <Dropdown.Item
                                key="edit"
                                id={"edit"}
                                textValue={t("common.edit")}
                                onAction={() => mp.openEditForMod(mod)}
                              >
                                {<FaPen />}
                                <Label>{t("common.edit")}</Label>
                                <Dropdown.ItemIndicator />
                              </Dropdown.Item>
                              <Dropdown.Item
                                key="details"
                                id={"details"}
                                textValue={t("common.details")}
                                onAction={() => mp.openDetails(mod)}
                              >
                                {<FaInfoCircle />}
                                <Label>{t("common.details")}</Label>
                                <Dropdown.ItemIndicator />
                              </Dropdown.Item>
                              <Dropdown.Item
                                key="uninstall"
                                id={"uninstall"}
                                textValue={t("mods.action_uninstall")}
                                onAction={() => mp.openDeleteForMod(mod)}
                                variant="danger"
                              >
                                {<FaTrash />}
                                <Label>{t("mods.action_uninstall")}</Label>
                                <Dropdown.ItemIndicator />
                              </Dropdown.Item>
                            </Dropdown.Menu>
                          </AdaptiveDropdownPopover>
                        </Dropdown>
                    }
                  />
                );
              }

              const pkgItem = item as PackageGroupItem;
              const pkgState = pkgItem.pkgState;
              const pkgUpdating = mp.isItemUpdating(pkgItem);
              const childrenSummary = resolvePackageChildrenSummary(
                t as any,
                pkgItem,
              );
              const resource = packageGroupResource(pkgItem);

              return (
                <ModListRow
                  key={item.key || `${pkgItem.identifier}-${idx}`}
                  item={resource}
                  version={pkgItem.installedVersion}
                  nextVersion={pkgState.canUpdate ? pkgState.targetVersion : undefined}
                  ignored={mp.isIgnored(pkgState)}
                  groupDetails={childrenSummary || displayPackageId(pkgItem.displayIdentifier)}
                  selected={mp.selectedKeys.has(item.key)}
                  onSelect={() => mp.onSelectionChange(item.key)}
                  onOpen={() => openResource(resource)}
                  onFolder={() => void mp.openPackageGroupFolder(pkgItem)}
                  busy={pkgUpdating}
                  active={mp.isCurrentUpdate(pkgItem)}
                  enabled={pkgItem.allEnabled}
                  onToggle={(value) => void mp.togglePackageGroupEnabled(pkgItem, value)}
                  onUpdate={() => void mp.handleUpdatePackageGroup(pkgItem)}
                  menu={
                      <Dropdown>
                        <Tooltip>
                          <Button
                            isIconOnly
                            size="sm"
                            variant={"ghost"}
                            className={"text-muted"}
                            aria-label={t("audit.mods.more_actions", {
                              name: pkgItem.packageName,
                            })}
                          >
                            <FaEllipsisVertical />
                          </Button>
                          <Tooltip.Content>
                            {t("audit.mods.more_actions", {
                              name: pkgItem.packageName,
                            })}
                          </Tooltip.Content>
                        </Tooltip>
                        <AdaptiveDropdownPopover
                          className={COMPONENT_STYLES.dropdown.content}
                        >
                          <Dropdown.Menu aria-label="package actions">
                            {mp.isPackageGroupPromotable(pkgItem) ? (
                              <Dropdown.Item
                                key="promote"
                                id={"promote"}
                                textValue={t("mods.action_promote_install")}
                                onAction={() =>
                                  void mp.handlePromotePackageGroup(pkgItem)
                                }
                              >
                                {<LuDownload />}
                                <Label>{t("mods.action_promote_install")}</Label>
                                <Dropdown.ItemIndicator />
                              </Dropdown.Item>
                            ) : null}
                            <Dropdown.Item
                              key="update"
                              isDisabled={pkgUpdating || !pkgState.canUpdate}
                              id={"update"}
                              textValue={t("mods.action_update")}
                              onAction={() =>
                                void mp.handleUpdatePackageGroup(pkgItem)
                              }
                            >
                              {<FaSync />}
                              <Label>{t("mods.action_update")}</Label>
                              <Dropdown.ItemIndicator />
                            </Dropdown.Item>
                            {ignoreAction(pkgState, pkgUpdating)}
                              <Dropdown.Item
                              key="openPackage"
                              id={"openPackage"}
                              textValue={t("mods.pkg_open_package")}
                              onAction={() =>
                                mp.openPackageDetails(pkgItem.identifier)
                              }
                            >
                              {<FaInfoCircle />}
                              <Label>{t("mods.pkg_open_package")}</Label>
                              <Dropdown.ItemIndicator />
                            </Dropdown.Item>
                            <Dropdown.Item
                              key="uninstall"
                              id={"uninstall"}
                              textValue={t("mods.action_uninstall")}
                              onAction={() =>
                                void mp.openDeleteForPackageGroup(pkgItem)
                              }
                              variant="danger"
                            >
                              {<FaTrash />}
                              <Label>{t("mods.action_uninstall")}</Label>
                              <Dropdown.ItemIndicator />
                            </Dropdown.Item>
                          </Dropdown.Menu>
                        </AdaptiveDropdownPopover>
                      </Dropdown>
                  }
                />
              );
            })
          )}
        </div>
      </div>

      <UnifiedModal
        size="wide"
        isOpen={mp.infoOpen}
        onOpenChange={mp.infoOnOpenChange}
        title={t("mods.details_title")}
        type="primary"
        icon={<FaPuzzlePiece className="w-6 h-6" />}
        showConfirmButton={false}
        showCancelButton
        cancelText={t("common.close")}
        onCancel={() => mp.infoOnClose()}
        footer={
          <>
            <ModalAction onPress={() => mp.infoOnClose()} variant="secondary">
              {t("common.cancel")}
            </ModalAction>
            {configFiles.length > 0 ? (
              <ModalAction
                onPress={() => setConfigOpen(true)}
                variant={"secondary"}
              >
                <FaSliders />
                {t("mods.action_configure")}
              </ModalAction>
            ) : null}
            <ModalAction
              onPress={() => {
                if (!mp.activeMod) return;
                mp.openEditForMod(mp.activeMod);
              }}
              isDisabled={!mp.activeMod}
              variant={"secondary"}
            >
              {t("common.edit")}
            </ModalAction>
            <ModalAction
              onPress={() => {
                if (!mp.activeMod) return;
                void mp.handleUpdateMod(mp.activeMod);
              }}
              isDisabled={
                !mp.activeMod ||
                mp.getModPackageState(mp.activeMod).sourceType !== "unique" ||
                !mp.getModPackageState(mp.activeMod).canUpdate
              }
              variant={"secondary"}
            >
              {t("mods.action_update")}
            </ModalAction>
            <ModalAction onPress={mp.delCfmOnOpen} variant={"danger"}>
              {t("mods.action_uninstall")}
            </ModalAction>
          </>
        }
      >
        {mp.activeMod ? (
          <div className="space-y-2 text-sm dark:text-zinc-200">
            <ModalDetails items={[
              { label: t("mods.field_name"), value: mp.activeMod.name, fullWidth: true },
              { label: t("mods.field_version"), value: mp.activeMod.version || "-", mono: true },
              { label: t("mods.field_type"), value: mp.activeMod.type || "-" },
              { label: t("mods.field_entry"), value: mp.activeMod.entry || "-", mono: true, fullWidth: true },
              ...(mp.activeMod.author ? [{ label: t("mods.field_author"), value: mp.activeMod.author }] : []),
              { label: t("mods.action_update"), value: (() => {
                const state = mp.getModPackageState(mp.activeMod);
                if (state.sourceType !== "unique") return t("mods.no_update_source");
                if (!state.canUpdate) return t("mods.update_latest");
                return t("mods.update_available", { version: state.targetVersion });
              })() },
            ]} />
            <div className="pt-2">
              <div className="flex items-center justify-between">
                <div className="flex items-center gap-2">
                  <span className="text-muted dark:text-zinc-400">
                    {t("mods.toggle_label")}
                  </span>
                  <Chip
                    size="sm"
                    variant="soft"
                    color={
                      mp.enabledByFolder.get(mp.resolveModFolder(mp.activeMod!))
                        ? "success"
                        : "warning"
                    }
                  >
                    <Chip.Label>
                      {mp.enabledByFolder.get(
                        mp.resolveModFolder(mp.activeMod!),
                      )
                        ? (t("mods.toggle_on") as string)
                        : (t("mods.toggle_off") as string)}
                    </Chip.Label>
                  </Chip>
                </div>
                <Switch
                  isSelected={
                    !!mp.enabledByFolder.get(mp.resolveModFolder(mp.activeMod!))
                  }
                  aria-label={t("mods.toggle_label") as string}
                  onChange={(value: boolean) =>
                    mp.toggleModEnabled(
                      mp.resolveModFolder(mp.activeMod!),
                      value,
                    )
                  }
                  className={"group"}
                >
                  <Switch.Content>
                    <Switch.Control
                      className={"group-data-[selected]:bg-brand-500"}
                    >
                      <Switch.Thumb></Switch.Thumb>
                    </Switch.Control>
                    <span></span>
                  </Switch.Content>
                </Switch>
              </div>
              <div className="text-muted dark:text-zinc-400 text-xs mt-1">
                {mp.enabledByFolder.get(mp.resolveModFolder(mp.activeMod!))
                  ? (t("mods.toggle_desc_on") as string)
                  : (t("mods.toggle_desc_off") as string)}
              </div>
            </div>
          </div>
        ) : null}
      </UnifiedModal>

      <ModConfigModal
        isOpen={configOpen && mp.infoOpen && !!mp.activeMod}
        onOpenChange={setConfigOpen}
        instance={mp.currentVersionName || ""}
        folder={activeModFolder}
        modName={mp.activeMod?.name || ""}
        files={configFiles}
      />
      <UnifiedModal
        size="wide"
        isOpen={mp.editOpen}
        onOpenChange={mp.editOnOpenChange}
        title={t("common.edit")}
        type="primary"
        icon={<FaPen className="w-5 h-5" />}

        showCancelButton
        confirmText={t("common.save")}
        cancelText={t("common.cancel")}
        onCancel={mp.editOnClose}
        onConfirm={() => void mp.handleSaveModEdit()}
        confirmButtonProps={{
          isPending: mp.editSaving,
          isDisabled: !mp.editFormValid,
        }}
        cancelButtonProps={{ isDisabled: mp.editSaving }}
      >
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <TextField
            isRequired={true}
            isInvalid={mp.editName.trim().length === 0}
            className={cn("group sm:col-span-2", COMPONENT_STYLES.input.mainWrapper)}
            value={mp.editName}
            onChange={mp.setEditName}
          >
            <Label className={COMPONENT_STYLES.input.label}>
              {t("mods.field_name") as string}
            </Label>
            <Input
              autoFocus
              className={cn(
                COMPONENT_STYLES.input.inputWrapper,
                COMPONENT_STYLES.input.input,
                "min-h-8 text-sm",
              )}
            />
          </TextField>
          <TextField
            className={cn("group", COMPONENT_STYLES.input.mainWrapper)}
            value={mp.editVersion}
            onChange={mp.setEditVersion}
          >
            <Label className={COMPONENT_STYLES.input.label}>
              {t("mods.field_version") as string}
            </Label>
            <Input
              className={cn(
                COMPONENT_STYLES.input.inputWrapper,
                COMPONENT_STYLES.input.input,
                "min-h-8 text-sm",
              )}
            />
          </TextField>
          <TextField
            className={cn("group", COMPONENT_STYLES.input.mainWrapper)}
            value={mp.editType}
            onChange={mp.setEditType}
          >
            <Label className={COMPONENT_STYLES.input.label}>
              {t("mods.field_type") as string}
            </Label>
            <Input
              className={cn(
                COMPONENT_STYLES.input.inputWrapper,
                COMPONENT_STYLES.input.input,
                "min-h-8 text-sm",
              )}
            />
          </TextField>
          <TextField
            className={cn("group sm:col-span-2", COMPONENT_STYLES.input.mainWrapper)}
            value={mp.editEntry}
            onChange={mp.setEditEntry}
          >
            <Label className={COMPONENT_STYLES.input.label}>
              {t("mods.field_entry") as string}
            </Label>
            <Input
              className={cn(
                COMPONENT_STYLES.input.inputWrapper,
                COMPONENT_STYLES.input.input,
                "min-h-8 text-sm",
              )}
            />
          </TextField>
          <TextField
            className={cn("group", COMPONENT_STYLES.input.mainWrapper)}
            value={mp.editAuthor}
            onChange={mp.setEditAuthor}
          >
            <Label className={COMPONENT_STYLES.input.label}>
              {t("mods.field_author") as string}
            </Label>
            <Input
              className={cn(
                COMPONENT_STYLES.input.inputWrapper,
                COMPONENT_STYLES.input.input,
                "min-h-8 text-sm",
              )}
            />
          </TextField>
        </div>
      </UnifiedModal>

      <DeleteConfirmModal
        isOpen={mp.delCfmOpen}
        onOpenChange={mp.delCfmOnOpenChange}
        onConfirm={mp.handleDeleteCurrentTarget}
        title={t("mods.action_uninstall")}
        description={t("mods.confirm_delete_body", {
          type: t("mods.action_uninstall"),
        })}
        itemName={mp.activeDeleteName}
        isPending={mp.deleting}
        confirmDisabled={mp.activeDeleteBlocked}
        warning={mp.activeDeleteWarning}
      />

      <UnifiedModal
        isOpen={mp.demotedWarningOpen}
        onOpenChange={mp.demotedWarningOnOpenChange}
        title={t("common.tip")}
        type="warning"
        confirmText={t("common.confirm")}
        showCancelButton={false}
        onConfirm={mp.closeDemotedWarning}
      >
        <ModalDescription className="whitespace-pre-wrap">
          {t("errors.ERR_PKG_DEMOTED_TO_DEPENDENCY")}
        </ModalDescription>
        {mp.demotedWarningNames.length > 0 ? (
          <ModalNotice tone="warning" className="whitespace-pre-wrap break-all font-mono">
            {mp.demotedWarningNames.join("\n")}
          </ModalNotice>
        ) : null}
      </UnifiedModal>

      <UnifiedModal
        isOpen={mp.actionConfirmOpen}
        onOpenChange={mp.actionConfirmOnOpenChange}
        title={mp.actionConfirmTitle}
        type="primary"
        showCancelButton
        confirmText={t("common.confirm")}
        cancelText={t("common.cancel")}
        onCancel={mp.actionConfirmOnClose}
        onConfirm={() => void mp.confirmPendingAction()}
        confirmButtonProps={{ isPending: mp.actionConfirming }}
        cancelButtonProps={{ isDisabled: mp.actionConfirming }}
      >
        <ModalDescription className="whitespace-pre-wrap">
          {mp.actionConfirmBody}
        </ModalDescription>
      </UnifiedModal>

      <UnifiedModal
        isOpen={mp.batchUpdateOpen}
        onOpenChange={mp.batchUpdateOnOpenChange}
        title={t("mods.batch_update_title")}
        type="primary"
        showCancelButton
        confirmText={t("common.confirm")}
        cancelText={t("common.cancel")}
        onCancel={mp.batchUpdateOnClose}
        onConfirm={() => void mp.handleBatchUpdate()}
        confirmButtonProps={{ isPending: mp.batchUpdating }}
        cancelButtonProps={{ isDisabled: mp.batchUpdating }}
      >
        <ModalDescription className="whitespace-pre-wrap">
          {t("mods.batch_update_body", {
            selected: mp.selectedItems.length,
            updatable: mp.selectedUpdatableCount,
          })}
        </ModalDescription>
      </UnifiedModal>

      <UnifiedModal
        isOpen={mp.batchUninstallOpen}
        onOpenChange={mp.batchUninstallOnOpenChange}
        title={t("mods.batch_uninstall_title")}
        type="error"
        showCancelButton
        confirmText={t("common.confirm")}
        cancelText={t("common.cancel")}
        onCancel={mp.batchUninstallOnClose}
        onConfirm={() => void mp.handleBatchUninstall()}
        confirmButtonProps={{ isPending: mp.batchUninstalling, variant: "danger" }}
        cancelButtonProps={{ isDisabled: mp.batchUninstalling }}
      >
        <ModalDescription className="whitespace-pre-wrap">
          {t("mods.batch_uninstall_body", {
            count: mp.selectedItems.length,
          })}
        </ModalDescription>
      </UnifiedModal>
    </PageContainer>
  );
};

export default ModsPage;
