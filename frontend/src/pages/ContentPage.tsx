import DefaultAppIcon from "@/assets/images/appicon.png";
import { openDirectory } from "@/utils/explorer";
import { ModalDescription, ModalPanel, ModalProgress } from "@/components/ModalPrimitives";
import {
  Button,
  Card,
  Dropdown,
  Label,
  ListBox, Select,
  Tooltip,
  toast,
} from "@heroui/react";

import React from "react";
import { useTranslation } from "react-i18next";

import { Dialogs } from "@wailsio/runtime";
import { UnifiedModal } from "@/components/UnifiedModal";
import { ImportResultModal } from "@/components/ImportResultModal";
import { motion } from "framer-motion";
import {
  FaFolderOpen,
  FaSync,
  FaExchangeAlt,
} from "react-icons/fa";
import { resolvePlayerDisplayName } from "@/utils/content";
import { FiUploadCloud } from "react-icons/fi";
import { PageHeader } from "@/components/PageHeader";
import { PageContainer } from "@/components/PageContainer";
import { FileDropOverlay } from "@/components/FileDropOverlay";
import { useFileDrag } from "@/hooks/useFileDrag";
import { useContentPage } from "@/hooks/useContentPage";
import { LAYOUT } from "@/constants/layout";
import { ContentLinkCard } from "@/components/ContentLinkCard";
import { usePackagesCount } from "@/hooks/usePackagesCount";
import {
  RESOURCE_ENTRIES,
  RESOURCE_ENTRY_IDS,
  RESOURCE_ORDER_KEY,
  type ResourceEntryId,
} from "@/constants/resourceEntries";
import { useSortable, useStoredOrder } from "@/utils/sortableOrder";
import { cn } from "@/utils/cn";
import { COMPONENT_STYLES } from "@/constants/componentStyles";

import { AdaptiveDropdownPopover, AdaptiveSelectPopover } from "@/components/AdaptivePopover";
export default function ContentPage() {
  const { t } = useTranslation();
  const scrollRef = React.useRef<HTMLDivElement>(null);
  const isDragActive = useFileDrag(scrollRef as React.RefObject<HTMLElement>);
  const cp = useContentPage(t as any);
  const packagesCount = usePackagesCount(cp.currentVersionName);
  const [resourceOrder, setResourceOrder] = useStoredOrder(
    RESOURCE_ORDER_KEY,
    RESOURCE_ENTRY_IDS,
  );
  const sortable = useSortable(resourceOrder, setResourceOrder);
  const counts: Record<ResourceEntryId, number | null> = {
    worlds: cp.loading ? null : cp.worldsCount,
    behaviorPacks: cp.loading ? null : cp.bpCount,
    resourcePacks: cp.loading ? null : cp.resCount,
    skinPacks: cp.loading ? null : cp.skinCount,
    packages: packagesCount,
    servers: cp.loading ? null : cp.serversCount,
    screenshots: cp.loading ? null : cp.screenshotsCount,
  };

  const importPlayers = cp.importPlayerOptions?.names ?? cp.players;
  const importPlayerGamertags = cp.importPlayerOptions?.gamertags ?? cp.playerGamertagMap;

  const importContent = async () => {
    try {
      const paths = await Dialogs.OpenFile({
        Title: t("contentpage.import_button"),
        Filters: [{ DisplayName: "Content Files", Pattern: "*.mcworld;*.mcpack;*.mcaddon" }],
        AllowsMultipleSelection: true,
      });
      if (Array.isArray(paths) && paths.length > 0) {
        await cp.doImportFromPaths(paths);
      }
    } catch (error) {
      console.error(error);
      toast.danger(t("common.load_failed"));
    }
  };

  return (
    <PageContainer
      ref={scrollRef}
      id="content-drop-zone"
      {...({ "data-file-drop-target": true } as any)}
      className="relative"
      animate={false}
    >
      {/* Drag Overlay */}
      <FileDropOverlay
        isDragActive={isDragActive}
        text={t("contentpage.drop_hint")}
      />

      {/* Header Card */}
      <motion.div
        data-material-motion
        initial={{ opacity: 0, y: -20 }}
        animate={{ opacity: 1, y: 0 }}
        transition={{ duration: 0.4 }}
      >
        <Card className={LAYOUT.GLASS_CARD.BASE}>
          <Card.Content className="p-6">
            <div className="flex flex-col gap-6">
              <div className="flex flex-col xl:flex-row items-start xl:items-center justify-between gap-4">
                <div className="min-w-0 w-full xl:flex-1">
                  <div className="flex items-center gap-3">
                    <PageHeader
                      title={t("launcherpage.content_manage")}
                      titleClassName="pb-1"
                    />
                  </div>
                  <div className="mt-3 rounded-2xl border border-border bg-surface-secondary px-4 py-3 text-sm flex flex-wrap items-center gap-x-3 gap-y-2">
                    <span>{t("contentpage.current_version")}:</span>
                    <span className="font-medium text-foreground dark:text-zinc-200 bg-surface-secondary px-2 py-0.5 rounded-md">
                      {cp.currentVersionName || t("contentpage.none")}
                    </span>
                    <span className="text-muted dark:text-zinc-600">|</span>
                    <span>{t("contentpage.isolation")}:</span>
                    <span className="font-medium text-foreground dark:text-zinc-200 bg-surface-secondary px-2 py-0.5 rounded-md">
                      {cp.roots.isIsolation ? t("common.yes") : t("common.no")}
                    </span>
                    <span className="text-muted dark:text-zinc-600">|</span>
                    {cp.roots.packageType !== "uwp" && <>
                    <span>{t("contentpage.select_player")}:</span>
                    <Dropdown>
                      <Button
                        size="sm"
                        variant={"secondary"}
                        className={cn(
                          COMPONENT_STYLES.dropdownTriggerButton,
                          "h-6 min-w-0 px-2 text-sm font-medium text-foreground dark:text-zinc-200",
                        )}
                      >
                        {cp.selectedPlayer
                          ? resolvePlayerDisplayName(
                              cp.selectedPlayer,
                              cp.playerGamertagMap,
                            )
                          : t("contentpage.no_players")}
                      </Button>
                      <AdaptiveDropdownPopover
                        className={COMPONENT_STYLES.dropdown.content}
                      >
                        <Dropdown.Menu
                          aria-label="Players"
                          selectionMode="single"
                          selectedKeys={new Set([cp.selectedPlayer])}
                          onSelectionChange={(keys) => {
                            const arr = Array.from(
                              keys as unknown as Set<string>,
                            );
                            const next = arr[0] || "";
                            if (typeof next === "string")
                              cp.onChangePlayer(next);
                          }}
                        >
                          {cp.players.length ? (
                            cp.players.map((p) => (
                              <Dropdown.Item
                                key={p}
                                id={p}
                                textValue={resolvePlayerDisplayName(
                                  p,
                                  cp.playerGamertagMap,
                                )}
                              >
                                <Label>
                                  {resolvePlayerDisplayName(
                                    p,
                                    cp.playerGamertagMap,
                                  )}
                                </Label>
                                <Dropdown.ItemIndicator />
                              </Dropdown.Item>
                            ))
                          ) : (
                            <Dropdown.Item
                              key="none"
                              isDisabled
                              id={"none"}
                              textValue={t("contentpage.no_players")}
                            >
                              <Label>{t("contentpage.no_players")}</Label>
                              <Dropdown.ItemIndicator />
                            </Dropdown.Item>
                          )}
                        </Dropdown.Menu>
                      </AdaptiveDropdownPopover>
                    </Dropdown>
                    {!cp.selectedPlayer && (
                      <span className="text-rose-500 text-xs">
                        ({t("contentpage.require_player_for_world_import")})
                      </span>
                    )}
                    </>}
                    {cp.roots.packageType === "uwp" && !cp.roots.isIsolation && <span>{t("uwp.shared_content")}</span>}
                  </div>
                </div>
                <div className="flex flex-wrap items-center gap-2">
                  <Button
                    onPress={importContent}
                    isDisabled={cp.importing}
                    variant={"secondary"}
                    className={cn(
                      "rounded-full",
                      "bg-brand-500 brand-primary-foreground font-medium shadow-sm",
                    )}
                  >
                    {<FiUploadCloud />}
                    {t("contentpage.import_button")}
                  </Button>
                  <Button
                    onPress={() => cp.openResourceTransferModal()}
                    isDisabled={cp.importing}
                    variant={"secondary"}
                    className={cn(
                      "rounded-full",
                      "bg-surface-secondary text-foreground dark:text-zinc-200 font-medium",
                    )}
                  >
                    {<FaExchangeAlt />}
                    {t("contentpage.transfer_resources_button")}
                  </Button>
                  <Tooltip>
                    <Button
                      onPress={() => {
                        const path = cp.roots.comMojangRoot || cp.roots.usersRoot;
                        if (path) {
                          openDirectory(path);
                        }
                      }}
                      isDisabled={!(cp.roots.comMojangRoot || cp.roots.usersRoot)}
                      variant={"secondary"}
                      className={cn(
                        "rounded-full",
                        "bg-surface-secondary text-foreground dark:text-zinc-200 font-medium",
                      )}
                    >
                      {<FaFolderOpen />}
                      {t("common.open")}
                    </Button>
                    <Tooltip.Content>
                      {t(cp.roots.packageType === "uwp" ? "uwp.open_content_dir" : "contentpage.open_users_dir") as unknown as string}
                    </Tooltip.Content>
                  </Tooltip>
                  <Tooltip>
                    <Button
                      isIconOnly
                      aria-label={t("common.refresh")}
                      onPress={() => cp.refreshAll()}
                      isDisabled={cp.loading}
                      variant={"ghost"}
                      className={"rounded-full"}
                    >
                      <FaSync
                        className={cp.loading ? "animate-spin" : ""}
                        size={18}
                      />
                    </Button>
                    <Tooltip.Content>
                      {t("common.refresh") as unknown as string}
                    </Tooltip.Content>
                  </Tooltip>
                </div>
              </div>
              {!!cp.error && (
                <div className="text-rose-500 text-sm">{cp.error}</div>
              )}
            </div>
          </Card.Content>
        </Card>
      </motion.div>

      {/* Content Grid: the entries in the order the user dragged them into,
          which the home page's resource management card follows. */}
      <motion.div
        data-material-motion
        className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-6"
        initial={{ opacity: 0, y: 20 }}
        animate={{ opacity: 1, y: 0 }}
        transition={{ duration: 0.4, delay: 0.1 }}
      >
        {sortable.order.map((id) => {
          const entry = RESOURCE_ENTRIES[id as ResourceEntryId];
          const Icon = entry.icon;
          return (
            <ContentLinkCard
              key={id}
              icon={<Icon className="w-6 h-6" />}
              iconClassName={cn(entry.tint, entry.color)}
              label={t(entry.labelKey)}
              count={counts[entry.id]}
              onPress={() =>
                cp.navigate(
                  entry.route,
                  entry.forPlayer ? { state: { player: cp.selectedPlayer } } : undefined,
                )
              }
              sortableProps={sortable.itemProps(id)}
              isDragging={sortable.dragging === id}
            />
          );
        })}
      </motion.div>

      {/* Sibling modal focus traps must not remain active behind import prompts. */}
      <UnifiedModal
        isOpen={cp.importing && !cp.playerSelectOpen && !cp.dupOpen}
        type="primary"
        title={
          cp.transferring
            ? t("contentpage.transfer_progress_title")
            : t("mods.importing_title")
        }
        icon={<FiUploadCloud className="w-6 h-6" />}
        isDismissable={false}
        showConfirmButton={false}
        showCancelButton={false}
      >
        <ModalProgress
          label={t("contentpage.transfer_progress_title")}
          description={<> {cp.transferring
              ? t("contentpage.transfer_progress_body")
              : t("mods.importing_body")} </>}
          currentItem={cp.currentFile}
        />
      </UnifiedModal>
      <UnifiedModal
        size="wide"
        isOpen={cp.transferTargetOpen}
        onOpenChange={(open) => {
          if (!open) {
            cp.transferTargetOnClose();
          }
        }}
        type="primary"
        title={t("contentpage.transfer_resources_title")}
        confirmText={t("contentpage.transfer_resources_button")}
        cancelText={t("common.cancel")}
        showCancelButton
        onConfirm={() => cp.transferResourcesToTargets()}
        onCancel={() => cp.transferTargetOnClose()}
        confirmButtonProps={{
          isDisabled: cp.selectedTransferTargets.length === 0 || cp.importing,
        }}
      >
        <div className="flex flex-col gap-4">
          <ModalDescription>
            {t("contentpage.transfer_resources_body_overview")}
          </ModalDescription>

          {cp.transferTargets.length > 0 ? (
            <Select
              placeholder={t("contentpage.transfer_target_placeholder")}
              value={Array.from(new Set(cp.selectedTransferTargets))[0] ?? null}
              onChange={(keys) => {
                const selected = [keys].map(String);
                cp.setSelectedTransferTargets(selected);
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
                  items={cp.transferTargets}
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
        isOpen={cp.errOpen}
        onOpenChange={cp.errOnOpenChange}
        results={{ success: cp.resultSuccess, failed: cp.resultFailed }}
        onConfirm={() => {
          cp.setErrorMsg("");
          cp.setResultSuccess([]);
          cp.setResultFailed([]);
        }}
      />
      <UnifiedModal
        isOpen={cp.dupOpen}
        onOpenChange={(open) => {
          if (!open) {
            cp.dupOnClose();
            cp.dupResolveRef.current?.(false);
          }
        }}
        type="warning"
        title={t("mods.overwrite_modal_title")}
        confirmText={t("mods.overwrite_and_import")}
        cancelText={t("common.cancel")}
        showCancelButton
        onConfirm={() => {
          cp.dupResolveRef.current?.(true);
          cp.dupOnClose();
        }}
        onCancel={() => {
          cp.dupResolveRef.current?.(false);
          cp.dupOnClose();
        }}
      >
        <ModalDescription>{t("mods.overwrite_modal_body")}</ModalDescription>
        {cp.dupNameRef.current ? <ModalPanel className="font-mono">{cp.dupNameRef.current}</ModalPanel> : null}
      </UnifiedModal>
      <UnifiedModal
        size="wide"
        isOpen={cp.playerSelectOpen}
        onOpenChange={(open) => {
          if (!open) {
            cp.playerSelectOnClose();
            cp.playerSelectResolveRef.current?.("");
          }
        }}
        type="primary"
        title={t("contentpage.select_player_title")}
        cancelText={t("common.cancel")}
        showCancelButton
        showConfirmButton={false}
        onCancel={() => {
          cp.playerSelectResolveRef.current?.("");
          cp.playerSelectOnClose();
        }}
      >
        <div className="flex flex-col gap-4">
          <ModalDescription>
            {t("contentpage.select_player_for_import")}
          </ModalDescription>
          {/* Viewport-bounded so at 960x600 only this list scrolls, not the
              modal body as well (modal chrome + description ≈ 20rem). */}
          <div className="flex flex-col gap-2 max-h-[min(300px,calc(100dvh-20rem))] overflow-y-auto custom-scrollbar p-1">
            {importPlayers.length ? (
              importPlayers.map((p) => (
                <Button
                  key={p}
                  onPress={() => {
                    cp.playerSelectResolveRef.current?.(p);
                    cp.playerSelectOnClose();
                  }}
                  variant={"secondary"}
                  className={
                    "w-full justify-start bg-surface-secondary text-foreground dark:text-zinc-200"
                  }
                >
                  {resolvePlayerDisplayName(p, importPlayerGamertags)}
                </Button>
              ))
            ) : (
              <div className="text-sm text-muted dark:text-zinc-400">
                {t("contentpage.no_players")}
              </div>
            )}
          </div>
        </div>
      </UnifiedModal>
    </PageContainer>
  );
}
