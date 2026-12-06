import { getIntlLocale } from "@/utils/intlLocale";

export const formatBytes = (n?: number) => {
  const v = typeof n === "number" ? n : 0;
  if (v < 1024) return `${v} B`;
  const k = 1024;
  const sizes = ["KB", "MB", "GB", "TB"];
  let i = -1;
  let val = v;
  do {
    val /= k;
    i++;
  } while (val >= k && i < sizes.length - 1);
  return `${val.toFixed(val >= 100 ? 0 : val >= 10 ? 1 : 2)} ${sizes[i]}`;
};

export const formatDate = (ts?: number) => {
  const v = typeof ts === "number" ? ts : 0;
  if (!v) return "";
  const d = new Date(v * 1000);
  return d.toLocaleString(getIntlLocale());
};

/** A date as the UI language writes it (Mar 5, 2026; 2026/3/5); "-" for none. */
export const formatDateStr = (dateStr: string | undefined) => {
  if (!dateStr) return "-";
  const date = new Date(dateStr);
  if (Number.isNaN(date.getTime())) return "-";
  // A bare "YYYY-MM-DD" parses as UTC midnight; keep it from shifting a day.
  return date.toLocaleDateString(
    getIntlLocale(),
    /^\d{4}-\d{2}-\d{2}$/.test(dateStr.trim()) ? { timeZone: "UTC" } : {},
  );
};

// The units of relativeTime, largest first: a year is 365 days, a month 30.
const RELATIVE_UNITS: [Intl.RelativeTimeFormatUnit, number][] = [
  ["year", 365 * 86400],
  ["month", 30 * 86400],
  ["week", 7 * 86400],
  ["day", 86400],
  ["hour", 3600],
  ["minute", 60],
];

/**
 * How long ago a date was, as Intl.RelativeTimeFormat writes it in locale
 * with numeric "auto" ("3 days ago", "上个月"): the largest of the units
 * (year = 365 days, month = 30 days, week, day, hour, minute) it is at
 * least one of, truncated; under a minute (or later than now) is "now".
 * "" for no or an unparsable date.
 */
export const relativeTime = (dateStr: string | undefined, locale: string, now: number = Date.now()): string => {
  if (!dateStr) return "";
  const t = new Date(dateStr).getTime();
  if (Number.isNaN(t)) return "";
  const seconds = Math.round((now - t) / 1000);
  const format = new Intl.RelativeTimeFormat(locale, { numeric: "auto" });
  for (const [unit, size] of RELATIVE_UNITS) {
    if (seconds >= size) return format.format(-Math.floor(seconds / size), unit);
  }
  return format.format(0, "second");
};

/** relativeTime in the UI language; "-" for no date. */
export const formatRelativeDate = (dateStr: string | undefined, now?: number): string =>
  relativeTime(dateStr, getIntlLocale(), now) || "-";

/**
 * A count in short, as the UI language writes it (55.9K, 1M; 5.6万, 100万;
 * 5.6萬): Intl's compact notation with at most one decimal.
 */
export const compactNumber = (num: number | undefined, locale: string): string =>
  new Intl.NumberFormat(locale, { notation: "compact", maximumFractionDigits: 1 }).format(num ?? 0);

/** compactNumber in the UI language. */
export const formatNumber = (num: number | undefined) => compactNumber(num, getIntlLocale());

/** A count in full, with the UI language's grouping (55,912). */
export const formatFullNumber = (num: number | undefined) => (num ?? 0).toLocaleString(getIntlLocale());

export const formatFileSize = (bytes: number | undefined) => {
  if (bytes === undefined) return "-";
  if (bytes === 0) return "0 B";
  const k = 1024;
  const sizes = ["B", "KB", "MB", "GB", "TB"];
  const i = Math.floor(Math.log(bytes) / Math.log(k));
  return parseFloat((bytes / Math.pow(k, i)).toFixed(2)) + " " + sizes[i];
};

export const formatSpeed = (bytesPerSec: number) => {
  return formatBytes(bytesPerSec) + "/s";
};

export const sortGameVersions = (versions: string[] | undefined) => {
  if (!versions) return [];
  const sorted = [...versions].sort((a, b) => {
    const aIsVer = /^\d/.test(a);
    const bIsVer = /^\d/.test(b);

    if (aIsVer && !bIsVer) return -1;
    if (!aIsVer && bIsVer) return 1;
    if (!aIsVer && !bIsVer) return a.localeCompare(b);

    const partsA = a.split(".").map((p) => parseInt(p) || 0);
    const partsB = b.split(".").map((p) => parseInt(p) || 0);

    for (let i = 0; i < Math.max(partsA.length, partsB.length); i++) {
      const valA = partsA[i] || 0;
      const valB = partsB[i] || 0;
      if (valA !== valB) return valB - valA;
    }
    return 0;
  });
  return sorted;
};
