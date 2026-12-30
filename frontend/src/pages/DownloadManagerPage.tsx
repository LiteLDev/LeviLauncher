import { Button, Card, Chip, ProgressBar, Tooltip } from "@heroui/react";

import React from "react";
import { useNavigate } from "react-router-dom";
import { ROUTES } from "@/constants/routes";
import { openDirectory } from "@/utils/explorer";
import { resolveInstallError } from "@/utils/installError";
import { FailureHelp } from "@/components/FailureHelp";
import { PageHeader } from "@/components/PageHeader";
import {
  isDownloadActive,
  isDownloadPending,
  isDownloadTerminal,
  useDownloads,
} from "@/utils/DownloadsContext";
import {
  buildTaskProgressSnapshot,
  usePackageTaskConsole,
} from "@/utils/PackageTaskConsoleContext";
import { PackageTaskProgressView } from "@/components/PackageTaskProgressView";
import { useTranslation } from "react-i18next";

import { motion } from "framer-motion";
import { PageContainer } from "@/components/PageContainer";
import { LAYOUT } from "@/constants/layout";
import { cn } from "@/utils/cn";
import { formatBytes, formatSpeed } from "@/utils/formatting";
import {
  FaDownload,
  FaTimes,
  FaCheckCircle,
  FaExclamationCircle,
  FaBoxOpen,
  FaRedo,
  FaPause,
  FaPlay,
} from "react-icons/fa";
import { LuPackage, LuTerminal, LuTrash2 } from "react-icons/lu";

type TaskCategory = "all" | "packages" | "downloads";
type StatusFilter = "all" | "active" | "done" | "failed";

export const DownloadManagerPage: React.FC = () => {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const [category, setCategory] = React.useState<TaskCategory>("all");
  const [filter, setFilter] = React.useState<StatusFilter>("all");
  const {
    downloads,
    cancelDownload,
    pauseDownload,
    resumeDownload,
    removeDownload,
    startDownload,
  } = useDownloads();
  const {
    tasks: packageTasks,
    cancelTask,
    retryTask,
    removeTask,
    clearCompletedTasks,
    inspectTask,
  } = usePackageTaskConsole();

  const matchesDownloadStatus = (status: string, value: StatusFilter) =>
    value === "all" ||
    (value === "active"
      ? isDownloadPending(status)
      : value === "done"
        ? status === "done"
        : ["error", "cancelled"].includes(status));

  const matchesPkgStatus = (status: string, value: StatusFilter) =>
    value === "all" ||
    (value === "active"
      ? status === "running"
      : value === "done"
        ? status === "success"
        : status === "failed" || status === "cancelled");

  const visibleDownloads =
    category === "packages"
      ? []
      : downloads.filter((task) => matchesDownloadStatus(task.status, filter));

  const visiblePackageTasks =
    category === "downloads"
      ? []
      : packageTasks.filter((task) => matchesPkgStatus(task.status, filter));

  const totalAll = downloads.length + packageTasks.length;
  const totalVisible = visibleDownloads.length + visiblePackageTasks.length;
  const settledPkgCount = packageTasks.filter(
    (task) => task.status === "success" || task.status === "cancelled",
  ).length;

  const countForStatus = (value: StatusFilter) => {
    const dlCount =
      category === "packages"
        ? 0
        : downloads.filter((task) => matchesDownloadStatus(task.status, value))
            .length;
    const pkgCount =
      category === "downloads"
        ? 0
        : packageTasks.filter((task) => matchesPkgStatus(task.status, value))
            .length;
    return dlCount + pkgCount;
  };

  return (
    <PageContainer className={LAYOUT.LIST_PAGE.PAGE}>
      <Card className={cn(LAYOUT.LIST_PAGE.HEADER, LAYOUT.GLASS_CARD.BASE)}>
        <Card.Content className="p-6">
          <PageHeader
            title={t("task_center.title")}
            description={t("task_center.description")}
            endContent={
              <div className="flex flex-wrap items-center gap-2">
                {settledPkgCount > 0 && (
                  <Button variant="secondary" onPress={clearCompletedTasks}>
                    <LuTrash2 size={15} />
                    {t("task_center.clear_completed")}
                  </Button>
                )}
                <Button
                  variant="primary"
                  onPress={() => navigate(ROUTES.download)}
                >
                  {t("audit.usability.browse_downloads")}
                </Button>
              </div>
            }
          />

          <div className="mt-4 flex flex-wrap items-center justify-between gap-3">
            <nav
              aria-label={t("audit.usability.download_filters")}
              className="flex flex-wrap gap-2"
            >
              {(["all", "active", "done", "failed"] as StatusFilter[]).map(
                (value) => (
                  <Button
                    key={value}
                    size="sm"
                    variant={filter === value ? "primary" : "secondary"}
                    aria-pressed={filter === value}
                    onPress={() => setFilter(value)}
                  >
                    {t(`audit.usability.download_${value}`)} (
                    {countForStatus(value)})
                  </Button>
                ),
              )}
            </nav>

            <div className="flex flex-wrap gap-1.5">
              {(
                [
                  { key: "all", label: t("task_center.category.all"), count: totalAll },
                  {
                    key: "packages",
                    label: t("task_center.category.packages"),
                    count: packageTasks.length,
                  },
                  {
                    key: "downloads",
                    label: t("task_center.category.downloads"),
                    count: downloads.length,
                  },
                ] as const
              ).map((item) => (
                <Button
                  key={item.key}
                  size="sm"
                  variant={category === item.key ? "secondary" : "ghost"}
                  className={cn(
                    "h-8 rounded-full px-3 text-xs",
                    category === item.key &&
                      "bg-brand-500/15 text-brand-600 dark:text-brand-400 font-semibold",
                  )}
                  onPress={() => setCategory(item.key)}
                >
                  {item.label} ({item.count})
                </Button>
              ))}
            </div>
          </div>
        </Card.Content>
      </Card>

      <div className={LAYOUT.LIST_PAGE.SCROLL}>
        {totalVisible === 0 && (
          <div
            role="status"
            className="flex flex-col items-center justify-center gap-4 py-20 text-muted"
          >
            <FaDownload size={48} className="mb-4 opacity-60" />
            <p>
              {t(
                totalAll === 0
                  ? "download_manager.no_downloads"
                  : "common.no_results",
              )}
            </p>
            {totalAll === 0 ? (
              <Button
                variant="primary"
                onPress={() => navigate(ROUTES.download)}
              >
                {t("audit.usability.browse_downloads")}
              </Button>
            ) : (
              <Button
                variant="secondary"
                onPress={() => {
                  setCategory("all");
                  setFilter("all");
                }}
              >
                {t("audit.usability.download_all")}
              </Button>
            )}
          </div>
        )}

        {visiblePackageTasks.map((task) => {
          const running = task.status === "running";
          const snapshot = buildTaskProgressSnapshot(task);
          return (
            <motion.div
              data-material-motion
              key={task.id}
              initial={{ opacity: 0, y: 10 }}
              animate={{ opacity: 1, y: 0 }}
            >
              <Card className={cn(LAYOUT.GLASS_CARD.BASE, "overflow-hidden")}>
                <Card.Content className="p-4 sm:p-6">
                  <div className="flex flex-col gap-4">
                    <div className="flex flex-wrap items-start justify-between gap-3">
                      <div className="flex min-w-0 flex-1 items-center gap-4">
                        <div className="p-3 rounded-2xl bg-indigo-500/15 text-indigo-600 dark:text-indigo-400 shrink-0">
                          <LuPackage size={24} />
                        </div>
                        <div className="min-w-0">
                          <h3
                            title={task.title}
                            className="text-lg font-bold text-foreground dark:text-zinc-100 truncate"
                          >
                            {task.title}
                          </h3>
                          <div className="mt-1 flex flex-wrap items-center gap-2 text-sm text-muted dark:text-zinc-400">
                            {task.status === "success" ? (
                              <Chip size="sm" variant="soft" color="success">
                                <FaCheckCircle />
                                <Chip.Label>
                                  {t("catalog.task_console.status_success")}
                                </Chip.Label>
                              </Chip>
                            ) : task.status === "failed" ? (
                              <Chip size="sm" variant="soft" color="danger">
                                <FaExclamationCircle />
                                <Chip.Label>
                                  {t("catalog.task_console.status_failed")}
                                </Chip.Label>
                              </Chip>
                            ) : task.status === "cancelled" ? (
                              <Chip size="sm" variant="soft" color="warning">
                                <Chip.Label>{t("common.cancelled")}</Chip.Label>
                              </Chip>
                            ) : (
                              <Chip size="sm" variant="soft" color="accent">
                                <Chip.Label>
                                  {t("catalog.task_console.status_running")}
                                </Chip.Label>
                              </Chip>
                            )}
                            {task.target && (
                              <>
                                <span>•</span>
                                <span className="font-mono text-xs">
                                  {task.target}
                                </span>
                              </>
                            )}
                            {task.summaryText && (
                              <>
                                <span>•</span>
                                <span className="text-xs">
                                  {task.summaryText}
                                </span>
                              </>
                            )}
                          </div>
                        </div>
                      </div>

                      <div className="flex shrink-0 items-center gap-2">
                        <Button
                          size="sm"
                          variant="secondary"
                          onPress={() => inspectTask(task.id)}
                        >
                          <LuTerminal size={14} />
                          {t("task_center.view_logs")}
                        </Button>
                        {running ? (
                          <Tooltip>
                            <Button
                              aria-label={t("common.cancel")}
                              isIconOnly
                              onPress={() => cancelTask(task.id)}
                              variant="danger-soft"
                              className="rounded-full"
                            >
                              <FaTimes />
                            </Button>
                            <Tooltip.Content>
                              {t("common.cancel")}
                            </Tooltip.Content>
                          </Tooltip>
                        ) : (
                          <>
                            {task.status === "failed" && task.canRetry && (
                              <Tooltip>
                                <Button
                                  isIconOnly
                                  aria-label={t("download_manager.actions.retry")}
                                  onPress={() => retryTask(task.id)}
                                  variant="secondary"
                                  className="rounded-full"
                                >
                                  <FaRedo />
                                </Button>
                                <Tooltip.Content>
                                  {t("download_manager.actions.retry")}
                                </Tooltip.Content>
                              </Tooltip>
                            )}
                            <Tooltip>
                              <Button
                                isIconOnly
                                aria-label={t("audit.primary.download.remove")}
                                onPress={() => removeTask(task.id)}
                                variant="ghost"
                                className={cn(
                                  "rounded-full",
                                  "text-muted hover:text-danger hover:bg-danger/10",
                                )}
                              >
                                <FaTimes />
                              </Button>
                              <Tooltip.Content>
                                {t("audit.primary.download.remove_hint")}
                              </Tooltip.Content>
                            </Tooltip>
                          </>
                        )}
                      </div>
                    </div>

                    {running && (
                      <PackageTaskProgressView snapshot={snapshot} />
                    )}

                    {task.status === "failed" && task.errorText && (
                      <div className="flex flex-col gap-3">
                        <div
                          role="alert"
                          className="text-sm text-rose-500 bg-rose-50 dark:bg-rose-900/20 p-3 rounded-2xl [overflow-wrap:anywhere]"
                        >
                          {task.errorText}
                        </div>
                        <FailureHelp
                          error={task.errorText}
                          topic="packages"
                          instance={task.target || undefined}
                          fallback="pkg_install"
                        />
                      </div>
                    )}
                  </div>
                </Card.Content>
              </Card>
            </motion.div>
          );
        })}

        {visibleDownloads.map((task) => {
          const active = isDownloadActive(task.status);
          const verifying = task.status === "verifying";
          const terminal = isDownloadTerminal(task.status);
          return (
            <motion.div
              data-material-motion
              key={task.dest}
              initial={{ opacity: 0, y: 10 }}
              animate={{ opacity: 1, y: 0 }}
            >
              <Card className={cn(LAYOUT.GLASS_CARD.BASE, "overflow-hidden")}>
                <Card.Content className="p-4 sm:p-6">
                  <div className="flex flex-col gap-4">
                    <div className="flex flex-wrap items-start justify-between gap-3">
                      <div className="flex min-w-0 flex-1 items-center gap-4">
                        <div className="p-3 rounded-2xl bg-brand-500 brand-primary-foreground shadow-lg shadow-brand-500/20">
                          <FaBoxOpen size={24} />
                        </div>
                        <div className="min-w-0">
                          <h3
                            title={task.fileName}
                            className="text-lg font-bold text-foreground dark:text-zinc-100 truncate"
                          >
                            {task.fileName ||
                              t("download_manager.unknown_file")}
                          </h3>
                          <div className="flex items-center gap-2 text-sm text-muted dark:text-zinc-400">
                            {task.status === "done" ? (
                              <Chip size="sm" variant="soft" color={"success"}>
                                {<FaCheckCircle />}
                                <Chip.Label>{t("common.completed")}</Chip.Label>
                              </Chip>
                            ) : task.status === "queued" ? (
                              <Chip size="sm" variant="soft" color={"default"}>
                                <Chip.Label>
                                  {t("download_manager.queue.queued")}
                                </Chip.Label>
                              </Chip>
                            ) : task.status === "paused" ? (
                              <Chip size="sm" variant="soft" color={"warning"}>
                                <Chip.Label>
                                  {t("download_manager.queue.paused")}
                                </Chip.Label>
                              </Chip>
                            ) : task.status === "cancelled" ? (
                              <Chip size="sm" variant="soft" color={"warning"}>
                                <Chip.Label>{t("common.cancelled")}</Chip.Label>
                              </Chip>
                            ) : task.error ? (
                              <Chip size="sm" variant="soft" color={"danger"}>
                                {<FaExclamationCircle />}
                                <Chip.Label>{t("common.error")}</Chip.Label>
                              </Chip>
                            ) : (
                              <Chip size="sm" variant="soft" color={"accent"}>
                                <Chip.Label>
                                  {t(
                                    verifying
                                      ? "audit.primary.download.verifying"
                                      : "common.downloading",
                                  )}
                                </Chip.Label>
                              </Chip>
                            )}
                            {active && !verifying && (
                              <>
                                <span>•</span>
                                <span className="font-mono">
                                  {formatSpeed(task.speed)}
                                </span>
                              </>
                            )}
                          </div>
                        </div>
                      </div>

                      {(active || task.status === "paused") &&
                        !verifying &&
                        task.status !== "starting" && (
                          <Tooltip>
                            <Button
                              aria-label={t(
                                task.status === "paused"
                                  ? "download_manager.queue.resume"
                                  : "download_manager.queue.pause",
                              )}
                              isIconOnly
                              onPress={() =>
                                task.status === "paused"
                                  ? resumeDownload(task.dest)
                                  : pauseDownload(task.dest)
                              }
                              variant={"secondary"}
                              className={"rounded-full"}
                            >
                              {task.status === "paused" ? (
                                <FaPlay />
                              ) : (
                                <FaPause />
                              )}
                            </Button>
                            <Tooltip.Content>
                              {t(
                                task.status === "paused"
                                  ? "download_manager.queue.resume"
                                  : "download_manager.queue.pause",
                              )}
                            </Tooltip.Content>
                          </Tooltip>
                        )}
                      {(active ||
                        task.status === "paused" ||
                        task.status === "queued") &&
                        !verifying && (
                          <Tooltip>
                            <Button
                              aria-label={t("audit.primary.download.cancel")}
                              isIconOnly
                              onPress={() => cancelDownload(task.dest)}
                              variant={"danger-soft"}
                              className={"rounded-full"}
                            >
                              <FaTimes />
                            </Button>
                            <Tooltip.Content>
                              {t("audit.primary.download.cancel")}
                            </Tooltip.Content>
                          </Tooltip>
                        )}
                      {terminal && (
                        <div className="flex shrink-0 flex-wrap gap-2">
                          {task.status === "done" && (
                            <>
                              {task.installer?.upgradeTarget && (
                                <Button
                                  variant="primary"
                                  onPress={() =>
                                    navigate(ROUTES.instanceSettings, {
                                      state: {
                                        name: task.installer!.upgradeTarget,
                                        tab: "manage",
                                        upgradeInstaller: {
                                          version: task.installer!.version,
                                          type: task.installer!.type,
                                          packageType:
                                            task.installer!.packageType,
                                          installerPath: task.dest,
                                        },
                                      },
                                    })
                                  }
                                >
                                  {t("download_manager.upgrade_prompt.confirm")}
                                </Button>
                              )}
                              {task.installer &&
                                !task.installer.upgradeTarget && (
                                  <Button
                                    variant="primary"
                                    onPress={() =>
                                      navigate(ROUTES.install, {
                                        state: {
                                          mirrorVersion:
                                            task.installer!.version,
                                          mirrorType: task.installer!.type,
                                          packageType:
                                            task.installer!.packageType,
                                          isLeviLaminaSupported:
                                            task.installer!
                                              .isLeviLaminaSupported,
                                          installerPath: task.dest,
                                          returnTo: ROUTES.downloadTasks,
                                        },
                                      })
                                    }
                                  >
                                    {t("audit.usability.install_download")}
                                  </Button>
                                )}
                              <Button
                                variant="secondary"
                                isDisabled={!/[\\/]/.test(task.dest)}
                                onPress={() => {
                                  const directory = task.dest.slice(
                                    0,
                                    Math.max(
                                      task.dest.lastIndexOf("/"),
                                      task.dest.lastIndexOf("\\"),
                                    ) + 1,
                                  );
                                  if (directory) void openDirectory(directory);
                                }}
                              >
                                {t("common.open_folder")}
                              </Button>
                            </>
                          )}
                          {(task.status === "cancelled" ||
                            task.status === "error") &&
                            task.url && (
                              <Tooltip>
                                <Button
                                  isIconOnly
                                  aria-label={t(
                                    "download_manager.actions.retry",
                                  )}
                                  onPress={() =>
                                    startDownload(
                                      task.url!,
                                      task.fileName,
                                      task.md5sum,
                                      task.installer,
                                    )
                                  }
                                  variant={"secondary"}
                                  className={"rounded-full"}
                                >
                                  <FaRedo />
                                </Button>
                                <Tooltip.Content>
                                  {t("download_manager.actions.retry")}
                                </Tooltip.Content>
                              </Tooltip>
                            )}
                          <Tooltip>
                            <Button
                              isIconOnly
                              aria-label={t("audit.primary.download.remove")}
                              onPress={() => removeDownload(task.dest)}
                              variant={"ghost"}
                              className={cn(
                                "rounded-full",
                                "text-muted hover:text-danger hover:bg-danger/10",
                              )}
                            >
                              <FaTimes />
                            </Button>
                            <Tooltip.Content>
                              {t("audit.primary.download.remove_hint")}
                            </Tooltip.Content>
                          </Tooltip>
                        </div>
                      )}
                    </div>

                    <div className="flex flex-col gap-2">
                      <div className="flex justify-between text-xs text-muted dark:text-zinc-400 font-medium">
                        <span>
                          {task.progress
                            ? formatBytes(task.progress.downloaded)
                            : "0 B"}
                        </span>
                        <span>
                          {task.progress
                            ? formatBytes(task.progress.total)
                            : "0 B"}
                        </span>
                      </div>
                      <ProgressBar
                        aria-label={t("audit.primary.download.progress", {
                          name: task.fileName,
                        })}
                        value={
                          task.progress && task.progress.total > 0
                            ? (task.progress.downloaded / task.progress.total) *
                              100
                            : 0
                        }
                        size="md"
                        isIndeterminate={
                          verifying ||
                          task.status === "queued" ||
                          (active &&
                            (!task.progress || task.progress.total === 0))
                        }
                      >
                        <ProgressBar.Track>
                          <ProgressBar.Fill className={"bg-brand-500"} />
                        </ProgressBar.Track>
                      </ProgressBar>
                    </div>

                    {task.error && (
                      <div className="flex flex-col gap-3">
                        <div
                          role="alert"
                          className="text-sm text-rose-500 bg-rose-50 dark:bg-rose-900/20 p-3 rounded-2xl [overflow-wrap:anywhere]"
                        >
                          {task.error.includes("ERR_UWP_")
                            ? resolveInstallError(task.error, t)
                            : task.error}
                        </div>
                        <FailureHelp
                          error={task.error}
                          topic="download"
                          fallback="download_network"
                        />
                      </div>
                    )}
                  </div>
                </Card.Content>
              </Card>
            </motion.div>
          );
        })}
      </div>
    </PageContainer>
  );
};
