import { Button, Tooltip } from "@heroui/react";
import React, { useMemo } from "react";
import { useTranslation } from "react-i18next";
import { useLocation } from "react-router-dom";
import { TaskProgressRing } from "@/components/TaskProgressRing";
import { ROUTES, isRouteActive } from "@/constants/routes";
import { cn } from "@/utils/cn";
import {
  isDownloadActive,
  isDownloadPending,
  useDownloads,
} from "@/utils/DownloadsContext";
import {
  estimatePackageTaskPercent,
  usePackageTaskConsole,
} from "@/utils/PackageTaskConsoleContext";

interface DownloadIndicatorProps {
  buttonClass: string;
  navLocked: boolean;
  tryNavigate: (path: string | number) => void;
}

export const DownloadIndicator: React.FC<DownloadIndicatorProps> = ({
  buttonClass,
  navLocked,
  tryNavigate,
}) => {
  const { t } = useTranslation();
  const { pathname } = useLocation();
  const selected = isRouteActive(pathname, ROUTES.downloadTasks);
  const { downloads } = useDownloads();
  const {
    tasks: packageTasks,
    activeCount: activePkgCount,
    failedCount: failedPkgCount,
  } = usePackageTaskConsole();

  const totalPending =
    downloads.filter((dl) => isDownloadPending(dl.status)).length + activePkgCount;
  const failedCount =
    downloads.filter((dl) => dl.status === "error").length + failedPkgCount;

  const { totalActive, percent } = useMemo(() => {
    const active = downloads.filter((dl) => isDownloadActive(dl.status));
    const samples: number[] = [];
    let dlDone = 0;
    let dlTotal = 0;
    for (const dl of active) {
      dlDone += dl.progress?.downloaded || 0;
      dlTotal += dl.progress?.total || 0;
    }
    if (dlTotal > 0) {
      samples.push(Math.min(100, Math.round((dlDone / dlTotal) * 100)));
    }
    for (const task of packageTasks) {
      if (task.status !== "running") continue;
      const pct = estimatePackageTaskPercent(task);
      if (pct !== undefined) samples.push(pct);
    }
    const sum = samples.reduce((a, b) => a + b, 0);
    return {
      totalActive: active.length + activePkgCount,
      percent: samples.length ? Math.max(0, Math.min(100, Math.round(sum / samples.length))) : undefined,
    };
  }, [downloads, packageTasks, activePkgCount]);

  const label = t("download_manager.title");
  const status = totalActive > 0
    ? t("task_center.indicator.running", { count: totalActive })
    : failedCount > 0
      ? t("task_center.indicator.failed", { count: failedCount })
      : "";
  const title = [label, status, percent === undefined ? "" : `${percent}%`]
    .filter(Boolean)
    .join(" · ");

  return (
    <Tooltip delay={350} closeDelay={0}>
      <Button
        isIconOnly
        variant={selected ? "secondary" : "ghost"}
        aria-label={title}
        aria-current={selected ? "page" : undefined}
        isDisabled={navLocked}
        onPress={() => {
          if (!selected) tryNavigate(ROUTES.downloadTasks);
        }}
        className={cn(
          "relative p-0 wails-no-drag transition-colors",
          buttonClass,
          selected ? "bg-brand-500/10" : "hover:bg-surface-secondary",
        )}
      >
        {totalActive > 0 && <TaskProgressRing percent={percent} />}
        <svg
          aria-hidden="true"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          strokeWidth="2.5"
          strokeLinecap="round"
          strokeLinejoin="round"
          className={cn(
            totalActive > 0 ? "size-4 text-brand-foreground" : "size-5",
            failedCount > 0 && totalActive === 0 && "text-danger",
          )}
        >
          <path d="M3 5h10M3 11h6M3 17h5M17 9v11m-4-4 4 4 4-4" />
        </svg>
        {totalPending > 0 && (
          <span
            aria-hidden="true"
            className="pointer-events-none absolute right-0 top-0 flex h-4 min-w-4 items-center justify-center rounded-full bg-brand-600 px-1 text-[10px] font-bold leading-none text-white"
          >
            {totalPending > 99 ? "99+" : totalPending}
          </span>
        )}
      </Button>
      <Tooltip.Content placement="right">{title}</Tooltip.Content>
    </Tooltip>
  );
};
