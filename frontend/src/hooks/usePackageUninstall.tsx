import React, { useCallback, useState } from "react";
import { toast } from "@heroui/react";
import { useTranslation } from "react-i18next";
import { UninstallPackage } from "bindings/github.com/liteldev/LeviLauncher/internal/app/minecraft";
import { UnifiedModal } from "@/components/UnifiedModal";
import { ModalDescription, ModalNotice, ModalPanel } from "@/components/ModalPrimitives";
import { usePackageTaskConsole } from "@/utils/PackageTaskConsoleContext";
import { stripMcText } from "@/utils/mcformat";
import { displayPackageId } from "@/utils/modCatalog";
import {
  type InstalledPackageInfo,
  packageDisplayName,
  useResourcePackages,
} from "@/utils/resourcePackages";

// usePackageUninstall asks to uninstall a package and uninstalls it with the
// package task console; onDone runs after a successful uninstall.
export const usePackageUninstall = (
  instanceName: string,
  onDone?: () => void | Promise<void>,
) => {
  const { t } = useTranslation();
  const { runWithPackageTask } = usePackageTaskConsole();
  const { refresh, metaFor } = useResourcePackages();
  // nameOf is the name to show: its market's, else its package file's,
  // without Minecraft formatting codes.
  const nameOf = useCallback(
    (pkg: InstalledPackageInfo) =>
      stripMcText(metaFor(pkg.identifier)?.name || packageDisplayName(pkg)),
    [metaFor],
  );
  const [pending, setPending] = useState<InstalledPackageInfo | null>(null);
  const [running, setRunning] = useState(false);

  const requestUninstall = useCallback((pkg: InstalledPackageInfo) => {
    setPending(pkg);
  }, []);

  const confirm = useCallback(async () => {
    const pkg = pending;
    if (!pkg || !instanceName) return;
    setRunning(true);
    try {
      await runWithPackageTask(
        { action: "uninstall", target: instanceName, methods: ["Uninstall"] },
        async ({ addLog }) => {
          addLog("info", `${t("packagespage.uninstall_package")} ${pkg.identifier}`);
          const err = await UninstallPackage(instanceName, pkg.identifier);
          if (String(err || "").trim()) throw new Error(String(err));
        },
      );
      toast(t("common.success"), {
        variant: "success",
        description: t("packagespage.uninstall_success", {
          name: nameOf(pkg),
        }),
        timeout: 2000,
      });
      setPending(null);
      await refresh();
      await onDone?.();
    } catch (e: any) {
      toast(t("common.error"), {
        variant: "danger",
        description: String(e?.message || e),
        timeout: 4000,
      });
    } finally {
      setRunning(false);
    }
  }, [pending, instanceName, runWithPackageTask, t, refresh, onDone, nameOf]);

  const hasWorlds = Boolean(pending?.content.some((c) => c.kind === "world"));
  const modal = (
    <UnifiedModal
      size="standard"
      isOpen={Boolean(pending)}
      onOpenChange={(open) => {
        if (!open && !running) setPending(null);
      }}
      type="warning"
      title={t("packagespage.uninstall_title")}
      onConfirm={() => void confirm()}
      confirmText={t("packagespage.uninstall_package")}
      confirmButtonProps={{ isDisabled: running }}
      onCancel={() => setPending(null)}
      cancelText={t("common.cancel")}
    >
      <ModalDescription>
        {t("packagespage.uninstall_body", {
          name: pending ? nameOf(pending) : "",
        })}
      </ModalDescription>
      {pending ? (
        <ModalPanel className="font-mono">{displayPackageId(pending.identifier)}</ModalPanel>
      ) : null}
      {hasWorlds && (
        <ModalNotice tone="info">{t("packagespage.uninstall_world_note")}</ModalNotice>
      )}
    </UnifiedModal>
  );
  return { requestUninstall, modal, running };
};
