import React from "react";
import { useTranslation } from "react-i18next";
import { useLocation, useNavigate } from "react-router-dom";
import { Spinner, toast } from "@heroui/react";
import { FaBoxOpen } from "react-icons/fa6";
import { PrepareModpackImport } from "bindings/github.com/liteldev/LeviLauncher/internal/app/importservice";
import * as types from "bindings/github.com/liteldev/LeviLauncher/internal/types/models";
import { UnifiedModal } from "@/components/UnifiedModal";
import { ModalAction, ModalDescription, ModalNotice, ModalPanel } from "@/components/ModalPrimitives";
import type { ModpackRequest } from "@/hooks/useResourceImport";
import { ROUTES } from "@/constants/routes";
import { useDownloads } from "@/utils/DownloadsContext";
import { useLeviLamina } from "@/utils/LeviLaminaContext";

/**
 * Importing a modpack (LiteLDev/LeviLauncher#311): it sets up a new instance
 * with the game it was made for, and LeviLamina when it depends on it,
 * reusing a downloaded installer or downloading one; it may also go into the
 * current instance.
 */
export const ModpackImportModal: React.FC<{ request: ModpackRequest | null }> = ({ request }) => {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const location = useLocation();
  const { startDownload } = useDownloads();
  const { getSupportedLLVersions } = useLeviLamina();
  const [info, setInfo] = React.useState<types.ModpackImportInfo | null>(null);
  const [loading, setLoading] = React.useState(false);
  const [starting, setStarting] = React.useState(false);

  const path = request?.item.path || "";
  React.useEffect(() => {
    if (!path) {
      setInfo(null);
      return;
    }
    let cancelled = false;
    setLoading(true);
    setInfo(null);
    PrepareModpackImport(path)
      .then((next) => {
        if (!cancelled) setInfo(next);
      })
      .catch((e) => {
        if (!cancelled) setInfo(new types.ModpackImportInfo({ path, errorCode: String(e) }));
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [path]);

  // A modpack that depends on LeviLamina comes with its version; one that
  // depends on the client game alone gets no LeviLamina unless the user
  // turns it on, where LeviLamina supports the game.
  const ready = Boolean(info && !info.errorCode && info.gameVersion);
  const canDownload = Boolean(info?.downloadUrls?.length);
  const pending = info
    ? { identifier: info.id, name: info.name || info.id, version: info.version, path: info.path }
    : null;
  const llVersion = info?.leviLamina || "";
  const isLeviLaminaSupported =
    Boolean(llVersion) || getSupportedLLVersions(info?.gameVersion || "").length > 0;

  const createInstance = async () => {
    if (!request || !info || !pending || !ready) return;
    if (info.installerPath) {
      request.resolve("done");
      navigate(ROUTES.install, {
        state: {
          mirrorVersion: info.gameVersion,
          mirrorType: "Release",
          packageType: "gdk",
          isLeviLaminaSupported,
          ...(llVersion ? { llVersion } : {}),
          installerPath: info.installerPath,
          pendingPackage: pending,
          returnTo: `${location.pathname}${location.search}`,
        },
      });
      return;
    }
    if (!canDownload) return;
    setStarting(true);
    try {
      const ok = await startDownload(
        info.downloadUrls![0],
        `Release ${info.gameVersion}.msixvc`,
        info.md5 || undefined,
        {
          version: info.gameVersion || "",
          type: "Release",
          packageType: "gdk",
          isLeviLaminaSupported,
          ...(llVersion ? { llVersion } : {}),
          pendingPackage: pending,
        },
      );
      if (ok) {
        toast.success(t("modpack.import.download_started", { version: info.gameVersion }));
        request.resolve("done");
      }
    } finally {
      setStarting(false);
    }
  };

  const errorText = info?.errorCode
    ? String(t(`errors.${info.errorCode}`, { defaultValue: t("modpack.import.failed", { code: info.errorCode }) }))
    : "";

  return (
    <UnifiedModal
      size="wide"
      isOpen={Boolean(request)}
      onOpenChange={(open) => {
        if (!open) request?.resolve("done");
      }}
      type="primary"
      icon={<FaBoxOpen className="w-6 h-6" />}
      title={t("modpack.import.title")}
      showConfirmButton={false}
      showCancelButton={false}
      footer={
        <>
          <ModalAction variant="ghost" onPress={() => request?.resolve("done")}>
            {t("common.cancel")}
          </ModalAction>
          {request?.canInstallHere ? (
            <ModalAction variant="secondary" isDisabled={loading || starting} onPress={() => request.resolve("here")}>
              {t("modpack.import.install_here")}
            </ModalAction>
          ) : null}
          <ModalAction
            variant="primary"
            isDisabled={!ready || (!info?.installerPath && !canDownload)}
            isPending={starting}
            onPress={createInstance}
          >
            {info?.installerPath || !ready ? t("modpack.import.create") : t("modpack.import.download_and_create")}
          </ModalAction>
        </>
      }
    >
      <div className="flex flex-col gap-4">
        <ModalDescription>{t("modpack.import.description")}</ModalDescription>
        {loading ? (
          <div className="flex justify-center py-4">
            <Spinner size="sm" />
          </div>
        ) : info && !info.errorCode ? (
          <ModalPanel className="flex flex-col gap-1">
            <p className="font-medium">
              {info.name} <span className="font-mono text-xs text-muted">{info.version}</span>
            </p>
            {info.description ? <p className="text-sm text-muted">{info.description}</p> : null}
            <p className="text-sm">
              {info.leviLamina
                ? t("modpack.import.target", { game: info.gameVersion, leviLamina: info.leviLamina })
                : t("modpack.import.target_game", { game: info.gameVersion })}
            </p>
            <p className="text-xs text-muted">
              {info.installerPath
                ? t("modpack.import.installer_ready")
                : canDownload
                  ? t("modpack.import.installer_download")
                  : t("modpack.import.installer_missing")}
            </p>
          </ModalPanel>
        ) : null}
        {errorText ? <ModalNotice tone="danger">{errorText}</ModalNotice> : null}
      </div>
    </UnifiedModal>
  );
};

export default ModpackImportModal;
