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
  Tabs,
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
  FaFilter,
  FaTimes,
  FaFolderOpen,
  FaInfoCircle,
} from "react-icons/fa";
import { LuDownload } from "react-icons/lu";
import { FiAlertTriangle } from "react-icons/fi";
import { FileDropOverlay } from "@/components/FileDropOverlay";
import { useFileDrag } from "@/hooks/useFileDrag";
import { useModsPage } from "@/hooks/useModsPage";
import { ImportResourceButton } from "@/components/ImportResourceButton";
import { ResourceImportModals } from "@/components/ResourceImportModals";
import type { PackageGroupItem, ModListItem } from "@/utils/modIntelligenceResolver";
import { PageHeader } from "@/components/PageHeader";
import {
  ResourceItemCard,
  useOpenResource,
} from "@/components/resource/ResourceItemCard";
import { resourceFromMod, resourceFromPackage } from "@/utils/resourceItem";
import {
  type InstalledPackageInfo,
  useFreshResourcePackages,
} from "@/utils/resourcePackages";
import type { ModInfo } from "bindings/github.com/liteldev/LeviLauncher/internal/types/models";
import { PageContainer } from "@/components/PageContainer";
import { LAYOUT } from "@/constants/layout";
import { cn } from "@/utils/cn";
import { COMPONENT_STYLES } from "@/constants/componentStyles";

import { AdaptiveDropdownPopover } from "@/components/AdaptivePopover";
import { BalancedTabList } from "@/components/BalancedTabList";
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
    packages: installedPackages,
    metaFor,
    packageFor,
    refresh: refreshPackages,
  } = useFreshResourcePackages();
  const openResource = useOpenResource();
  // packageByFolder is the package that installed each mod folder.
  const packageByFolder = useMemo(() => {
    const map = new Map<string, InstalledPackageInfo>();
    for (const pkg of installedPackages) {
      for (const folder of pkg.folders) map.set(folder.toLowerCase(), pkg);
    }
    return map;
  }, [installedPackages]);
  // modResource is a mod as the market of its package describes it, else
  // as its manifest does.
  const modResource = (mod: ModInfo, folder: string) => {
    const pkg = packageByFolder.get(String(folder || "").toLowerCase());
    return resourceFromMod(
      {
        folder,
        name: mod.name,
        author: mod.author,
        version: mod.version,
        entry: mod.entry,
        type: mod.type,
      },
      pkg,
      pkg ? metaFor(pkg.identifier) : undefined,
    );
  };
  const openModResource = (mod: ModInfo, folder: string) =>
    openResource(modResource(mod, folder));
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
      className="relative"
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
              <div className="flex items-center gap-2">
                <span>{mp.currentVersionName || "No Version Selected"}</span>
                {mp.modsInfo.length > 0 && (
                  <Chip
                    size="sm"
                    variant="soft"
                    className={
                      "h-5 text-xs bg-surface-secondary "
                    }
                  >
                    <Chip.Label>{mp.modsInfo.length}</Chip.Label>
                  </Chip>
                )}
              </div>
            }
            endContent={
              <>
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
              </>
            }
          />
        </Card.Content>
      </Card>

      <div className="flex flex-col gap-3 px-2">
        <div className="flex flex-col sm:flex-row items-center gap-3">
          <TextField
            aria-label={t("common.search_placeholder")}
            className={cn(
              "group",
              COMPONENT_STYLES.input.mainWrapper,
              "w-full sm:max-w-xs",
            )}
            value={mp.query}
            onChange={mp.setQuery}
          >
            <InputGroup
              className={cn(
                COMPONENT_STYLES.input.inputWrapper,
                COMPONENT_STYLES.input.innerWrapper,
                "rounded-full",
              )}
            >
              <InputGroup.Prefix>
                {<FaFilter className="text-muted" />}
              </InputGroup.Prefix>
              <InputGroup.Input
                placeholder={t("common.search_placeholder")}
                className={COMPONENT_STYLES.input.input}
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
          <div className="w-px h-6 bg-surface-tertiary dark:bg-surface/10 hidden sm:block" />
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
        </div>

        <Tabs
          selectedKey={mp.tabKey}
          onSelectionChange={(key) => mp.setTabKey(key as any)}
          variant="primary"
        >
          <Tabs.ListContainer>
            <BalancedTabList
              aria-label={"Mods Tabs"}
              className={COMPONENT_STYLES.tabs.tabList}
            >
              <Tabs.Tab
                key="all"
                id={"all"}
                className={COMPONENT_STYLES.tabs.tabContent}
              >
                {t("mods.tab_all") as string}
                <Tabs.Indicator className={COMPONENT_STYLES.tabs.cursor} />
              </Tabs.Tab>
              <Tabs.Tab
                key="normal"
                id={"normal"}
                className={COMPONENT_STYLES.tabs.tabContent}
              >
                {t("mods.tab_normal") as string}
                <Tabs.Indicator className={COMPONENT_STYLES.tabs.cursor} />
              </Tabs.Tab>
              <Tabs.Tab
                key="packages"
                id={"packages"}
                className={COMPONENT_STYLES.tabs.tabContent}
              >
                {t("mods.tab_packages") as string}
                <Tabs.Indicator className={COMPONENT_STYLES.tabs.cursor} />
              </Tabs.Tab>
            </BalancedTabList>
          </Tabs.ListContainer>
        </Tabs>

        {(mp.pkgInfoPending || mp.pkgInfoWarning) && (
          <div
            className={cn(
              "rounded-2xl border px-4 py-3 flex items-start gap-3 launcher-material-blur",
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
          </div>
        )}
      </div>

      <div className="flex-1 overflow-hidden flex flex-col">
        <div className="px-4 py-2 text-sm text-muted dark:text-zinc-400 font-semibold">
          {selectedCount > 0 ? (
            <div className="flex items-center gap-3 animate-in fade-in slide-in-from-left-2 duration-200">
              <div className="w-8 flex justify-center">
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
            <div className="flex items-center gap-3">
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
              <div className="ml-auto">
                <button
                  className="flex items-center gap-1.5 text-xs hover:text-foreground dark:hover:text-zinc-300 transition-colors"
                  onClick={() => {
                    void refreshPackages({ markets: true });
                    mp.refreshAll();
                  }}
                  disabled={mp.loading}
                >
                  <FaSync className={mp.loading ? "animate-spin" : ""} />
                  {t("common.refresh")}
                </button>
              </div>
            </div>
          )}
        </div>

        <div className="flex-1 overflow-y-auto p-2 custom-scrollbar flex flex-col gap-2">
          {!mp.currentVersionName ? (
            <div className="flex flex-col items-center justify-center h-full text-muted gap-2">
              <FiAlertTriangle className="w-8 h-8 opacity-50" />
              <p>{t("launcherpage.currentVersion_none")}</p>
            </div>
          ) : mp.listHydrating ? (
            <div className="flex flex-col items-center justify-center h-full text-muted gap-3">
              <Spinner size="lg" color={"accent"} />
              <p>{t("common.loading")}</p>
            </div>
          ) : mp.visibleItems.length === 0 ? (
            <div role="status" className="flex flex-col items-center justify-center h-full text-muted gap-2">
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
                    mp.setTabKey("all");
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

                return (
                  <ResourceItemCard
                    key={item.key || `${mod.name}-${mod.version}-${idx}`}
                    testId="mod-card"
                    item={modResource(mod, folder)}
                    onOpen={() => openModResource(mod, folder)}
                    selected={mp.selectedKeys.has(item.key)}
                    leading={
                      <Checkbox
                        aria-label={`${t("common.select_mode")}: ${item.key}`}
                        isSelected={mp.selectedKeys.has(item.key)}
                        onChange={() => mp.onSelectionChange(item.key)}
                        className={"group"}
                      >
                        <Checkbox.Content>
                          <Checkbox.Control>
                            <Checkbox.Indicator />
                          </Checkbox.Control>
                          <span></span>
                        </Checkbox.Content>
                      </Checkbox>
                    }
                    badges={
                      <div className="flex items-center gap-1">
                        <div className="text-foreground dark:text-zinc-300 truncate text-sm">
                          {mod.version || "-"}
                        </div>
                        {pkgState.sourceType === "unique" ? (
                          <div className="mt-1">
                            {pkgState.canUpdate ? (
                              <Chip size="sm" variant="soft" color={"success"}>
                                <Chip.Label>
                                  {t("mods.update_available", {
                                    version: pkgState.targetVersion,
                                  })}
                                </Chip.Label>
                              </Chip>
                            ) : (
                              <Chip size="sm" variant="soft">
                                <Chip.Label>{t("mods.update_latest")}</Chip.Label>
                              </Chip>
                            )}
                          </div>
                        ) : null}
                      </div>
                    }
                    actions={
                      <div className="flex items-center gap-2">
                        {pkgState.sourceType === "unique" &&
                        pkgState.canUpdate ? (
                          <Button
                            isIconOnly
                            size="sm"
                            onPress={() => void mp.handleUpdateMod(mod)}
                            aria-label={t("mods.action_update") as string}
                            variant={"ghost"}
                            className={"text-brand-600 dark:text-brand-400"}
                          >
                            <LuDownload />
                          </Button>
                        ) : null}
                        <Switch
                          size="sm"
                          isSelected={!!mp.enabledByFolder.get(folder)}
                          aria-label={t("mods.toggle_label") as string}
                          onChange={(value: boolean) => {
                            mp.toggleModEnabled(folder, value);
                          }}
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
                              <Dropdown.Item
                                key="update"
                                isDisabled={
                                  pkgState.sourceType !== "unique" ||
                                  !pkgState.canUpdate
                                }
                                id={"update"}
                                textValue={t("mods.action_update")}
                                onAction={() => void mp.handleUpdateMod(mod)}
                              >
                                {<FaSync />}
                                <Label>{t("mods.action_update")}</Label>
                                <Dropdown.ItemIndicator />
                              </Dropdown.Item>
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
                                key="folder"
                                id={"folder"}
                                textValue={t("common.open_folder")}
                                onAction={() => mp.openModFolder(mod)}
                              >
                                {<FaFolderOpen />}
                                <Label>{t("common.open_folder")}</Label>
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
                            </Dropdown.Menu>
                          </AdaptiveDropdownPopover>
                        </Dropdown>
                      </div>
                    }
                  />
                );
              }

              const pkgItem = item as PackageGroupItem;
              const pkgState = pkgItem.pkgState;
              const childrenSummary = resolvePackageChildrenSummary(
                t as any,
                pkgItem,
              );

              return (
                <ResourceItemCard
                  key={item.key || `${pkgItem.identifier}-${idx}`}
                  testId="mod-package-card"
                  item={packageGroupResource(pkgItem)}
                  onOpen={() => openResource(packageGroupResource(pkgItem))}
                  selected={mp.selectedKeys.has(item.key)}
                  leading={
                    <Checkbox
                      aria-label={`${t("common.select_mode")}: ${item.key}`}
                      isSelected={mp.selectedKeys.has(item.key)}
                      onChange={() => mp.onSelectionChange(item.key)}
                      className={"group"}
                    >
                      <Checkbox.Content>
                        <Checkbox.Control>
                          <Checkbox.Indicator />
                        </Checkbox.Control>
                        <span></span>
                      </Checkbox.Content>
                    </Checkbox>
                  }
                  badges={
                    <div className="flex items-center gap-1">
                      <div className="text-foreground dark:text-zinc-300 truncate text-sm">
                        {pkgItem.installedVersion || "-"}
                      </div>
                      <div className="mt-1">
                        {pkgState.canUpdate ? (
                          <Chip size="sm" variant="soft" color={"success"}>
                            <Chip.Label>
                              {t("mods.update_available", {
                                version: pkgState.targetVersion,
                              })}
                            </Chip.Label>
                          </Chip>
                        ) : (
                          <Chip size="sm" variant="soft">
                            <Chip.Label>{t("mods.update_latest")}</Chip.Label>
                          </Chip>
                        )}
                      </div>
                    </div>
                  }
                  footer={
                    <div className="text-xs text-muted dark:text-zinc-400 truncate">
                      <span className="font-mono">{pkgItem.displayIdentifier}</span>
                      {childrenSummary ? <span> · {childrenSummary}</span> : null}
                    </div>
                  }
                  actions={
                    <div className="flex items-center gap-2">
                      {pkgState.canUpdate ? (
                        <Button
                          isIconOnly
                          size="sm"
                          onPress={() => void mp.handleUpdatePackageGroup(pkgItem)}
                          aria-label={t("mods.action_update") as string}
                          variant={"ghost"}
                          className={"text-brand-600 dark:text-brand-400"}
                        >
                          <LuDownload />
                        </Button>
                      ) : null}
                      <Switch
                        size="sm"
                        isSelected={pkgItem.allEnabled}
                        aria-label={t("mods.toggle_label") as string}
                        onChange={(value: boolean) => {
                          void mp.togglePackageGroupEnabled(pkgItem, value);
                        }}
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
                              isDisabled={!pkgState.canUpdate}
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
                            <Dropdown.Item
                              key="openPackage"
                              id={"openPackage"}
                              textValue={t("mods.pkg_open_package")}
                              onAction={() =>
                                mp.openPackageDetails(
                                  pkgItem.displayIdentifier || pkgItem.identifier,
                                )
                              }
                            >
                              {<FaInfoCircle />}
                              <Label>{t("mods.pkg_open_package")}</Label>
                              <Dropdown.ItemIndicator />
                            </Dropdown.Item>
                          </Dropdown.Menu>
                        </AdaptiveDropdownPopover>
                      </Dropdown>
                    </div>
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
