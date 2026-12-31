import { normalizeIdentifierLookupKey } from "@/utils/modIntelligenceResolver";
import {
  ModalAction,
  ModalDescription,
  ModalNotice,
} from "@/components/ModalPrimitives";
import { PackageTaskProgressView } from "@/components/PackageTaskProgressView";
import { beginPackageTask } from "@/hooks/useAppNavigation";
import { FailureHelp } from "@/components/FailureHelp";
import { cn } from "@/utils/cn";
import { Button, Chip, toast } from "@heroui/react";

import React, {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
} from "react";

import { Clipboard, Events } from "@wailsio/runtime";
import { useTranslation } from "react-i18next";
import { getIntlLocale } from "@/utils/intlLocale";
import { LuChevronDown, LuChevronRight, LuTerminal } from "react-icons/lu";
import { UnifiedModal } from "@/components/UnifiedModal";
import * as minecraft from "bindings/github.com/liteldev/LeviLauncher/internal/app/minecraft";
import {
  EMPTY_PKG_PROGRESS_BARS,
  applyPackageProgressEvent,
  beginPackageTaskBars,
  clampPercentage,
  isLegacyPackageProgress,
  selectPackagePrimaryBar,
  selectPackageSecondaryBars,
  type PackageLegacyProgress,
  type PackageOuterProgress,
  type PackageProgressBarsState,
  type PackageProgressEventData,
  type PackageTaskProgressSnapshot,
} from "@/utils/packageTaskProgress";

export type PackageTaskAction =
  | "install"
  | "upgrade"
  | "downgrade"
  | "reinstall"
  | "update"
  | "uninstall"
  | "generic";
export type PackageTaskStatus =
  | "idle"
  | "running"
  | "success"
  | "failed"
  | "cancelled";
export type PackageTaskLogLevel = "info" | "success" | "warning" | "error";

export type PackageTaskLogItem = {
  id: string;
  timestamp: number;
  level: PackageTaskLogLevel;
  message: string;
};

// How a session is shown while it runs:
// - "progress" / "background" (default): runs in the background task queue
//   tracked by the bottom-left task indicator & task manager without blocking the UI;
// - "inline": also feeds <PackageTaskProgress/> inline on the caller's page;
// - "always": show progress immediately, keeping failures open for inspection;
// - "on_error": silent while running, recorded in background queue;
// - "never": silent, not opened on error.
export type PackageTaskFeedbackMode =
  | "background"
  | "progress"
  | "inline"
  | "always"
  | "on_error"
  | "never";

export type PackageBackgroundTask = {
  id: string;
  title: string;
  action: PackageTaskAction;
  target: string;
  status: Exclude<PackageTaskStatus, "idle">;
  startedAt: number;
  finishedAt?: number;
  bars: PackageProgressBarsState;
  outer: PackageOuterProgress | null;
  legacy: PackageLegacyProgress | null;
  logs: PackageTaskLogItem[];
  errorText: string;
  activeBackendTaskIds: string[];
  itemKeys: string[];
  canRetry: boolean;
  summaryText?: string;
};

type RunWithPackageTaskOptions = {
  action?: PackageTaskAction;
  title?: string;
  // Instance name the tasks run in; "" matches tasks of any target (e.g. the
  // cache clean, whose target is empty).
  target: string;
  methods?: string[];
  feedbackMode?: PackageTaskFeedbackMode;
  errorConsole?: boolean;
  itemKeys?: string[];
  onRetry?: () => Promise<void> | void;
  silentStartToast?: boolean;
};

type RunWithPackageTaskTools = {
  sessionId: string;
  addLog: (level: PackageTaskLogLevel, message: string) => void;
  setProgress: (percentage: number, message?: string) => void;
  // Outer count of a caller running one task per item: completed items
  // finished out of total; label names the item being worked on.
  setOuter: (completed: number, total: number, label?: string) => void;
  setTitle: (title: string) => void;
  setSummary: (summary: string) => void;
  signal: AbortSignal;
};

type PackageTaskConsoleContextValue = {
  runWithPackageTask: <T>(
    options: RunWithPackageTaskOptions,
    runner: (tools: RunWithPackageTaskTools) => Promise<T>,
  ) => Promise<T>;
  tasks: PackageBackgroundTask[];
  activeCount: number;
  failedCount: number;
  isTargetBusy: (target: string) => boolean;
  isItemBusy: (target: string, itemKey: string) => boolean;
  cancelTask: (taskId: string) => void;
  retryTask: (taskId: string) => void;
  removeTask: (taskId: string) => void;
  clearCompletedTasks: () => void;
  inspectTask: (taskId: string) => void;
};

type RuntimeEventEnvelope<T> = {
  data?: T;
};

type PackageTaskStartedEvent = {
  taskId?: string;
  method?: string;
  target?: string;
  packages?: string[];
  timestamp?: number;
};

type PackageTaskLogEvent = {
  taskId?: string;
  method?: string;
  target?: string;
  packages?: string[];
  timestamp?: number;
  level?: string;
  message?: string;
  raw?: string;
};

type PackageTaskProgressEvent = PackageProgressEventData & {
  method?: string;
  target?: string;
  packages?: string[];
  timestamp?: number;
};

type PackageTaskFinishedEvent = {
  taskId?: string;
  method?: string;
  target?: string;
  packages?: string[];
  timestamp?: number;
  success?: boolean;
  error?: string;
  stderr?: string;
  durationMs?: number;
};

type SessionMeta = {
  id: string;
  startedAt: number;
  targetNorm: string;
  itemKeys: string[];
  sessionBound: boolean;
  methodNormSet: Set<string>;
  trackedTaskIDs: Set<string>;
  retiredTaskIDs: Set<string>;
  feedbackMode: PackageTaskFeedbackMode;
  errorConsole: boolean;
  abortController: AbortController;
  onRetry?: () => Promise<void> | void;
  running: boolean;
  pendingFailureMessage: string;
};

const MAX_LOG_COUNT = 800;
const MAX_STORED_TASKS = 40;
const DEFAULT_FEEDBACK_MODE: PackageTaskFeedbackMode = "background";

const PackageTaskConsoleContext = createContext<PackageTaskConsoleContextValue>({
  runWithPackageTask: async <T,>(
    _options: RunWithPackageTaskOptions,
    runner: (tools: RunWithPackageTaskTools) => Promise<T>,
  ) =>
    runner({
      sessionId: "",
      addLog: () => {},
      setProgress: () => {},
      setOuter: () => {},
      setTitle: () => {},
      setSummary: () => {},
      signal: new AbortController().signal,
    }),
  tasks: [],
  activeCount: 0,
  failedCount: 0,
  isTargetBusy: () => false,
  isItemBusy: () => false,
  cancelTask: () => {},
  retryTask: () => {},
  removeTask: () => {},
  clearCompletedTasks: () => {},
  inspectTask: () => {},
});

const IDLE_PROGRESS_SNAPSHOT: PackageTaskProgressSnapshot = {
  status: "idle",
  target: "",
  primary: null,
  secondary: [],
  outer: null,
  legacy: null,
};

const PackageTaskProgressContext = createContext<PackageTaskProgressSnapshot>(
  IDLE_PROGRESS_SNAPSHOT,
);

const normalizeString = (value: unknown): string => String(value || "").trim();

const normalizeTarget = (value: unknown): string =>
  normalizeString(value).toLowerCase();

const normalizeMethod = (value: unknown): string =>
  normalizeString(value).toLowerCase();

const normalizeLogLevel = (value: unknown): PackageTaskLogLevel => {
  const normalized = normalizeString(value).toLowerCase();
  if (normalized === "success") return "success";
  if (normalized === "warning") return "warning";
  if (normalized === "error") return "error";
  return "info";
};

const getEventData = <T,>(event: unknown): T | null => {
  const envelope = event as RuntimeEventEnvelope<T>;
  if (!envelope || typeof envelope !== "object") return null;
  return (envelope.data || null) as T | null;
};

const parseErrorText = (error: unknown): string => {
  if (typeof error === "string") return normalizeString(error);
  if (error instanceof Error) return normalizeString(error.message);
  return normalizeString(error);
};

export const buildTaskProgressSnapshot = (
  task: PackageBackgroundTask | null | undefined,
): PackageTaskProgressSnapshot => {
  if (!task) return IDLE_PROGRESS_SNAPSHOT;
  return {
    status: task.status === "cancelled" ? "failed" : task.status,
    target: task.target,
    primary: selectPackagePrimaryBar(task.bars),
    secondary: selectPackageSecondaryBars(task.bars),
    outer: task.outer,
    legacy: task.legacy,
  };
};

export const estimatePackageTaskPercent = (
  task: PackageBackgroundTask,
): number | undefined => {
  if (task.status === "success") return 100;
  if (task.outer && task.outer.total > 0) {
    const primary = selectPackagePrimaryBar(task.bars);
    const subFraction =
      primary?.percentage !== undefined ? primary.percentage / 100 : 0;
    const combined =
      ((Math.min(task.outer.completed, task.outer.total) +
        (task.outer.completed < task.outer.total ? subFraction : 0)) /
        task.outer.total) *
      100;
    return clampPercentage(combined);
  }
  const primary = selectPackagePrimaryBar(task.bars);
  if (primary?.percentage !== undefined) {
    return clampPercentage(primary.percentage);
  }
  const secondary = selectPackageSecondaryBars(task.bars);
  const measuredSecondary = secondary.filter(
    (b) => b.percentage !== undefined,
  );
  if (measuredSecondary.length > 0) {
    const avg =
      measuredSecondary.reduce((sum, b) => sum + (b.percentage || 0), 0) /
      measuredSecondary.length;
    return clampPercentage(avg);
  }
  if (task.legacy) {
    return clampPercentage(task.legacy.percentage);
  }
  return undefined;
};

export const PackageTaskConsoleProvider: React.FC<{
  children: React.ReactNode;
}> = ({ children }) => {
  const { t } = useTranslation();

  const [tasks, setTasks] = useState<PackageBackgroundTask[]>([]);
  const [inspectedTaskId, setInspectedTaskId] = useState<string | null>(null);
  const [inlineSessionId, setInlineSessionId] = useState<string | null>(null);
  const [logExpanded, setLogExpanded] = useState<boolean>(true);

  const sessionsRef = useRef<Map<string, SessionMeta>>(new Map());
  const taskIdToSessionIdRef = useRef<Map<string, string>>(new Map());
  const sessionSeqRef = useRef<number>(0);
  const logSeqRef = useRef<number>(0);
  const logContainerRef = useRef<HTMLDivElement | null>(null);

  const defaultTitleForAction = useCallback(
    (action: PackageTaskAction, target: string) => {
      const base =
        action === "install"
          ? t("catalog.task_console.title_install")
          : action === "upgrade"
            ? t("catalog.task_console.title_upgrade")
            : action === "downgrade"
              ? t("catalog.task_console.title_downgrade")
              : action === "reinstall"
                ? t("catalog.task_console.title_reinstall")
                : action === "update"
                  ? t("catalog.task_console.title_update")
                  : action === "uninstall"
                    ? t("catalog.task_console.title_uninstall")
                    : t("catalog.task_console.title_generic");
      return target ? `${base} · ${target}` : base;
    },
    [t],
  );

  const updateTask = useCallback(
    (
      sessionId: string,
      updater: (task: PackageBackgroundTask) => PackageBackgroundTask,
    ) => {
      setTasks((prev) => {
        const idx = prev.findIndex((item) => item.id === sessionId);
        if (idx === -1) return prev;
        const next = [...prev];
        next[idx] = updater(prev[idx]);
        return next;
      });
    },
    [],
  );

  const appendLogToSession = useCallback(
    (sessionId: string, level: PackageTaskLogLevel, message: string) => {
      const normalizedMessage = normalizeString(message);
      if (!normalizedMessage) return;
      const logItem: PackageTaskLogItem = {
        id: `${Date.now()}-${++logSeqRef.current}`,
        timestamp: Date.now(),
        level,
        message: normalizedMessage,
      };
      updateTask(sessionId, (task) => {
        const nextLogs = [...task.logs, logItem];
        return {
          ...task,
          logs:
            nextLogs.length <= MAX_LOG_COUNT
              ? nextLogs
              : nextLogs.slice(nextLogs.length - MAX_LOG_COUNT),
        };
      });
    },
    [updateTask],
  );

  useEffect(() => {
    const retained = new Set(tasks.map((task) => task.id));
    for (const [id, session] of sessionsRef.current) {
      if (session.running || retained.has(id)) continue;
      for (const taskId of session.trackedTaskIDs) taskIdToSessionIdRef.current.delete(taskId);
      sessionsRef.current.delete(id);
    }
  }, [tasks]);

  const matchSessionForEvent = useCallback(
    (
      backendTaskId: string,
      targetValue: string,
      methodValue: string,
      timestampValue: number,
    ): SessionMeta | null => {
      if (backendTaskId) {
        const mappedId = taskIdToSessionIdRef.current.get(backendTaskId);
        if (mappedId) {
          const existing = sessionsRef.current.get(mappedId);
          if (existing) return existing.running ? existing : null;
        }
      }

      const separator = backendTaskId.indexOf("/");
      if (separator >= 0) {
        const session = sessionsRef.current.get(backendTaskId.slice(0, separator));
        if (!session?.running) return null;
        session.trackedTaskIDs.add(backendTaskId);
        taskIdToSessionIdRef.current.set(backendTaskId, session.id);
        if (session.abortController.signal.aborted) void minecraft.CancelPackageTask(backendTaskId);
        return session;
      }
      const targetNorm = normalizeTarget(targetValue);
      const methodNorm = normalizeMethod(methodValue);

      // Prefer a currently running session whose target and method match.
      let best: SessionMeta | null = null;
      for (const session of sessionsRef.current.values()) {
        if (!session.running || session.sessionBound) continue;
        if (timestampValue > 0 && timestampValue + 50 < session.startedAt) {
          continue;
        }
        if (session.targetNorm && targetNorm !== session.targetNorm) {
          continue;
        }
        if (
          session.methodNormSet.size > 0 &&
          methodNorm &&
          !session.methodNormSet.has(methodNorm)
        ) {
          continue;
        }
        if (!best || session.startedAt > best.startedAt) {
          best = session;
        }
      }

      if (best && backendTaskId) {
        best.trackedTaskIDs.add(backendTaskId);
        taskIdToSessionIdRef.current.set(backendTaskId, best.id);
      }
      return best;
    },
    [],
  );

  const runWithPackageTask = useCallback(
    async <T,>(
      options: RunWithPackageTaskOptions,
      runner: (tools: RunWithPackageTaskTools) => Promise<T>,
    ): Promise<T> => {
      const startedAt = Date.now();
      const targetName = normalizeString(options.target);
      const action: PackageTaskAction = options.action || "generic";
      const feedbackMode: PackageTaskFeedbackMode =
        options.feedbackMode || DEFAULT_FEEDBACK_MODE;
      const errorConsole =
        feedbackMode !== "never" && options.errorConsole !== false;
      const methodNormSet = new Set(
        (options.methods || [])
          .map((method) => normalizeMethod(method))
          .filter(Boolean),
      );
      const sessionId = `pkg-session-${startedAt}-${++sessionSeqRef.current}`;
      const abortController = new AbortController();

      const meta: SessionMeta = {
        id: sessionId,
        startedAt,
        targetNorm: normalizeTarget(targetName),
        itemKeys: (options.itemKeys || []).map(normalizeIdentifierLookupKey).filter(Boolean),
        sessionBound: action === "update",
        methodNormSet,
        trackedTaskIDs: new Set(),
        retiredTaskIDs: new Set(),
        feedbackMode,
        errorConsole,
        abortController,
        onRetry: options.onRetry,
        running: true,
        pendingFailureMessage: "",
      };
      sessionsRef.current.set(sessionId, meta);

      const initialTask: PackageBackgroundTask = {
        id: sessionId,
        title:
          normalizeString(options.title) ||
          defaultTitleForAction(action, targetName),
        action,
        target: targetName,
        status: "running",
        startedAt,
        bars: EMPTY_PKG_PROGRESS_BARS,
        outer: null,
        legacy: null,
        logs: [
          {
            id: `${startedAt}-${++logSeqRef.current}`,
            timestamp: startedAt,
            level: "info",
            message: t("catalog.task_console.waiting_start"),
          },
        ],
        errorText: "",
        activeBackendTaskIds: [],
        itemKeys: meta.itemKeys,
        canRetry: typeof options.onRetry === "function",
      };

      setTasks((prev) => {
        const next = [initialTask, ...prev];
        if (next.length <= MAX_STORED_TASKS) return next;
        // Keep all running tasks plus the newest completed ones.
        const runningList = next.filter((item) => item.status === "running");
        const settledList = next
          .filter((item) => item.status !== "running")
          .slice(0, Math.max(0, MAX_STORED_TASKS - runningList.length));
        return [...runningList, ...settledList];
      });

      if (feedbackMode === "inline") {
        setInlineSessionId(sessionId);
      } else if (feedbackMode === "always") {
        setLogExpanded(true);
        setInspectedTaskId(sessionId);
      }

      const tools: RunWithPackageTaskTools = {
        sessionId,
        addLog: (level, message) => {
          appendLogToSession(sessionId, level, message);
        },
        setProgress: (percentage, message) => {
          updateTask(sessionId, (task) => ({
            ...task,
            legacy: {
              percentage: clampPercentage(percentage),
              message: normalizeString(message),
            },
          }));
        },
        setOuter: (completed, total, label) => {
          const safeTotal = Math.max(0, Math.floor(Number(total) || 0));
          if (safeTotal <= 0) {
            updateTask(sessionId, (task) => ({ ...task, outer: null }));
            return;
          }
          const safeCompleted = Math.max(
            0,
            Math.min(safeTotal, Math.floor(Number(completed) || 0)),
          );
          for (const id of meta.trackedTaskIDs) meta.retiredTaskIDs.add(id);
          updateTask(sessionId, (task) => ({
            ...task,
            bars:
              safeCompleted < safeTotal ? EMPTY_PKG_PROGRESS_BARS : task.bars,
            legacy: safeCompleted < safeTotal ? null : task.legacy,
            outer: {
              completed: safeCompleted,
              current: Math.min(safeTotal, safeCompleted + 1),
              total: safeTotal,
              label: normalizeString(label),
            },
          }));
        },
        setTitle: (title) => {
          const nextTitle = normalizeString(title);
          if (!nextTitle) return;
          updateTask(sessionId, (task) => ({ ...task, title: nextTitle }));
        },
        setSummary: (summary) => {
          const nextSummary = normalizeString(summary);
          updateTask(sessionId, (task) => ({
            ...task,
            summaryText: nextSummary,
          }));
        },
        signal: abortController.signal,
      };

      const endTask = beginPackageTask();
      let keepErrorOpen = false;
      try {
        const result = await runner(tools);
        meta.running = false;
        const wasAborted = abortController.signal.aborted;
        updateTask(sessionId, (task) => ({
          ...task,
          status: wasAborted ? "cancelled" : "success",
          finishedAt: Date.now(),
          activeBackendTaskIds: [],
        }));
        return result;
      } catch (error) {
        meta.running = false;
        const parsed =
          parseErrorText(error) ||
          normalizeString(meta.pendingFailureMessage) ||
          t("common.error");
        const isCancelled =
          abortController.signal.aborted ||
          parsed.includes("ERR_PKG_TASK_CANCELLED");
        keepErrorOpen = !isCancelled && errorConsole;
        appendLogToSession(
          sessionId,
          isCancelled ? "warning" : "error",
          isCancelled ? t("common.cancelled") : parsed,
        );
        updateTask(sessionId, (task) => ({
          ...task,
          status: isCancelled ? "cancelled" : "failed",
          finishedAt: Date.now(),
          errorText: isCancelled ? "" : parsed,
          activeBackendTaskIds: [],
        }));
        throw error;
      } finally {
        if (feedbackMode === "always" && !keepErrorOpen) {
          setInspectedTaskId((id) => id === sessionId ? null : id);
        }
        endTask();
      }
    },
    [appendLogToSession, defaultTitleForAction, t, updateTask],
  );

  useEffect(() => {
    const offs: Array<() => void> = [];

    offs.push(
      Events.On("package_task_started", (event: unknown) => {
        const data = getEventData<PackageTaskStartedEvent>(event);
        if (!data) return;

        const taskID = normalizeString(data.taskId);
        const method = normalizeString(data.method);
        const targetValue = normalizeString(data.target);
        const timestampValue = Number(data.timestamp || 0);

        if (!taskID) return;
        const session = matchSessionForEvent(
          taskID,
          targetValue,
          method,
          timestampValue,
        );
        if (!session || session.retiredTaskIDs.has(taskID)) return;

        updateTask(session.id, (task) => ({
          ...task,
          bars: beginPackageTaskBars(task.bars, taskID),
          activeBackendTaskIds: task.activeBackendTaskIds.includes(taskID)
            ? task.activeBackendTaskIds
            : [...task.activeBackendTaskIds, taskID],
        }));

        const packages = Array.isArray(data.packages)
          ? data.packages.map((item) => normalizeString(item)).filter(Boolean)
          : [];
        const packageText = packages.length > 0 ? packages.join(", ") : method;
        appendLogToSession(session.id, "info", packageText);
      }),
    );

    offs.push(
      Events.On("package_task_log", (event: unknown) => {
        const data = getEventData<PackageTaskLogEvent>(event);
        if (!data) return;

        const taskID = normalizeString(data.taskId);
        const method = normalizeString(data.method);
        const targetValue = normalizeString(data.target);
        const timestampValue = Number(data.timestamp || 0);

        const session = matchSessionForEvent(
          taskID,
          targetValue,
          method,
          timestampValue,
        );
        if (!session) return;

        const message =
          normalizeString(data.message) || normalizeString(data.raw);
        if (!message) return;
        appendLogToSession(session.id, normalizeLogLevel(data.level), message);
      }),
    );

    offs.push(
      Events.On("package_task_progress", (event: unknown) => {
        const data = getEventData<PackageTaskProgressEvent>(event);
        if (!data) return;

        const taskID = normalizeString(data.taskId);
        const method = normalizeString(data.method);
        const targetValue = normalizeString(data.target);
        const timestampValue = Number(data.timestamp || 0);

        const session = matchSessionForEvent(
          taskID,
          targetValue,
          method,
          timestampValue,
        );
        if (!session) return;
        if (taskID && session.retiredTaskIDs.has(taskID)) return;

        if (isLegacyPackageProgress(data)) {
          updateTask(session.id, (task) => ({
            ...task,
            legacy: {
              percentage: clampPercentage(data.percentage || 0),
              message: normalizeString(data.message),
            },
          }));
          return;
        }
        updateTask(session.id, (task) => ({
          ...task,
          bars: applyPackageProgressEvent(task.bars, data),
        }));
      }),
    );

    offs.push(
      Events.On("package_task_finished", (event: unknown) => {
        const data = getEventData<PackageTaskFinishedEvent>(event);
        if (!data) return;

        const taskID = normalizeString(data.taskId);
        const method = normalizeString(data.method);
        const targetValue = normalizeString(data.target);
        const timestampValue = Number(data.timestamp || 0);

        const session = matchSessionForEvent(
          taskID,
          targetValue,
          method,
          timestampValue,
        );
        if (!session) return;

        if (taskID) {
          updateTask(session.id, (task) => ({
            ...task,
            activeBackendTaskIds: task.activeBackendTaskIds.filter(
              (id) => id !== taskID,
            ),
          }));
        }

        if (data.success) {
          session.pendingFailureMessage = "";
          appendLogToSession(session.id, "info", `${method || "task"} finished`);
          return;
        }

        const eventError = normalizeString(data.error);
        const failureMessage = eventError || t("common.error");
        if (eventError) {
          appendLogToSession(
            session.id,
            eventError.includes("ERR_PKG_TASK_CANCELLED") ? "warning" : "error",
            eventError,
          );
        }
        session.pendingFailureMessage = failureMessage;
      }),
    );

    return () => {
      for (const off of offs) {
        try {
          off();
        } catch {}
      }
    };
  }, [appendLogToSession, matchSessionForEvent, t, updateTask]);

  const cancelTask = useCallback(
    (taskId: string) => {
      const session = sessionsRef.current.get(taskId);
      if (!session || !session.running) return;
      session.abortController.abort();
      appendLogToSession(taskId, "warning", t("download_manager.cancelling"));
      for (const backendId of session.trackedTaskIDs) {
        if (!session.retiredTaskIDs.has(backendId)) {
          void minecraft?.CancelPackageTask?.(backendId);
        }
      }
    },
    [appendLogToSession, t],
  );

  const retryTask = useCallback((taskId: string) => {
    const session = sessionsRef.current.get(taskId);
    if (!session?.onRetry) return;
    void session.onRetry();
  }, []);

  const removeTask = useCallback((taskId: string) => {
    setTasks((prev) =>
      prev.filter((item) => item.id !== taskId || item.status === "running"),
    );
    setInspectedTaskId((prev) => (prev === taskId ? null : prev));
  }, []);

  const clearCompletedTasks = useCallback(() => {
    setTasks((prev) => prev.filter((item) => item.status === "running" || item.status === "failed"));
  }, []);

  const inspectTask = useCallback((taskId: string) => {
    setInspectedTaskId(taskId);
    setLogExpanded(true);
  }, []);

  const activeCount = useMemo(
    () => tasks.filter((item) => item.status === "running").length,
    [tasks],
  );

  const failedCount = useMemo(
    () => tasks.filter((item) => item.status === "failed").length,
    [tasks],
  );

  const busyTargets = useMemo(() => {
    const set = new Set<string>();
    for (const task of tasks) {
      if (task.status === "running" && task.target) {
        set.add(normalizeTarget(task.target));
      }
    }
    return set;
  }, [tasks]);

  const isTargetBusy = useCallback(
    (target: string) => {
      const norm = normalizeTarget(target);
      return Boolean(norm && busyTargets.has(norm));
    },
    [busyTargets],
  );

  const isItemBusy = useCallback(
    (target: string, itemKey: string) => {
      const targetNorm = normalizeTarget(target);
      const keyNorm = normalizeIdentifierLookupKey(itemKey);
      if (!targetNorm || !keyNorm) return false;
      // Reserve keys synchronously, including a second click before React commits.
      for (const session of sessionsRef.current.values()) {
        if (session.running && session.targetNorm === targetNorm && session.itemKeys.includes(keyNorm)) return true;
      }
      return false;
    },
    [],
  );

  const inspectedTask = useMemo(
    () =>
      inspectedTaskId
        ? tasks.find((item) => item.id === inspectedTaskId) || null
        : null,
    [inspectedTaskId, tasks],
  );

  const inlineTask = useMemo(() => {
    if (inlineSessionId) {
      const found = tasks.find((item) => item.id === inlineSessionId);
      if (found && found.status === "running") return found;
    }
    return tasks.find((item) => item.status === "running") || null;
  }, [inlineSessionId, tasks]);

  const inlineSnapshot = useMemo(
    () => buildTaskProgressSnapshot(inlineTask),
    [inlineTask],
  );

  const inspectedSnapshot = useMemo(
    () => buildTaskProgressSnapshot(inspectedTask),
    [inspectedTask],
  );

  useEffect(() => {
    if (!logContainerRef.current) return;
    logContainerRef.current.scrollTop = logContainerRef.current.scrollHeight;
  }, [inspectedTask?.logs, logExpanded]);

  const handleCopyLogs = useCallback(async () => {
    if (!inspectedTask) return;
    const statusLabel =
      inspectedTask.status === "failed"
        ? t("catalog.task_console.status_failed")
        : inspectedTask.status === "success"
          ? t("catalog.task_console.status_success")
          : inspectedTask.status === "cancelled"
            ? t("common.cancelled")
            : t("catalog.task_console.status_running");

    const lines: string[] = [];
    lines.push(`${inspectedTask.title}`);
    lines.push(
      `${t("catalog.task_console.target_label")}: ${inspectedTask.target || "-"}`,
    );
    lines.push(`${t("catalog.task_console.status_running")}: ${statusLabel}`);
    if (inspectedTask.errorText) {
      lines.push(
        `${t("catalog.task_console.status_failed")}: ${inspectedTask.errorText}`,
      );
    }
    lines.push("");
    for (const item of inspectedTask.logs) {
      const time = new Date(item.timestamp).toLocaleTimeString(getIntlLocale());
      lines.push(`[${time}] [${item.level}] ${item.message}`);
    }

    try {
      await Clipboard.SetText(lines.join("\n"));
      toast(t("common.success"), {
        variant: "success",
        description: t("catalog.task_console.copy_success"),
        timeout: 2000,
      });
    } catch {
      toast(t("common.error"), {
        variant: "danger",
        description: t("common.error"),
        timeout: 2000,
      });
    }
  }, [inspectedTask, t]);

  const contextValue = useMemo<PackageTaskConsoleContextValue>(
    () => ({
      runWithPackageTask,
      tasks,
      activeCount,
      failedCount,
      isTargetBusy,
      isItemBusy,
      cancelTask,
      retryTask,
      removeTask,
      clearCompletedTasks,
      inspectTask,
    }),
    [
      activeCount,
      cancelTask,
      clearCompletedTasks,
      failedCount,
      inspectTask,
      isItemBusy,
      isTargetBusy,
      removeTask,
      retryTask,
      runWithPackageTask,
      tasks,
    ],
  );

  const modalType =
    inspectedTask?.status === "failed"
      ? ("error" as const)
      : inspectedTask?.status === "success"
        ? ("success" as const)
        : ("primary" as const);

  const modalStatusText =
    inspectedTask?.status === "failed"
      ? t("catalog.task_console.status_failed")
      : inspectedTask?.status === "success"
        ? t("catalog.task_console.status_success")
        : inspectedTask?.status === "cancelled"
          ? t("common.cancelled")
          : t("catalog.task_console.status_running");

  const modalChipColor =
    inspectedTask?.status === "failed"
      ? ("danger" as const)
      : inspectedTask?.status === "success"
        ? ("success" as const)
        : inspectedTask?.status === "cancelled"
          ? ("warning" as const)
          : ("accent" as const);

  const closeInspectModal = useCallback(() => {
    setInspectedTaskId(null);
  }, []);

  return (
    <PackageTaskConsoleContext.Provider value={contextValue}>
      <PackageTaskProgressContext.Provider value={inlineSnapshot}>
        {children}
        <UnifiedModal
          size="wide"
          isOpen={Boolean(inspectedTask)}
          onOpenChange={(nextOpen) => {
            if (!nextOpen) closeInspectModal();
          }}
          type={modalType}
          scrollBehavior="inside"
          icon={<LuTerminal size={24} />}
          title={inspectedTask?.title || t("catalog.task_console.title_generic")}
          isDismissable
          footer={
            inspectedTask ? (
              <div className="flex w-full flex-wrap items-center justify-end gap-2">
                <ModalAction
                  onPress={() => void handleCopyLogs()}
                  variant="secondary"
                >
                  {t("catalog.task_console.copy_logs")}
                </ModalAction>
                {inspectedTask.status === "running" ? (
                  <ModalAction
                    onPress={() => cancelTask(inspectedTask.id)}
                    variant="danger-soft"
                  >
                    {t("common.cancel")}
                  </ModalAction>
                ) : inspectedTask.status === "failed" &&
                  inspectedTask.canRetry ? (
                  <ModalAction
                    onPress={() => {
                      const id = inspectedTask.id;
                      closeInspectModal();
                      retryTask(id);
                    }}
                    variant="primary"
                  >
                    {t("common.retry")}
                  </ModalAction>
                ) : null}
                <ModalAction
                  onPress={closeInspectModal}
                  variant={
                    inspectedTask.status === "running" ? "primary" : "secondary"
                  }
                >
                  {t("catalog.task_console.close")}
                </ModalAction>
              </div>
            ) : null
          }
        >
          {inspectedTask ? (
            <div className="flex h-[min(54vh,32rem)] min-h-[15rem] flex-col gap-3">
              <div className="flex min-w-0 shrink-0 items-center gap-2 text-sm">
                <span className="shrink-0 text-muted dark:text-zinc-400">
                  {t("catalog.task_console.target_label")}:
                </span>
                <span className="min-w-0 truncate font-mono">
                  {inspectedTask.target || "-"}
                </span>
                <Chip size="sm" variant="soft" color={modalChipColor}>
                  <Chip.Label>{modalStatusText}</Chip.Label>
                </Chip>
              </div>

              <div className="flex min-h-0 shrink flex-col gap-2">
                <div className="shrink-0 text-xs text-muted dark:text-zinc-400">
                  {t("catalog.task_console.progress_label")}
                </div>
                <div className="min-h-0 overflow-y-auto custom-scrollbar">
                  <PackageTaskProgressView snapshot={inspectedSnapshot} />
                </div>
              </div>

              {inspectedTask.errorText ? (
                <div className="flex max-h-[50%] shrink-0 flex-col gap-2 overflow-y-auto custom-scrollbar">
                  <ModalNotice
                    tone="danger"
                    role="alert"
                    className="whitespace-pre-wrap break-all"
                  >
                    {inspectedTask.errorText}
                  </ModalNotice>
                  <FailureHelp
                    error={inspectedTask.errorText}
                    topic="packages"
                    instance={inspectedTask.target || undefined}
                    fallback="pkg_install"
                    onLeave={closeInspectModal}
                  />
                </div>
              ) : null}

              <div className="flex min-h-[7rem] flex-1 flex-col space-y-1">
                <div className="flex items-center justify-between">
                  <Button
                    size="sm"
                    variant="ghost"
                    className="-ml-2 h-7 px-2 text-xs text-muted"
                    onPress={() => setLogExpanded((v) => !v)}
                  >
                    {logExpanded ? (
                      <LuChevronDown size={14} />
                    ) : (
                      <LuChevronRight size={14} />
                    )}
                    {t("catalog.task_console.log_title")} (
                    {inspectedTask.logs.length})
                  </Button>
                </div>
                {logExpanded ? (
                  <div
                    ref={logContainerRef}
                    className="min-h-0 flex-1 overflow-y-auto custom-scrollbar rounded-xl border border-border dark:border-zinc-700 bg-surface-secondary/50 dark:bg-surface-secondary/60 px-3 py-2"
                  >
                    {inspectedTask.logs.length === 0 ? (
                      <div className="text-xs text-muted dark:text-zinc-500">
                        {t("catalog.task_console.no_output")}
                      </div>
                    ) : (
                      <div className="flex flex-col gap-1">
                        {inspectedTask.logs.map((item) => (
                          <div
                            key={item.id}
                            className={cn(
                              "text-xs font-mono whitespace-pre-wrap break-all",
                              item.level === "error"
                                ? "text-rose-600 dark:text-rose-400"
                                : item.level === "warning"
                                  ? "text-amber-600 dark:text-amber-400"
                                  : item.level === "success"
                                    ? "text-green-600 dark:text-green-400"
                                    : "text-foreground dark:text-zinc-200",
                            )}
                          >
                            [
                            {new Date(item.timestamp).toLocaleTimeString(
                              getIntlLocale(),
                            )}
                            ] {item.message}
                          </div>
                        ))}
                      </div>
                    )}
                  </div>
                ) : null}
              </div>
            </div>
          ) : null}
        </UnifiedModal>
      </PackageTaskProgressContext.Provider>
    </PackageTaskConsoleContext.Provider>
  );
};

export const usePackageTaskConsole = (): PackageTaskConsoleContextValue =>
  useContext(PackageTaskConsoleContext);

export const usePackageTaskProgress = (): PackageTaskProgressSnapshot =>
  useContext(PackageTaskProgressContext);

export const PackageTaskProgress: React.FC<{ className?: string }> = ({
  className,
}) => {
  const snapshot = usePackageTaskProgress();
  if (snapshot.status !== "running") return null;
  return <PackageTaskProgressView snapshot={snapshot} className={className} />;
};
