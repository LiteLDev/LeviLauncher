import React, { useCallback, useEffect, useRef, useState } from "react";
import { hasActivePackageTasks } from "@/hooks/useAppNavigation";
import { Button, ProgressBar, Spinner, toast } from "@heroui/react";
import { AnimatePresence, motion } from "framer-motion";
import { useTranslation } from "react-i18next";
import { updateSummary } from "@/utils/updateSummary";
import { System } from "@wailsio/runtime";
import {
  LuArrowDownToLine,
  LuChevronRight,
  LuEllipsis,
  LuClock,
  LuBan,
  LuTriangleAlert,
} from "react-icons/lu";
import * as minecraft from "bindings/github.com/liteldev/LeviLauncher/internal/app/minecraft";
import { FaCheckCircle } from "react-icons/fa";
import { TaskProgressRing } from "@/components/TaskProgressRing";
import { getAppUpdateErrorKey, useAppUpdate } from "@/utils/AppUpdateContext";

interface LauncherUpdateBadgeProps {
  buttonClass: string;
  disabled?: boolean;
}

const formatMB = (bytes: number) => `${(bytes / 1024 / 1024).toFixed(1)} MB`;

export const LauncherUpdateBadge: React.FC<LauncherUpdateBadgeProps> = ({
  buttonClass,
  disabled = false,
}) => {
  const { t } = useTranslation();
  const isMac = System.IsMac();
  const {
    currentVersion,
    phase,
    version,
    body,
    isBeta,
    visibleInCorner,
    downloaded,
    total,
    percent,
    errorCode,
    macInstallerOpened,
    openChangelogModal,
    startDownload,
    cancelDownload,
    applyUpdate,
    ignoreUpdate,
    snoozeUpdate,
  } = useAppUpdate();

  const summary = React.useMemo(() => updateSummary(body), [body]);
  const [menu, setMenu] = useState(false);
  const [hovered, setHovered] = useState(false);
  const [pinned, setPinned] = useState(false);
  const closeTimerRef = useRef<number | null>(null);
  const rootRef = useRef<HTMLDivElement | null>(null);

  const open = !disabled && visibleInCorner && (menu || hovered || pinned);

  const clearCloseTimer = useCallback(() => {
    if (closeTimerRef.current !== null) {
      window.clearTimeout(closeTimerRef.current);
      closeTimerRef.current = null;
    }
  }, []);

  const handleMouseEnter = useCallback(() => {
    clearCloseTimer();
    setHovered(true);
  }, [clearCloseTimer]);

  const handleMouseLeave = useCallback(() => {
    clearCloseTimer();
    closeTimerRef.current = window.setTimeout(() => {
      setHovered(false);
    }, 180);
  }, [clearCloseTimer]);

  useEffect(() => {
    if (!open) return;
    const close = () => {
      setMenu(false);
      setPinned(false);
      setHovered(false);
    };
    const onPointerDown = (event: PointerEvent) => {
      if (!rootRef.current?.contains(event.target as Node)) close();
    };
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape") close();
    };
    window.addEventListener("blur", close);
    document.addEventListener("pointerdown", onPointerDown);
    document.addEventListener("keydown", onKeyDown);
    return () => {
      window.removeEventListener("blur", close);
      document.removeEventListener("pointerdown", onPointerDown);
      document.removeEventListener("keydown", onKeyDown);
    };
  }, [open]);

  useEffect(() => () => clearCloseTimer(), [clearCloseTimer]);

  useEffect(() => {
    if (visibleInCorner && !disabled) return;
    setMenu(false);
    setPinned(false);
    setHovered(false);
    clearCloseTimer();
  }, [visibleInCorner, disabled, clearCloseTimer]);

  if (!visibleInCorner) return null;

  const isDownloading = phase === "downloading";
  const isReady = phase === "ready";
  const isApplying = phase === "applying";
  const isError = phase === "error";

  const showMenu = (event: React.SyntheticEvent) => {
    event.preventDefault();
    event.stopPropagation();
    if (disabled || isDownloading || isApplying) return;
    clearCloseTimer();
    setPinned(false);
    setHovered(false);
    setMenu(true);
  };

  const progressIndeterminate = isDownloading && percent === undefined;

  const titleText = isReady
    ? t("app_update.card.ready_title")
    : isDownloading
      ? t("app_update.card.downloading_title")
      : isApplying
        ? t("app_update.card.applying_title")
        : isError
          ? t("updating.failed_title")
          : t("app_update.card.available_title");

  const closeCard = () => {
    setPinned(false);
    setHovered(false);
    setMenu(false);
    clearCloseTimer();
  };
  const ariaLabel = `${titleText}${version ? ` ${version}` : ""}`;

  const iconNode = isApplying ? (
    <Spinner size="sm" color="current" />
  ) : isReady ? (
    <FaCheckCircle className="size-5 text-emerald-600 dark:text-emerald-400" />
  ) : isError ? (
    <LuTriangleAlert className="size-5 text-danger" />
  ) : isDownloading ? (
    <LuArrowDownToLine className="size-4 text-brand-foreground" />
  ) : (
    <span
      aria-hidden="true"
      className="inline-flex size-6 items-center justify-center rounded-full bg-brand-500 brand-primary-foreground"
    >
      <svg
        viewBox="0 0 16 16"
        className="size-4"
        fill="none"
        stroke="currentColor"
        strokeWidth="1.25"
        strokeLinecap="round"
        strokeLinejoin="round"
      >
        <path d="M8 2.5v7m-2.75-2.75L8 9.5l2.75-2.75" />
        <path d="M2.5 8.5v3a2 2 0 0 0 2 2h7a2 2 0 0 0 2-2v-3" />
      </svg>
    </span>
  );

  return (
    <div
      ref={rootRef}
      className="relative wails-no-drag"
      onBlur={(e) => {
        if (e.relatedTarget && !e.currentTarget.contains(e.relatedTarget))
          closeCard();
      }}
      onMouseEnter={disabled ? undefined : handleMouseEnter}
      onMouseLeave={handleMouseLeave}
      onContextMenu={(event) => {
        if (
          event.currentTarget.firstElementChild?.contains(event.target as Node)
        )
          showMenu(event);
      }}
    >
      <Button
        isIconOnly
        aria-label={ariaLabel}
        aria-expanded={open}
        isDisabled={disabled}
        variant="ghost"
        onKeyDown={(event) => {
          if (
            event.key === "ContextMenu" ||
            (event.shiftKey && event.key === "F10")
          )
            showMenu(event);
        }}
        onPress={() => {
          if (pinned || menu) closeCard();
          else setPinned(true);
        }}
        className={`relative p-0 transition-colors hover:bg-surface-secondary ${buttonClass}`}
      >
        {isDownloading && <TaskProgressRing percent={percent} />}
        {iconNode}
      </Button>

      {open && menu && (
        <div
          role="group"
          aria-label={ariaLabel}
          className="absolute bottom-0 left-[calc(100%+8px)] z-[90] min-w-max rounded-xl border border-border/75 bg-overlay p-1 text-sm text-foreground shadow-xl"
        >
          <button
            type="button"
            autoFocus
            onClick={snoozeUpdate}
            className="flex items-center gap-2.5 w-full rounded-lg px-3 py-2 text-left hover:bg-surface-secondary focus-visible:bg-surface-secondary"
          >
            <LuClock className="text-muted" size={16} />
            {t("app_update.actions.remind_hour")}
          </button>
          <button
            type="button"
            onClick={ignoreUpdate}
            className="flex items-center gap-2.5 w-full rounded-lg px-3 py-2 text-left hover:bg-surface-secondary focus-visible:bg-surface-secondary"
          >
            <LuBan className="text-muted" size={16} />
            {t("settings.body.version.ignore")}
          </button>
        </div>
      )}
      {!menu && (
        <AnimatePresence>
          {open && (
            <motion.div
              initial={{ opacity: 0, y: 6, scale: 0.97 }}
              animate={{ opacity: 1, y: 0, scale: 1 }}
              exit={{ opacity: 0, y: 6, scale: 0.97 }}
              transition={{ duration: 0.16, ease: "easeOut" }}
              role="dialog"
              aria-label={ariaLabel}
              className="absolute bottom-0 left-[calc(100%+8px)] z-[90] w-[364px] max-h-[calc(100dvh-10rem)] max-w-[calc(100vw-5.5rem)] overflow-y-auto rounded-2xl border border-border/75 bg-overlay px-[18px] py-4 shadow-lg text-foreground"
            >
              <div className="flex items-center gap-2">
                <span className="font-semibold text-base">
                  {phase === "available" ? "LeviLauncher" : titleText}
                </span>
                <span
                  className="min-w-0 truncate text-[13px] text-muted tabular-nums"
                  title={
                    currentVersion ? currentVersion + " → " + version : version
                  }
                >
                  {version && "v" + version.replace(/^v/i, "")}
                  {isBeta && !/beta/i.test(version) && " Beta"}
                </span>
                {!isDownloading && !isApplying && (
                  <button
                    type="button"
                    aria-label={t("nav.more")}
                    onClick={showMenu}
                    className="ml-auto -mr-1 rounded-lg px-1.5 py-1 text-muted hover:text-foreground hover:bg-surface-secondary"
                  >
                    <LuEllipsis size={18} />
                  </button>
                )}
              </div>
              {phase === "available" && summary.length > 0 && (
                <ul className="mt-2 space-y-1 text-[13px] text-muted leading-5">
                  {summary.map((line, i) => (
                    <li key={i} className="flex items-center gap-2">
                      <span
                        aria-hidden
                        className="size-[3px] shrink-0 rounded-full bg-current"
                      />
                      <span className="truncate" title={line}>
                        {line}
                      </span>
                    </li>
                  ))}
                </ul>
              )}
              {isDownloading && (
                <ProgressBar
                  aria-label={t("updating.phase.download")}
                  size="sm"
                  value={percent}
                  isIndeterminate={progressIndeterminate}
                  className="mt-4 w-full"
                >
                  <ProgressBar.Track className="rounded-full">
                    <ProgressBar.Fill className="bg-brand-500" />
                  </ProgressBar.Track>
                </ProgressBar>
              )}
              {isReady && (
                <p className="mt-2 text-[13px] leading-5 text-muted">
                  {t(
                    macInstallerOpened
                      ? "updating.mac_installer_opened"
                      : isMac
                        ? "app_update.card.ready_hint_mac"
                        : "app_update.card.ready_hint",
                  )}
                </p>
              )}
              {isError && (
                <p className="mt-2 text-[13px] leading-5 text-danger">
                  {t(getAppUpdateErrorKey(errorCode))}
                </p>
              )}
              {!isApplying && (
                <div className="mt-4 flex flex-wrap items-center justify-end gap-2">
                  {isDownloading ? (
                    <>
                      <span className="mr-auto text-xs text-muted tabular-nums">
                        {total > 0
                          ? (percent ?? 0) + "%"
                          : formatMB(downloaded)}
                      </span>
                      <Button
                        size="sm"
                        variant="ghost"
                        className="text-muted rounded-lg"
                        onPress={cancelDownload}
                      >
                        {t("app_update.actions.cancel_download")}
                      </Button>
                    </>
                  ) : (
                    <>
                      {body && (
                        <button
                          type="button"
                          onClick={() => {
                            closeCard();
                            openChangelogModal();
                          }}
                          className="mr-auto flex items-center gap-1 py-1 text-xs text-muted hover:text-foreground"
                        >
                          {t("app_update.card.full_changelog")}
                          <LuChevronRight size={14} />
                        </button>
                      )}
                      <Button
                        size="sm"
                        variant={macInstallerOpened ? "secondary" : "primary"}
                        className="rounded-lg px-4 text-[13px] font-medium"
                        onPress={() =>
                          void (isReady ? applyUpdate() : startDownload())
                        }
                      >
                        {isReady
                          ? t(
                              isMac
                                ? "app_update.actions.open_installer_mac"
                                : "app_update.actions.restart_and_update",
                            )
                          : isError
                            ? t(
                                downloaded > 0 && downloaded < total
                                  ? "app_update.actions.resume"
                                  : "common.retry",
                              )
                            : t("app_update.actions.update")}
                      </Button>
                      {isReady && macInstallerOpened && (
                        <Button
                          size="sm"
                          variant="primary"
                          className="rounded-lg"
                          onPress={() => {
                            if (hasActivePackageTasks()) {
                              toast(t("app_update.busy"), {
                                variant: "warning",
                              });
                              return;
                            }
                            void minecraft.QuitLauncher();
                          }}
                        >
                          {t("common.quit_launcher")}
                        </Button>
                      )}
                    </>
                  )}
                </div>
              )}
            </motion.div>
          )}
        </AnimatePresence>
      )}
    </div>
  );
};
