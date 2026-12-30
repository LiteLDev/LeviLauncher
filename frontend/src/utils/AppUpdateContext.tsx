import React, {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import { hasActivePackageTasks } from "@/hooks/useAppNavigation";
import { Events, System } from "@wailsio/runtime";
import { toast } from "@heroui/react";
import { useTranslation } from "react-i18next";
import * as minecraft from "bindings/github.com/liteldev/LeviLauncher/internal/app/minecraft";

export type AppUpdatePhase =
  | "idle"
  | "checking"
  | "available"
  | "downloading"
  | "ready"
  | "applying"
  | "error";

const IGNORE_VERSION_KEY = "ll.ignoreVersion";
const REMINDER_KEY = "ll.updateReminder";

const parseUpdateError = (raw: unknown): { code: string; detail: string } => {
  const value = String(raw || "").trim();
  if (!value) {
    return { code: "ERR_UPDATE_GENERIC", detail: "" };
  }
  const [, code, detail] = /^(ERR_\w+)(?:::+|: |$)([\s\S]*)/.exec(value) || [];
  return { code: code || "ERR_UPDATE_GENERIC", detail: detail?.trim() || "" };
};

export const getAppUpdateErrorKey = (code: string): string => {
  switch (code) {
    case "ERR_UPDATE_BUSY":
      return "app_update.busy";
    case "ERR_UPDATE_ADMIN_REQUIRED":
      return "updating.errors.update_admin_required";
    case "ERR_UPDATE_ASSET_MISSING":
      return "updating.errors.update_asset_missing";
    case "ERR_UPDATE_RELEASE_UNAVAILABLE":
      return "updating.errors.update_release_unavailable";
    case "ERR_UPDATE_VERIFY_FAILED":
      return "updating.errors.update_verify_failed";
    case "ERR_UPDATE_DOWNLOAD_FAILED":
      return "updating.errors.update_download_failed";
    case "ERR_UPDATE_INSTALL_FAILED":
      return "updating.errors.update_install_failed";
    case "ERR_UPDATE_RESTART_FAILED":
      return "updating.errors.update_restart_failed";
    default:
      return "updating.errors.generic";
  }
};

export type AppUpdateContextValue = {
  currentVersion: string;
  phase: AppUpdatePhase;
  hasUpdate: boolean;
  version: string;
  body: string;
  isBeta: boolean;
  ignored: boolean;
  visibleInCorner: boolean;
  downloaded: number;
  total: number;
  percent: number | undefined;
  backendStatus: string;
  errorCode: string;
  errorDetail: string;
  macInstallerOpened: boolean;
  changelogModalOpen: boolean;
  openChangelogModal: () => void;
  closeChangelogModal: () => void;
  checkUpdate: (opts?: { manual?: boolean }) => Promise<boolean>;
  startDownload: () => Promise<void>;
  cancelDownload: () => void;
  applyUpdate: () => Promise<void>;
  snoozeUpdate: () => void;
  ignoreUpdate: () => void;
  dismissError: () => void;
};

const AppUpdateContext = createContext<AppUpdateContextValue>({
  currentVersion: "",
  phase: "idle",
  hasUpdate: false,
  version: "",
  body: "",
  isBeta: false,
  ignored: false,
  visibleInCorner: false,
  downloaded: 0,
  total: 0,
  percent: undefined,
  backendStatus: "",
  errorCode: "",
  errorDetail: "",
  macInstallerOpened: false,
  changelogModalOpen: false,
  openChangelogModal: () => {},
  closeChangelogModal: () => {},
  checkUpdate: async () => false,
  startDownload: async () => {},
  cancelDownload: () => {},
  applyUpdate: async () => {},
  snoozeUpdate: () => {},
  ignoreUpdate: () => {},
  dismissError: () => {},
});

const readIgnoredVersion = (): string => {
  try {
    return localStorage.getItem(IGNORE_VERSION_KEY) || "";
  } catch {
    return "";
  }
};

export const AppUpdateProvider: React.FC<{ children: React.ReactNode }> = ({
  children,
}) => {
  const { t } = useTranslation();
  const isMac = System.IsMac();

  const [currentVersion, setCurrentVersion] = useState<string>("");
  const [phase, setPhase] = useState<AppUpdatePhase>("idle");
  const [hasUpdate, setHasUpdate] = useState<boolean>(false);
  const [version, setVersion] = useState<string>("");
  const [body, setBody] = useState<string>("");
  const [isBeta, setIsBeta] = useState<boolean>(false);
  const [ignored, setIgnored] = useState<boolean>(false);
  const [downloaded, setDownloaded] = useState<number>(0);
  const [total, setTotal] = useState<number>(0);
  const [backendStatus, setBackendStatus] = useState<string>("");
  const [errorCode, setErrorCode] = useState<string>("");
  const [errorDetail, setErrorDetail] = useState<string>("");
  const [macInstallerOpened, setMacInstallerOpened] = useState<boolean>(false);
  const [changelogModalOpen, setChangelogModalOpen] = useState<boolean>(false);

  const [reminder, setReminder] = useState<{
    version: string;
    until: number;
  } | null>(() => {
    try {
      const saved = JSON.parse(localStorage.getItem(REMINDER_KEY) || "null");
      if (
        typeof saved?.version === "string" &&
        Number.isFinite(saved.until) &&
        saved.until > Date.now()
      )
        return saved;
    } catch {}
    return null;
  });
  useEffect(() => {
    if (!reminder) return;
    const expire = () => {
      if (Date.now() >= reminder.until) setReminder(null);
    };
    const timer = window.setTimeout(
      expire,
      Math.max(0, reminder.until - Date.now()),
    );
    window.addEventListener("focus", expire);
    return () => {
      window.clearTimeout(timer);
      window.removeEventListener("focus", expire);
    };
  }, [reminder]);

  const clearPreferences = useCallback((ver: string) => {
    setIgnored(false);
    setReminder(null);
    try {
      if (readIgnoredVersion() === ver)
        localStorage.removeItem(IGNORE_VERSION_KEY);
      localStorage.removeItem(REMINDER_KEY);
    } catch {}
  }, []);
  const revision = useRef(0);
  const phaseRef = useRef<AppUpdatePhase>("idle");
  phaseRef.current = phase;
  const checkingRef = useRef<boolean>(false);
  const downloadingRef = useRef<boolean>(false);
  const applyingRef = useRef<boolean>(false);

  useEffect(() => {
    minecraft
      ?.GetAppVersion?.()
      .then((v: string) => setCurrentVersion(String(v || "").trim()))
      .catch(() => {});
  }, []);

  useEffect(() => {
    const offStatus = Events.On("app_update_status", (event) => {
      const next = String(event?.data || "").trim();
      if (!next) return;
      setBackendStatus(next);
      if (next === "downloading" && downloadingRef.current) {
        setPhase("downloading");
      } else if (next === "downloaded" && downloadingRef.current) {
        setPhase("ready");
      } else if (next === "cancelled" && downloadingRef.current) {
        setPhase("available");
        setDownloaded(0);
        setTotal(0);
      } else if (
        (next === "installing" ||
          next === "elevating" ||
          next === "restarting") &&
        applyingRef.current
      ) {
        setPhase("applying");
      }
    });

    const offProgress = Events.On("app_update_progress", (event) => {
      const data = event?.data;
      if (!data || typeof data !== "object") return;
      const payload = data as {
        phase?: unknown;
        downloaded?: unknown;
        total?: unknown;
      };
      if (String(payload.phase || "").trim() !== "download") return;
      const nextDownloaded = Number(payload.downloaded || 0);
      const nextTotal = Number(payload.total || 0);
      setDownloaded(
        Number.isFinite(nextDownloaded) ? Math.max(0, nextDownloaded) : 0,
      );
      setTotal(Number.isFinite(nextTotal) ? Math.max(0, nextTotal) : 0);
    });

    const offError = Events.On("app_update_error", (event) => {
      if (!downloadingRef.current && !applyingRef.current) return;
      const parsed = parseUpdateError(event?.data);
      setErrorCode(parsed.code);
      setErrorDetail(parsed.detail);
      setPhase("error");
    });

    return () => {
      offStatus();
      offProgress();
      offError();
    };
  }, []);

  const checkUpdate = useCallback(
    async (opts?: { manual?: boolean }): Promise<boolean> => {
      if (checkingRef.current) return false;
      if (downloadingRef.current || applyingRef.current) {
        return hasUpdate;
      }
      checkingRef.current = true;
      const seq = ++revision.current;
      const prevPhase = phaseRef.current;
      if (prevPhase === "idle") setPhase("checking");
      const show = (res: Awaited<ReturnType<typeof minecraft.CheckUpdate>>) => {
        const ver = res.version.trim();
        if (opts?.manual) clearPreferences(ver);
        else setIgnored(readIgnoredVersion() === ver);
        setHasUpdate(true);
        setVersion(ver);
        setBody(res.body || "");
        setIsBeta(!!res.isBeta);
        setErrorCode("");
        setErrorDetail("");
        setMacInstallerOpened(false);
        setPhase(res.ready ? "ready" : "available");
      };
      let restored = false;
      try {
        if (prevPhase === "idle" && !opts?.manual) {
          const cached = await minecraft
            .GetDownloadedUpdate()
            .catch(() => null);
          if (seq !== revision.current) return false;
          if (cached?.ready && cached.version) {
            show(cached);
            restored = true;
          }
        }
        const res = await minecraft.CheckUpdate();
        if (seq !== revision.current) return restored;
        if (res?.isUpdate && res.version) {
          show(res);
          return true;
        }
        setHasUpdate(false);
        setVersion("");
        setBody("");
        setIsBeta(false);
        setIgnored(false);
        setPhase("idle");
        return false;
      } catch {
        if (!restored && prevPhase === "idle") setPhase("idle");
        return restored;
      } finally {
        checkingRef.current = false;
      }
    },
    [hasUpdate, clearPreferences],
  );

  const startDownload = useCallback(async () => {
    if (downloadingRef.current || applyingRef.current) return;
    if (phaseRef.current === "ready") return;

    if (!version) return;
    ++revision.current;
    downloadingRef.current = true;
    clearPreferences(version);
    setErrorCode("");
    setErrorDetail("");
    setMacInstallerOpened(false);
    setDownloaded(0);
    setTotal(0);
    setBackendStatus("checking");
    setPhase("downloading");

    try {
      const errRaw = await minecraft.DownloadUpdate(version);
      const errStr = String(errRaw || "").trim();
      if (!errStr) {
        setPhase("ready");
        toast(t("app_update.toast_ready_title"), {
          description: t(
            isMac
              ? "app_update.toast_ready_body_mac"
              : "app_update.toast_ready_body",
            { version },
          ),
          variant: "success",
          timeout: 4500,
        });
        return;
      }
      if (errStr.includes("ERR_UPDATE_CANCELLED")) {
        setPhase("available");
        setDownloaded(0);
        setTotal(0);
        return;
      }
      const parsed = parseUpdateError(errStr);
      setErrorCode(parsed.code);
      setErrorDetail(parsed.detail);
      setPhase("error");
      toast(t("updating.failed_title"), {
        description: t(getAppUpdateErrorKey(parsed.code)),
        variant: "danger",
        timeout: 4500,
      });
    } catch (error) {
      const parsed = parseUpdateError(
        error instanceof Error ? error.message : String(error),
      );
      if (parsed.code.includes("ERR_UPDATE_CANCELLED")) {
        setPhase("available");
        setDownloaded(0);
        setTotal(0);
        return;
      }
      setErrorCode(parsed.code);
      setErrorDetail(parsed.detail);
      setPhase("error");
    } finally {
      downloadingRef.current = false;
    }
  }, [clearPreferences, isMac, t, version]);

  const cancelDownload = useCallback(() => {
    if (!downloadingRef.current) return;
    void minecraft?.CancelUpdateDownload?.();
  }, []);

  const applyUpdate = useCallback(async () => {
    if (applyingRef.current || phaseRef.current !== "ready" || !version) return;
    if (hasActivePackageTasks()) {
      toast(t("app_update.busy"), { variant: "warning" });
      return;
    }
    ++revision.current;
    clearPreferences(version);
    applyingRef.current = true;
    setErrorCode("");
    setErrorDetail("");
    setPhase("applying");
    try {
      const errRaw = await minecraft.ApplyDownloadedUpdate(version);
      const errStr = String(errRaw || "").trim();
      if (!errStr) {
        if (isMac) {
          setMacInstallerOpened(true);
          setPhase("ready");
          toast(t("app_update.mac_dmg_opened_title"), {
            description: t("updating.mac_installer_opened"),
            variant: "success",
            timeout: 6000,
          });
        }
        return;
      }
      const parsed = parseUpdateError(errStr);
      setErrorCode(parsed.code);
      setErrorDetail(parsed.detail);
      setPhase(parsed.code === "ERR_UPDATE_BUSY" ? "ready" : "error");
      toast(t("updating.failed_title"), {
        description: t(getAppUpdateErrorKey(parsed.code)),
        variant: "danger",
        timeout: 5000,
      });
    } catch (error) {
      const parsed = parseUpdateError(
        error instanceof Error ? error.message : String(error),
      );
      setErrorCode(parsed.code);
      setErrorDetail(parsed.detail);
      setPhase("error");
    } finally {
      applyingRef.current = false;
    }
  }, [clearPreferences, isMac, t, version]);

  const snoozeUpdate = useCallback(() => {
    const next = { version, until: Date.now() + 3600000 };
    setReminder(next);
    try {
      localStorage.setItem(REMINDER_KEY, JSON.stringify(next));
    } catch {}
    setChangelogModalOpen(false);
  }, [version]);

  const ignoreUpdate = useCallback(() => {
    if (version) {
      try {
        localStorage.setItem(IGNORE_VERSION_KEY, version);
      } catch {}
    }
    setIgnored(true);
    setChangelogModalOpen(false);
  }, [version]);

  const dismissError = useCallback(() => {
    setErrorCode("");
    setErrorDetail("");
    setPhase(hasUpdate ? "available" : "idle");
  }, [hasUpdate]);

  const percent = useMemo(() => {
    if (phase === "ready") return 100;
    if (total > 0) {
      return Math.max(0, Math.min(100, Math.round((downloaded / total) * 100)));
    }
    return undefined;
  }, [downloaded, phase, total]);

  const visibleInCorner =
    phase === "downloading" ||
    phase === "applying" ||
    (hasUpdate && !ignored && reminder?.version !== version);

  const openChangelogModal = useCallback(() => setChangelogModalOpen(true), []);
  const closeChangelogModal = useCallback(
    () => setChangelogModalOpen(false),
    [],
  );

  const value = useMemo<AppUpdateContextValue>(
    () => ({
      currentVersion,
      phase,
      hasUpdate,
      version,
      body,
      isBeta,
      ignored,
      visibleInCorner,
      downloaded,
      total,
      percent,
      backendStatus,
      errorCode,
      errorDetail,
      macInstallerOpened,
      changelogModalOpen,
      openChangelogModal,
      closeChangelogModal,
      checkUpdate,
      startDownload,
      cancelDownload,
      applyUpdate,
      snoozeUpdate,
      ignoreUpdate,
      dismissError,
    }),
    [
      applyUpdate,
      backendStatus,
      body,
      cancelDownload,
      changelogModalOpen,
      checkUpdate,
      closeChangelogModal,
      currentVersion,
      dismissError,
      downloaded,
      errorCode,
      errorDetail,
      hasUpdate,
      snoozeUpdate,
      ignoreUpdate,
      ignored,
      isBeta,
      macInstallerOpened,
      openChangelogModal,
      percent,
      phase,
      startDownload,
      total,
      version,
      visibleInCorner,
    ],
  );

  return (
    <AppUpdateContext.Provider value={value}>
      {children}
    </AppUpdateContext.Provider>
  );
};

export const useAppUpdate = (): AppUpdateContextValue =>
  useContext(AppUpdateContext);
