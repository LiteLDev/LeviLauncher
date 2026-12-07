import React from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@heroui/react";
import { FiUploadCloud } from "react-icons/fi";
import { UnifiedModal } from "@/components/UnifiedModal";
import { ImportResultModal } from "@/components/ImportResultModal";
import { DllManifestModal } from "@/components/DllManifestModal";
import { ModpackImportModal } from "@/components/ModpackImportModal";
import { ModalDescription, ModalPanel, ModalProgress } from "@/components/ModalPrimitives";
import type { ResourceImporter } from "@/hooks/useResourceImport";
import { resolvePlayerDisplayName } from "@/utils/content";

/** The prompts and progress of a resource import. */
export const ResourceImportModals: React.FC<{ importer: ResourceImporter }> = ({ importer }) => {
  const { t } = useTranslation();
  const { playerRequest, dllRequest, duplicateRequest, modpackRequest, progress, results } = importer;
  const prompting = Boolean(playerRequest || dllRequest || duplicateRequest || modpackRequest);

  return (
    <>
      {/* Sibling modal focus traps must not remain active behind import prompts. */}
      <UnifiedModal
        size="wide"
        isOpen={importer.importing && !prompting}
        title={t("mods.importing_title")}
        type="primary"
        icon={<FiUploadCloud className="w-6 h-6" />}
        isDismissable={false}
        showConfirmButton={false}
        showCancelButton={false}
      >
        <ModalProgress
          label={t("mods.importing_title")}
          description={<> {t("mods.importing_body")} </>}
          value={progress.total > 0 ? (progress.done / progress.total) * 100 : undefined}
          detail={
            progress.total > 0
              ? t("mods.importing_count", { done: progress.done, total: progress.total })
              : undefined
          }
          currentItem={importer.currentFile}
        />
      </UnifiedModal>

      <ImportResultModal
        isOpen={Boolean(results)}
        onOpenChange={(open) => {
          if (!open) importer.clearResults();
        }}
        results={results ?? { success: [], failed: [] }}
        onConfirm={importer.clearResults}
      />

      <ModpackImportModal request={modpackRequest} />

      <DllManifestModal
        fileName={dllRequest?.fileName ?? null}
        onSubmit={(manifest) => dllRequest?.resolve(manifest)}
        onCancel={() => dllRequest?.resolve(null)}
      />

      <UnifiedModal
        isOpen={Boolean(duplicateRequest)}
        onOpenChange={(open) => {
          if (!open) duplicateRequest?.resolve(false);
        }}
        type="warning"
        title={t("mods.overwrite_modal_title")}
        confirmText={t("mods.overwrite_and_import")}
        cancelText={t("common.cancel")}
        showCancelButton
        onConfirm={() => duplicateRequest?.resolve(true)}
        onCancel={() => duplicateRequest?.resolve(false)}
      >
        <ModalDescription>{t("import.overwrite_body")}</ModalDescription>
        {duplicateRequest?.name ? (
          <ModalPanel className="font-mono">{duplicateRequest.name}</ModalPanel>
        ) : null}
      </UnifiedModal>

      <UnifiedModal
        size="wide"
        isOpen={Boolean(playerRequest)}
        onOpenChange={(open) => {
          if (!open) playerRequest?.resolve("");
        }}
        type="primary"
        title={t("contentpage.select_player_title")}
        cancelText={t("common.cancel")}
        showCancelButton
        showConfirmButton={false}
        onCancel={() => playerRequest?.resolve("")}
      >
        <div className="flex flex-col gap-4">
          <ModalDescription>{t("contentpage.select_player_for_import")}</ModalDescription>
          {/* Viewport-bounded so at 960x600 only this list scrolls, not the
              modal body as well (modal chrome + description ≈ 20rem). */}
          <div className="flex flex-col gap-2 max-h-[min(300px,calc(100dvh-20rem))] overflow-y-auto custom-scrollbar p-1">
            {playerRequest?.names.length ? (
              playerRequest.names.map((p) => (
                <Button
                  key={p}
                  onPress={() => playerRequest.resolve(p)}
                  variant="secondary"
                  className="w-full justify-start bg-surface-secondary text-foreground dark:text-zinc-200"
                >
                  {resolvePlayerDisplayName(p, playerRequest.gamertags)}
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
    </>
  );
};
