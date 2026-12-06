import React from "react";
import { Button, Chip } from "@heroui/react";
import { useTranslation } from "react-i18next";
import { useNavigate } from "react-router-dom";
import { FaTrash } from "react-icons/fa";
import { LuPackageCheck } from "react-icons/lu";
import { ROUTES } from "@/constants/routes";
import { usePackageUninstall } from "@/hooks/usePackageUninstall";
import {
  packageVersionLabel,
  useResourcePackages,
} from "@/utils/resourcePackages";

const KINDS = ["behavior", "resource", "skin", "world"] as const;

/**
 * InstalledPackagePanel tells, on a resource's detail page, whether the
 * current instance has the package installed: its version, whether a
 * request named it or it is a dependency, what it installed; and
 * uninstalls it.
 */
export const InstalledPackagePanel: React.FC<{ identifier: string }> = ({ identifier }) => {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const { instanceName, packageFor } = useResourcePackages();
  const pkg = packageFor(identifier);
  const { requestUninstall, modal, running } = usePackageUninstall(instanceName);
  if (!pkg || !instanceName) return null;

  const parts: string[] = [];
  if (pkg.folders.length > 0) parts.push(t("packagespage.count.mods", { count: pkg.folders.length }));
  for (const kind of KINDS) {
    const n = pkg.content.filter((c) => c.kind === kind).length;
    if (n > 0) parts.push(t(`packagespage.count.${kind}`, { count: n }));
  }
  const version = packageVersionLabel(pkg, (id) => t("packagespage.file_label", { id }));

  return (
    <div
      data-testid="installed-package-panel"
      className="rounded-xl border border-border bg-surface-secondary/40 p-3 flex flex-col gap-2 text-sm"
    >
      <div className="flex items-center gap-2 font-semibold text-foreground">
        <LuPackageCheck className="text-success" aria-hidden="true" />
        <span className="truncate">{t("resource.installed_in", { instance: instanceName })}</span>
      </div>
      <div className="flex flex-wrap items-center gap-1">
        {version ? (
          <Chip size="sm" variant="soft">
            <Chip.Label>{version}</Chip.Label>
          </Chip>
        ) : null}
        {!pkg.explicit ? (
          <Chip size="sm" variant="soft" color="warning">
            <Chip.Label>{t("packagespage.dependency")}</Chip.Label>
          </Chip>
        ) : null}
      </div>
      {parts.length > 0 ? <div className="text-xs text-muted">{parts.join(" · ")}</div> : null}
      <div className="flex gap-2">
        <Button size="sm" variant="secondary" onPress={() => navigate(ROUTES.contentPackages)}>
          {t("resource.manage_packages")}
        </Button>
        {pkg.explicit ? (
          <Button
            size="sm"
            variant="danger-soft"
            isDisabled={running}
            onPress={() => requestUninstall(pkg)}
          >
            <FaTrash />
            {t("packagespage.uninstall_package")}
          </Button>
        ) : null}
      </div>
      {modal}
    </div>
  );
};
