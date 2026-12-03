// Progress bars of the package manager tasks, built from package_task_progress events. Every value
// shown comes from a measured event (bytes, objects, files, packages); nothing
// here is derived from elapsed time.

export type PackageProgressStage =
  | "task"
  | "resolve"
  | "git_fetch"
  | "download"
  | "extract"
  | "place"
  | "scripts"
  | "remove"
  | "cache_clean"
  | "";

export type PackageProgressUnit =
  | "bytes"
  | "files"
  | "objects"
  | "blobs"
  | "packages"
  | "commands"
  | "";

export type PackageProgressEventData = {
  taskId?: string;
  progressId?: string;
  message?: string;
  percentage?: number;
  stage?: string;
  package?: string;
  current?: number;
  total?: number;
  unit?: string;
  item?: string;
  done?: boolean;
  indeterminate?: boolean;
};

export type PackageProgressBar = {
  key: string;
  taskId: string;
  progressId: string;
  stage: PackageProgressStage;
  packageName: string;
  message: string;
  current: number;
  total: number;
  unit: PackageProgressUnit;
  item: string;
  // In [0, 100]; undefined while the total is unknown (indeterminate).
  percentage: number | undefined;
  done: boolean;
  order: number;
};

export type PackageOuterProgress = {
  // Items finished so far, the item being worked on (1-based) and the count.
  completed: number;
  current: number;
  total: number;
  label: string;
};

export type PackageLegacyProgress = {
  percentage: number;
  message: string;
};

export type PackageTaskProgressSnapshot = {
  status: "idle" | "running" | "success" | "failed";
  target: string;
  primary: PackageProgressBar | null;
  secondary: PackageProgressBar[];
  outer: PackageOuterProgress | null;
  legacy: PackageLegacyProgress | null;
};

export type PackageProgressBarsState = {
  // The task whose bars are shown; a composite call runs several tasks in
  // sequence and the latest one replaces the bars of the previous one.
  taskId: string;
  bars: Record<string, PackageProgressBar>;
  order: number;
};

export const EMPTY_PKG_PROGRESS_BARS: PackageProgressBarsState = {
  taskId: "",
  bars: {},
  order: 0,
};

const STAGES: ReadonlySet<string> = new Set([
  "task",
  "resolve",
  "git_fetch",
  "download",
  "extract",
  "place",
  "scripts",
  "remove",
  "cache_clean",
]);

const UNITS: ReadonlySet<string> = new Set([
  "bytes",
  "files",
  "objects",
  "blobs",
  "packages",
  "commands",
]);

const toCount = (value: unknown): number => {
  const n = Number(value);
  return Number.isFinite(n) && n > 0 ? Math.floor(n) : 0;
};

export const normalizePackageStage = (value: unknown): PackageProgressStage => {
  const s = String(value || "").trim();
  return STAGES.has(s) ? (s as PackageProgressStage) : "";
};

export const normalizePackageUnit = (value: unknown): PackageProgressUnit => {
  const s = String(value || "").trim();
  return UNITS.has(s) ? (s as PackageProgressUnit) : "";
};

export const isLegacyPackageProgress = (data: PackageProgressEventData): boolean =>
  normalizePackageStage(data.stage) === "";

// Starts showing the bars of taskId, dropping those of an earlier task.
export const beginPackageTaskBars = (
  state: PackageProgressBarsState,
  taskId: string,
): PackageProgressBarsState => {
  if (!taskId || state.taskId === taskId) return state;
  return { taskId, bars: {}, order: state.order };
};

// Applies one structured package_task_progress update. Updates of a task other
// than the one shown are ignored once a task is shown; the first update seen
// selects its task when no package_task_started was seen for it.
export const applyPackageProgressEvent = (
  state: PackageProgressBarsState,
  data: PackageProgressEventData,
): PackageProgressBarsState => {
  const taskId = String(data.taskId || "").trim();
  const progressId = String(data.progressId || "").trim();
  if (!progressId) return state;
  let next = state;
  if (!next.taskId) next = beginPackageTaskBars(next, taskId);
  if (taskId && next.taskId && taskId !== next.taskId) return next;

  const key = `${taskId}::${progressId}`;
  const prev = next.bars[key];
  const total = toCount(data.total);
  const current = Math.min(toCount(data.current), total > 0 ? total : Infinity);
  const done = Boolean(data.done);
  let percentage: number | undefined;
  if (total > 0) {
    percentage = (current / total) * 100;
  } else if (done) {
    percentage = 100;
  } else {
    percentage = undefined;
  }
  const order = prev ? prev.order : next.order + 1;
  const bar: PackageProgressBar = {
    key,
    taskId,
    progressId,
    stage: normalizePackageStage(data.stage),
    packageName: String(data.package || "").trim(),
    message: String(data.message || "").trim(),
    current,
    total,
    unit: normalizePackageUnit(data.unit),
    item: String(data.item || "").trim(),
    percentage,
    done,
    order,
  };
  return {
    taskId: next.taskId,
    bars: { ...next.bars, [key]: bar },
    order: Math.max(next.order, order),
  };
};

const latest = (bars: PackageProgressBar[]): PackageProgressBar | null =>
  bars.reduce<PackageProgressBar | null>(
    (acc, bar) => (!acc || bar.order > acc.order ? bar : acc),
    null,
  );

// The primary bar is the task's packages-applied bar; before the plan is
// known it is the resolve bar.
export const selectPackagePrimaryBar = (
  state: PackageProgressBarsState,
): PackageProgressBar | null => {
  const bars = Object.values(state.bars);
  return (
    latest(bars.filter((bar) => bar.stage === "task")) ||
    latest(bars.filter((bar) => bar.stage === "resolve"))
  );
};

// Secondary bars are the open bars of the steps of the task (downloads,
// extraction, copying, scripts, removal, cache cleaning), oldest first.
export const selectPackageSecondaryBars = (
  state: PackageProgressBarsState,
): PackageProgressBar[] =>
  Object.values(state.bars)
    .filter(
      (bar) =>
        !bar.done &&
        bar.stage !== "task" &&
        bar.stage !== "resolve" &&
        bar.stage !== "",
    )
    .sort((a, b) => a.order - b.order);

export const clampPercentage = (value: unknown): number => {
  const n = Number(value);
  if (!Number.isFinite(n)) return 0;
  return Math.max(0, Math.min(100, n));
};
