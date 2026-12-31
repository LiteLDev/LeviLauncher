import React from "react";
import { Button, Chip, Tooltip } from "@heroui/react";
import { useTranslation } from "react-i18next";
import { FaTrash } from "react-icons/fa";
import { LuCheck, LuDownload } from "react-icons/lu";
import { usePackageUninstall } from "@/hooks/usePackageUninstall";
import {
  type InstalledPackageInfo,
  packageVersionLabel,
  useResourcePackages,
} from "@/utils/resourcePackages";

const InstalledStatusLine: React.FC<{
  instanceName: string;
  pkg: InstalledPackageInfo;
}> = ({ instanceName, pkg }) => {
  const { t } = useTranslation();
  const version = packageVersionLabel(pkg, (id) =>
    t("packagespage.file_label", { id }),
  );
  return (
    <div
      data-testid="installed-package-panel"
      className="flex max-w-full flex-wrap items-center justify-center gap-1.5 text-xs text-muted"
    >
      <span
        className="inline-block size-1.5 shrink-0 rounded-full bg-brand-500"
        aria-hidden="true"
      />
      <span className="max-w-[140px] truncate font-medium text-foreground/80">
        {instanceName}
      </span>
      {version ? (
        <>
          <span aria-hidden="true">·</span>
          <span className="font-mono tabular-nums">{version}</span>
        </>
      ) : null}
      {!pkg.explicit ? (
        <Chip size="sm" variant="soft" color="warning" className="h-5 text-[11px]">
          <Chip.Label>{t("packagespage.dependency")}</Chip.Label>
        </Chip>
      ) : null}
    </div>
  );
};

/**
 * Unified right-column action stack for market resource detail pages
 * (LeviMC & CurseForge): 3-state primary action (Install / Update / Installed),
 * inline installed status strip, and centered link + uninstall icon row.
 */
export const ResourceDetailActions: React.FC<{
  identifier: string;
  installLabel: string;
  hasUpdate?: boolean;
  updateDisabled?: boolean;
  onInstall: () => void;
  onUpdate?: () => void;
  links?: React.ReactNode;
}> = ({
  identifier,
  installLabel,
  hasUpdate = false,
  updateDisabled = false,
  onInstall,
  onUpdate,
  links,
}) => {
  const { t } = useTranslation();
  const { instanceName, packageFor } = useResourcePackages();
  const pkg = identifier ? packageFor(identifier) : undefined;
  const { requestUninstall, modal, running } = usePackageUninstall(instanceName);

  const primaryBrandClass =
    "w-full font-semibold shadow-md shadow-brand-900/20 brand-primary-foreground bg-brand-500 hover:bg-brand-500";

  return (
    <>
      {pkg && hasUpdate && onUpdate ? (
        <Button
          size="lg"
          isDisabled={updateDisabled}
          onPress={onUpdate}
          variant="secondary"
          className={primaryBrandClass}
        >
          <LuDownload size={20} />
          {t("mods.action_update")}
        </Button>
      ) : pkg ? (
        <Button
          size="lg"
          isDisabled
          variant="secondary"
          className="w-full font-semibold bg-surface-secondary text-muted"
        >
          <LuCheck size={20} />
          {t("settings.wine.managed.version_installed")}
        </Button>
      ) : (
        <Button
          size="lg"
          onPress={onInstall}
          variant="secondary"
          className={primaryBrandClass}
        >
          <LuDownload size={20} />
          {installLabel}
        </Button>
      )}

      {pkg && instanceName ? (
        <InstalledStatusLine instanceName={instanceName} pkg={pkg} />
      ) : null}

      <div className="flex gap-2 justify-center">
        {links}
        {pkg && instanceName && pkg.explicit ? (
          <Tooltip>
            <Button
              isIconOnly
              variant="danger-soft"
              isDisabled={running}
              aria-label={t("packagespage.uninstall_package")}
              onPress={() => requestUninstall(pkg)}
            >
              <FaTrash size={15} />
            </Button>
            <Tooltip.Content>
              {t("packagespage.uninstall_package")}
            </Tooltip.Content>
          </Tooltip>
        ) : null}
      </div>
      {modal}
    </>
  );
};

/**
 * Standalone installed status + uninstall control for local item detail pages.
 */
export const InstalledPackagePanel: React.FC<{ identifier: string }> = ({
  identifier,
}) => {
  const { t } = useTranslation();
  const { instanceName, packageFor } = useResourcePackages();
  const pkg = packageFor(identifier);
  const { requestUninstall, modal, running } = usePackageUninstall(instanceName);
  if (!pkg || !instanceName) return null;

  return (
    <div className="flex flex-col items-center gap-2">
      <InstalledStatusLine instanceName={instanceName} pkg={pkg} />
      {pkg.explicit ? (
        <Button
          size="sm"
          variant="danger-soft"
          isDisabled={running}
          className="w-full"
          onPress={() => requestUninstall(pkg)}
        >
          <FaTrash size={13} />
          {t("packagespage.uninstall_package")}
        </Button>
      ) : null}
      {modal}
    </div>
  );
};
