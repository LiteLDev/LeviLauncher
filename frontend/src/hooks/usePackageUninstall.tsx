import React, { useCallback, useRef, useState } from "react";
import { toast } from "@heroui/react";
import { useTranslation } from "react-i18next";
import { UninstallPackage } from "bindings/github.com/liteldev/LeviLauncher/internal/app/minecraft";
import { DeleteConfirmModal } from "@/components/DeleteConfirmModal";
import { displayPackageId } from "@/utils/modCatalog";
import { usePackageTaskConsole } from "@/utils/PackageTaskConsoleContext";
import { stripMcText } from "@/utils/mcformat";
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
  const runningRef = useRef(false);

  const requestUninstall = useCallback((pkg: InstalledPackageInfo) => {
    setPending(pkg);
  }, []);

  const confirm = useCallback(async () => {
    const pkg = pending;
    if (!pkg || !instanceName) return;
    runningRef.current = true;
    setRunning(true);
    try {
      await runWithPackageTask(
        {
          action: "uninstall",
          target: instanceName,
          methods: ["Uninstall"],
          feedbackMode: "progress",
        },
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
      await refresh();
      await onDone?.();
    } catch (e: any) {
      toast(t("common.error"), {
        variant: "danger",
        description: String(e?.message || e),
        timeout: 4000,
      });
    } finally {
      runningRef.current = false;
      setRunning(false);
    }
  }, [pending, instanceName, runWithPackageTask, t, refresh, onDone, nameOf]);

  const hasWorlds = Boolean(pending?.content.some((c) => c.kind === "world"));
  const displayName = pending ? nameOf(pending) : "";
  const packageId = pending ? displayPackageId(pending.identifier) : "";
  const itemName = pending
    ? displayName && packageId && displayName !== packageId
      ? `${displayName} (${packageId})`
      : displayName || packageId
    : undefined;
  const modal = (
    <DeleteConfirmModal
      isOpen={Boolean(pending)}
      onOpenChange={(open) => {
        if (!open && !runningRef.current) setPending(null);
      }}
      onConfirm={confirm}
      title={t("mods.action_uninstall")}
      description={
        hasWorlds
          ? `${t("mods.confirm_delete_body", { type: t("mods.action_uninstall") })}\n${t("packagespage.uninstall_world_note")}`
          : t("mods.confirm_delete_body", { type: t("mods.action_uninstall") })
      }
      itemName={itemName}
      isPending={running}
    />
  );
  return { requestUninstall, modal, running };
};
