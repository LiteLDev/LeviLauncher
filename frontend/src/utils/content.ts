import { listDirectories } from "./fs";
import { compareVersions } from "./version";
import { GetUserGamertagMap } from "bindings/github.com/liteldev/LeviLauncher/internal/app/userservice";
import {
  compareVariantNames,
  hasLauncherVariant,
  LAUNCHER_PLATFORM,
  LAUNCHER_SIDE,
  launcherEntries,
  detailIsModpack,
  parseModCatalog,
  parseCatalogModDetail,
  preferredVariant,
  qualifyingVariants,
  selfVariantAliases,
  splitDependency,
  variantFiles,
  variantIdentifier,
  type ModCatalogEntry,
  type CatalogModDetail,
  type PackageVariantFile,
} from "./modCatalog";

export const EMPTY_CONTENT_ROOTS = {
  base: "",
  packageType: "",
  comMojangRoot: "",
  worlds: "",
  skinPacks: "",
  screenshots: "",
  usersRoot: "",
  resourcePacks: "",
  behaviorPacks: "",
  isIsolation: false,
  isPreview: false,
};

type ContentPathRoots = {
  packageType?: string;
  usersRoot?: string;
  comMojangRoot?: string;
  worlds?: string;
  skinPacks?: string;
  screenshots?: string;
};

export function usesSharedSkinPacks(packageType?: string, gameVersion?: string): boolean {
  return packageType === "uwp" || Boolean(gameVersion && compareVersions(gameVersion, "1.26.0") > 0);
}

export function isContentTransferTarget(
  source: { packageType?: string; isIsolation?: boolean; isPreview?: boolean },
  target: { packageType?: string; enableIsolation?: boolean; type?: string },
): boolean {
  if (target.enableIsolation) return true;
  if (target.packageType !== "uwp") return false;
  // Release and Beta share LocalState only when both UWP instances are not isolated.
  return source.packageType !== "uwp" || !!source.isIsolation ||
    (String(target.type || "").trim().toLowerCase() === "preview") !== !!source.isPreview;
}

export function resolveContentPath(
  roots: ContentPathRoots,
  kind: "minecraftWorlds" | "skin_packs" | "Screenshots" | "minecraftpe",
  player = "",
): string {
  if (roots.packageType === "uwp") {
    const direct = kind === "minecraftWorlds" ? roots.worlds
      : kind === "skin_packs" ? roots.skinPacks
      : kind === "Screenshots" ? roots.screenshots : "";
    const separator = roots.comMojangRoot?.startsWith("/") ? "/" : "\\";
    return direct || (roots.comMojangRoot ? `${roots.comMojangRoot.replace(/[\\/]+$/, "")}${separator}${kind}` : "");
  }
  if (!roots.usersRoot || !player || player === "." || player === ".." || /[\\/:]/.test(player)) return "";
  const separator = roots.usersRoot.startsWith("/") ? "/" : "\\";
  const root = roots.usersRoot.replace(separator === "/" ? /\/+$/ : /[\\/]+$/, "");
  return [root, player, "games", "com.mojang", kind].join(separator);
}

export async function listPlayers(usersRoot: string, throwOnError = false): Promise<string[]> {
  if (!usersRoot) return [];
  const entries = await listDirectories(usersRoot, throwOnError);
  return entries
    .map((e) => e.name)
    .filter((n) => n && n.toLowerCase() !== "shared" && n !== "9556213259376595538");
}

let cachedUsersRoot = "";
let cachedMap: Record<string, string> = {};
let cachedPromise: Promise<Record<string, string>> | null = null;

export async function getPlayerGamertagMap(
  usersRoot: string,
): Promise<Record<string, string>> {
  const root = String(usersRoot || "");
  if (!root) return {};
  if (root === cachedUsersRoot && cachedPromise) return cachedPromise;

  cachedUsersRoot = root;
  cachedMap = {};
  cachedPromise = (async () => {
    try {
      const fn = GetUserGamertagMap as any;
      if (typeof fn !== "function") return {};
      const res = await fn(root);
      if (res && typeof res === "object") {
        cachedMap = res as Record<string, string>;
        return cachedMap;
      }
    } catch {}
    return {};
  })();

  return cachedPromise;
}

export function resolvePlayerDisplayName(
  playerFolder: string,
  map: Record<string, string> | undefined,
): string {
  const key = String(playerFolder || "");
  const gt = map ? map[key] : undefined;
  return typeof gt === "string" && gt.trim() ? gt : key;
}

// ------------------------------------------------------------------ package catalogue
//
// The catalogue is levimc.org/mods, read from its JSON at
// levimc.org/api/v5/mods/ (the keys of package format 4 with "side" and "platform", a tooth.json
// version's legacy client variants folded; levimc.org keeps version 4 for older launchers): its index (`index.json`) lists every mod
// with what the filters need, and each mod's detail (`<id>/index.json`) its
// versions, each with variants of entries {side, platform, deps}. The
// launcher installs for the client on its platform (modCatalog.ts
// LAUNCHER_SIDE / LAUNCHER_PLATFORM): it lists the mods whose latest version
// has such an entry, and offers the variants that have one (rule A2 picks
// the default). The pure logic lives in modCatalog.ts.

const PKG_MODS_BASE_URL = "https://levimc.org/api/v5/mods/";
const PKG_INDEX_URL = `${PKG_MODS_BASE_URL}index.json`;
const PKG_DETAIL_FETCH_CONCURRENCY = 8;

/** A variant the launcher can install: `packageIdentifier` is `<id>#<variant>` (`<id>#` for the default `""`). */
export interface PackageVariantOption {
  key: string;
  packageIdentifier: string;
}

/** One version of a variant, for the launcher's side and platform. */
export interface PackageFileInfo {
  version: string;
  prerelease: boolean;
  released?: string;
  dependencies: Record<string, string>;
  llDependencyRanges: string[];
  /** The ranges of its dependencies on the client game (`github.com/LiteLDev/minecraft`), which the instance's game must satisfy. */
  gameDependencyRanges?: string[];
  /**
   * The client game versions (`major.minor.patch`) the catalogue says the
   * version runs on, along all its dependencies; when present they decide
   * instead of {@link gameDependencyRanges}.
   */
  games?: string[];
  otherDependencies: Record<string, string>;
  /** Whether the version is a modpack (`@modpack`). */
  modpack?: boolean;
}

export interface PackageVariantDetail extends PackageVariantOption {
  /** Newest first. */
  files: PackageFileInfo[];
  versions: string[];
  llDependencyRanges: string[];
}

/**
 * A catalogue mod as the launcher lists it: the index's entry, and from its
 * detail the versions and LeviLamina ranges of the preferred variant.
 */
export interface PackageBasicInfo extends ModCatalogEntry {
  /** The catalogue id (`github.com/<owner>/<repo>`), the same as `id`. */
  identifier: string;
  /** The repository owner (`owner`). */
  author: string;
  avatarUrl: string;
  projectUrl: string;
  /** The preferred variant's versions, newest first (empty until the detail is loaded). */
  versions: string[];
  /** The preferred variant's releases, newest first, with their LeviLamina ranges (per-version compatibility). */
  files?: PackageFileInfo[];
  /** LeviLamina ranges any version of the installable variants depends on. */
  llDependencyRanges: string[];
  /** The variants the launcher can install, preferred first. */
  variants: PackageVariantOption[];
  /** Rule A2's choice; "" is the default variant too, so check `variants` for whether there is one. */
  preferredVariantKey: string;
}

export interface PackageDetail extends PackageBasicInfo {
  files: PackageFileInfo[];
  variantDetails: PackageVariantDetail[];
  /** The detail as the catalogue has it (license, side, platform, readmes, dependency names...). */
  detail: CatalogModDetail | null;
}

export interface PackageSelfVariantRelation {
  identifier: string;
  packageName: string;
  aliases: string[];
}

type ParsedPackageIndexResult = {
  packages: PackageBasicInfo[];
  detailsByIdentifier: Record<string, PackageDetail>;
  selfVariantRelations: PackageSelfVariantRelation[];
};

type ParsedSemver = {
  major: number;
  minor: number;
  patch: number;
  pre: string[];
};

export const normalizeSemverInput = (value: string): string =>
  String(value || "")
    .trim()
    .replace(/^v/i, "");

const parseSemver = (input: string): ParsedSemver | null => {
  const normalized = normalizeSemverInput(input);
  if (!normalized) return null;
  const match = normalized.match(
    /^(\d+)\.(\d+)\.(\d+)(?:-([0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*))?$/,
  );
  if (!match) return null;
  return {
    major: Number(match[1]),
    minor: Number(match[2]),
    patch: Number(match[3]),
    pre: match[4] ? match[4].split(".") : [],
  };
};

const compareSemver = (a: ParsedSemver, b: ParsedSemver): number => {
  if (a.major !== b.major) return a.major > b.major ? 1 : -1;
  if (a.minor !== b.minor) return a.minor > b.minor ? 1 : -1;
  if (a.patch !== b.patch) return a.patch > b.patch ? 1 : -1;

  const aRelease = a.pre.length === 0;
  const bRelease = b.pre.length === 0;
  if (aRelease && bRelease) return 0;
  if (aRelease) return 1;
  if (bRelease) return -1;

  const length = Math.max(a.pre.length, b.pre.length);
  for (let i = 0; i < length; i += 1) {
    const aPart = a.pre[i];
    const bPart = b.pre[i];
    if (aPart === undefined) return -1;
    if (bPart === undefined) return 1;

    const aNumeric = /^[0-9]+$/.test(aPart);
    const bNumeric = /^[0-9]+$/.test(bPart);
    if (aNumeric && bNumeric) {
      const aNum = Number(aPart);
      const bNum = Number(bPart);
      if (aNum !== bNum) return aNum > bNum ? 1 : -1;
      continue;
    }
    if (aNumeric && !bNumeric) return -1;
    if (!aNumeric && bNumeric) return 1;
    if (aPart !== bPart) return aPart > bPart ? 1 : -1;
  }
  return 0;
};

const compareSemverCore = (a: ParsedSemver, b: ParsedSemver): number => {
  if (a.major !== b.major) return a.major > b.major ? 1 : -1;
  if (a.minor !== b.minor) return a.minor > b.minor ? 1 : -1;
  if (a.patch !== b.patch) return a.patch > b.patch ? 1 : -1;
  return 0;
};

export const compareSemverLike = (a: string, b: string): number => {
  const parsedA = parseSemver(a);
  const parsedB = parseSemver(b);
  if (parsedA && parsedB) return compareSemver(parsedA, parsedB);
  if (parsedA) return 1;
  if (parsedB) return -1;
  return normalizeSemverInput(a).localeCompare(normalizeSemverInput(b));
};

const isWildcardSegment = (value: string): boolean => {
  const normalized = value.trim().toLowerCase();
  return normalized === "*" || normalized === "x";
};

const parseWildcardRange = (
  token: string,
): { min: ParsedSemver; max: ParsedSemver } | "all" | null => {
  const normalized = normalizeSemverInput(token);
  if (!normalized) return null;
  if (isWildcardSegment(normalized)) return "all";

  const parts = normalized.split(".").map((part) => part.trim());
  if (parts.length === 0 || parts.length > 3) return null;

  const wildcardIndex = parts.findIndex((part) => isWildcardSegment(part));
  if (wildcardIndex < 0) return null;

  for (let i = 0; i < wildcardIndex; i += 1) {
    if (!/^\d+$/.test(parts[i])) return null;
  }
  for (let i = wildcardIndex; i < parts.length; i += 1) {
    if (!isWildcardSegment(parts[i])) return null;
  }

  if (wildcardIndex === 0) {
    return "all";
  }

  const major = Number(parts[0] || 0);
  const minor = wildcardIndex > 1 ? Number(parts[1] || 0) : 0;
  const min: ParsedSemver = { major, minor, patch: 0, pre: [] };

  if (wildcardIndex === 1) {
    return {
      min,
      max: { major: major + 1, minor: 0, patch: 0, pre: [] },
    };
  }

  if (wildcardIndex === 2) {
    return {
      min,
      max: { major, minor: minor + 1, patch: 0, pre: [] },
    };
  }

  return null;
};

const isRangeTokenMatched = (
  target: ParsedSemver,
  rawToken: string,
): boolean => {
  const token = String(rawToken || "").trim();
  if (!token) return false;

  const comparatorMatch = token.match(/^(>=|<=|>|<|=)\s*(.+)$/);
  if (comparatorMatch) {
    const comparator = comparatorMatch[1];
    const cmpTarget = parseSemver(comparatorMatch[2]);
    if (!cmpTarget) return false;
    const cmp = compareSemver(target, cmpTarget);
    if (comparator === ">=") return cmp >= 0;
    if (comparator === "<=") return cmp <= 0;
    if (comparator === ">") return cmp > 0;
    if (comparator === "<") return cmp < 0;
    return cmp === 0;
  }

  const wildcardRange = parseWildcardRange(token);
  if (wildcardRange === "all") return true;
  if (wildcardRange) {
    return (
      compareSemverCore(target, wildcardRange.min) >= 0 &&
      compareSemverCore(target, wildcardRange.max) < 0
    );
  }

  const exact = parseSemver(token);
  if (!exact) return false;
  return compareSemver(target, exact) === 0;
};

export const isLeviLaminaVersionInRange = (
  version: string,
  rangeExpression: string,
): boolean => {
  const target = parseSemver(version);
  if (!target) return false;

  const normalizedRange = String(rangeExpression || "").trim();
  if (!normalizedRange) return false;

  const tokens = normalizedRange.split(/\s+/).filter(Boolean);
  if (tokens.length === 0) return false;
  return tokens.every((token) => isRangeTokenMatched(target, token));
};

export const isLeviLaminaVersionCompatible = (
  version: string,
  ranges: string[],
): boolean => {
  if (!Array.isArray(ranges) || ranges.length === 0) return false;
  const normalizedVersion = String(version || "").trim();
  if (!normalizedVersion) return false;
  return ranges.some((range) =>
    isLeviLaminaVersionInRange(normalizedVersion, range),
  );
};

/**
 * The versions of the package of the client game that an instance's game
 * version is (lip-package(7), "The client game", written as "The server"
 * writes those of a build a.b.c.d): `release` a.b.c and `patch`
 * a.b.c-patch.d ("" without a fourth number). "1.21.13001.0" packs the patch
 * and the hotfix (130 and 1). null when it is not of these forms. Mirrors
 * pkgmodel.ClientGameVersions.
 */
export const clientGameVersions = (
  game: string,
): { release: string; patch: string } | null => {
  const parts = normalizeSemverInput(game).split(".");
  if (parts.length < 3 || parts.length > 4) return null;
  if (!parts.every((part) => /^\d+$/.test(part))) return null;
  const nums = parts.map((part) => Number(part));
  let patchNumber = nums[2];
  let hotfix: number | null = null;
  if (patchNumber >= 1000) {
    hotfix = patchNumber % 100;
    patchNumber = Math.floor(patchNumber / 100);
  } else if (nums.length === 4) {
    hotfix = nums[3];
  }
  const release = `${nums[0]}.${nums[1]}.${patchNumber}`;
  return { release, patch: hotfix === null ? "" : `${release}-patch.${hotfix}` };
};

const isVersionInAnyRange = (version: string, expression: string): boolean =>
  expression
    .split("||")
    .some((alternative) => isLeviLaminaVersionInRange(version, alternative));

/**
 * Whether an instance's game version satisfies any of the ranges of
 * dependencies on the client game: its version a.b.c does, or a.b.c-patch.d
 * for a range that names a patch, "||" separating alternatives. Mirrors
 * modindex.GameCompatible.
 */
/**
 * Whether the catalogue's `games` (`major.minor.patch`) list the game
 * version `gameVersion` (1.21.130.3 or 1.21.130-patch.3 is 1.21.130).
 */
export const gamesIncludeVersion = (games: string[], gameVersion: string): boolean => {
  const release = (v: string) =>
    String(v || "").trim().replace(/^v/i, "").split("-")[0].split(".").slice(0, 3).join(".");
  const target = release(gameVersion);
  return Boolean(target) && games.some((g) => release(g) === target);
};

export const isGameVersionCompatible = (
  gameVersion: string,
  ranges: string[],
): boolean => {
  const versions = clientGameVersions(gameVersion);
  if (!versions || !Array.isArray(ranges)) return false;
  return ranges.some((raw) => {
    const range = String(raw || "").trim();
    if (!range) return false;
    if (isVersionInAnyRange(versions.release, range)) return true;
    return (
      Boolean(versions.patch) &&
      range.toLowerCase().includes("-patch") &&
      isVersionInAnyRange(versions.patch, range)
    );
  });
};

export const isLeviLaminaRangesCompatibleWithAnyVersion = (
  ranges: string[],
  llVersions: string[],
): boolean => {
  if (!Array.isArray(ranges) || ranges.length === 0) return false;
  if (!Array.isArray(llVersions) || llVersions.length === 0) return false;
  return llVersions.some((llVersion) =>
    isLeviLaminaVersionCompatible(llVersion, ranges),
  );
};

export const resolveSupportedGameVersionsByLLRanges = (
  ranges: string[],
  gameToLLVersions: Record<string, string[]>,
): string[] => {
  if (!Array.isArray(ranges) || ranges.length === 0) return [];
  if (!gameToLLVersions || typeof gameToLLVersions !== "object") return [];

  const matchedGameVersions: string[] = [];
  for (const [gameVersion, llVersions] of Object.entries(gameToLLVersions)) {
    const normalizedGameVersion = String(gameVersion || "").trim();
    if (!normalizedGameVersion) continue;
    if (
      !isLeviLaminaRangesCompatibleWithAnyVersion(
        ranges,
        Array.isArray(llVersions) ? llVersions : [],
      )
    ) {
      continue;
    }
    matchedGameVersions.push(normalizedGameVersion);
  }

  const unique = Array.from(new Set(matchedGameVersions));
  unique.sort((a, b) => compareVersions(b, a));
  return unique;
};

const normalizeHttpUrl = (value: string): string => {
  const raw = String(value || "").trim();
  if (!raw) return "";
  try {
    const parsed = new URL(raw);
    if (parsed.protocol !== "http:" && parsed.protocol !== "https:") return "";
    return parsed.toString();
  } catch {
    return "";
  }
};

/** `https://github.com/<owner>/<repo>` for a catalogue id (`https://<id>` for other hosts). */
const projectUrlOf = (identifier: string): string => {
  const parts = identifier.trim().replace(/^https?:\/\//, "").split("/").filter(Boolean);
  if (parts.length === 2 && !parts[0].includes(".")) {
    return normalizeHttpUrl(`https://github.com/${parts[0]}/${parts[1]}`);
  }
  return parts.length >= 2 ? normalizeHttpUrl(`https://${parts.join("/")}`) : "";
};

/**
 * The downloads and popularity of every mod of the last index read, by
 * lower-case id: those the launcher does not list too (another side or
 * platform), since they are ranked among the whole index.
 */
const indexStats = new Map<string, Pick<ModCatalogEntry, "downloads" | "percentile" | "heat">>();

const rememberIndexStats = (entries: readonly ModCatalogEntry[]) => {
  indexStats.clear();
  for (const e of entries) {
    const key = e.id.toLowerCase();
    if (!indexStats.has(key)) {
      indexStats.set(key, { downloads: e.downloads, percentile: e.percentile, heat: e.heat });
    }
  }
};

/**
 * The index entry of a mod known only from its detail (a package page opened
 * directly, a dependency outside the launcher's list): `deps` is the union
 * over the latest version's entries keyed by bare id, the mod itself left
 * out, as the index has it.
 */
const entryFromDetail = (detail: CatalogModDetail): ModCatalogEntry => {
  const ranges = new Map<string, string[]>();
  for (const entries of Object.values(detail.versions[0]?.variants ?? {})) {
    for (const entry of entries) {
      for (const [key, range] of Object.entries(entry.deps)) {
        const { id } = splitDependency(key);
        if (id.toLowerCase() === detail.id.toLowerCase()) continue;
        const list = ranges.get(id) ?? [];
        if (!list.includes(range)) list.push(range);
        ranges.set(id, list);
      }
    }
  }
  return {
    id: detail.id,
    name: detail.name,
    description: detail.description,
    owner: detail.owner,
    logo: detail.logo,
    tags: detail.tags,
    side: detail.side,
    platform: detail.platform,
    gameVersions: detail.gameVersions,
    deps: Object.fromEntries(
      [...ranges]
        .sort(([a], [b]) => (a < b ? -1 : a > b ? 1 : 0))
        .map(([id, list]) => [id, list.join(" || ")]),
    ),
    stars: detail.stars,
    // The index's downloads and rank when it was read; else ranked last,
    // with no count to show.
    percentile: 1,
    heat: 0,
    ...indexStats.get(detail.id.toLowerCase()),
    license: detail.license,
    updated: detail.updated,
    created: detail.created,
    url: detail.url,
    json: "",
    requiredBy: detail.requiredBy.length,
    order: Number.MAX_SAFE_INTEGER,
    modpack: detailIsModpack(detail),
    // A detail does not say what else it installs: a modpack or a mod.
    kinds: detailIsModpack(detail) ? ["modpack"] : ["mod"],
  };
};

const toFileInfo = (file: PackageVariantFile): PackageFileInfo => ({
  version: file.version,
  prerelease: file.prerelease,
  released: file.released,
  dependencies: file.deps,
  llDependencyRanges: file.llRanges,
  gameDependencyRanges: file.gameRanges,
  ...(file.games?.length ? { games: file.games } : {}),
  otherDependencies: file.otherDeps,
  modpack: file.modpack,
});

/**
 * A mod as the launcher shows it: its index entry and, from its detail, the
 * variants with an entry for the launcher's side and platform, preferred
 * (rule A2) first.
 */
const buildPackageDetail = (
  entry: ModCatalogEntry,
  detail: CatalogModDetail | null,
): PackageDetail => {
  const names = new Set<string>();
  for (const version of detail?.versions ?? []) {
    for (const name of qualifyingVariants(version.variants, LAUNCHER_SIDE, LAUNCHER_PLATFORM)) {
      names.add(name);
    }
  }
  const variantDetails: PackageVariantDetail[] = detail
    ? [...names].sort(compareVariantNames).map((key) => {
        const files = variantFiles(detail, key, LAUNCHER_SIDE, LAUNCHER_PLATFORM).map(toFileInfo);
        return {
          key,
          packageIdentifier: variantIdentifier(entry.id, key),
          files,
          versions: files.map((file) => file.version),
          llDependencyRanges: [...new Set(files.flatMap((file) => file.llDependencyRanges))],
        };
      })
    : [];
  // Rule A2 over the newest version that has an installable variant.
  let preferredKey: string | undefined;
  for (const version of detail?.versions ?? []) {
    preferredKey = preferredVariant(version.variants, LAUNCHER_SIDE, LAUNCHER_PLATFORM);
    if (preferredKey !== undefined) break;
  }
  const preferred =
    variantDetails.find((variant) => variant.key === preferredKey) ?? variantDetails[0];
  return {
    ...entry,
    identifier: entry.id,
    author: entry.owner,
    avatarUrl: normalizeHttpUrl(entry.logo),
    projectUrl: normalizeHttpUrl(detail?.repository || "") || projectUrlOf(entry.id),
    versions: preferred?.versions ?? [],
    llDependencyRanges: preferred?.llDependencyRanges ?? [],
    variants: variantDetails.map(({ key, packageIdentifier }) => ({ key, packageIdentifier })),
    preferredVariantKey: preferred?.key ?? "",
    files: preferred?.files ?? [],
    variantDetails,
    detail,
  };
};

/** The detail document of a catalogue id (`levimc.org/api/v5/mods/<id>/index.json`). */
const buildCatalogModDetailUrl = (identifier: string): string => {
  const path = String(identifier || "")
    .trim()
    .split("#")[0]
    .replace(/^https?:\/\//, "")
    .replace(/^\/+|\/+$/g, "");
  if (!path) return "";
  return `${PKG_MODS_BASE_URL}${path
    .split("/")
    .map((segment) => encodeURIComponent(segment))
    .join("/")}/index.json`;
};

const fetchPackageJson = async (
  url: string,
  signal: AbortSignal,
): Promise<unknown> => {
  const response = await fetch(url, {
    method: "GET",
    cache: "no-cache",
    signal,
  });
  if (!response.ok) {
    throw new Error(`Failed to fetch ${url}: ${response.status}`);
  }
  return response.json();
};

/** Details by id; one that fails or is not a detail of this shape is left out. */
const fetchCatalogModDetails = async (
  identifiers: string[],
  signal: AbortSignal,
): Promise<Record<string, CatalogModDetail>> => {
  const details: Record<string, CatalogModDetail> = {};
  let nextIndex = 0;
  const worker = async () => {
    while (nextIndex < identifiers.length) {
      const identifier = identifiers[nextIndex++];
      const url = buildCatalogModDetailUrl(identifier);
      if (!url) continue;
      try {
        const detail = parseCatalogModDetail(await fetchPackageJson(url, signal));
        if (detail) details[identifier] = detail;
      } catch (error) {
        if (signal.aborted) throw error;
      }
    }
  };
  await Promise.all(
    Array.from(
      { length: Math.min(PKG_DETAIL_FETCH_CONCURRENCY, identifiers.length) },
      worker,
    ),
  );
  return details;
};

/**
 * The `#alias` variants a mod's entries depend on of itself
 * (LegacyScriptEngine#client_lua): installed mods whose folder or name is
 * such an alias belong to the package.
 */
export const extractSelfVariantAliasesFromPackage = (
  detail: Pick<CatalogModDetail, "id" | "versions"> | null | undefined,
): string[] => (detail ? selfVariantAliases(detail) : []);

const buildPackageIndexResult = (
  entries: ModCatalogEntry[],
  details: Record<string, CatalogModDetail>,
): ParsedPackageIndexResult => {
  const packages: PackageBasicInfo[] = [];
  const detailsByIdentifier: Record<string, PackageDetail> = {};
  const relations: PackageSelfVariantRelation[] = [];
  for (const entry of entries) {
    if (detailsByIdentifier[entry.id]) continue;
    const detail = details[entry.id] ?? null;
    const parsed = buildPackageDetail(entry, detail);
    detailsByIdentifier[entry.id] = parsed;
    const { variantDetails: _variants, detail: _detail, ...basic } = parsed;
    // Listed only with a variant the launcher can install (as Go and
    // LeviLauncher-Android do): the index's side and platform are unions, so an
    // entry can pass launcherEntries with none, and one whose detail failed
    // cannot be installed either. Its detail stays available for lookups.
    if (hasLauncherVariant(detail)) packages.push(basic);
    const aliases = extractSelfVariantAliasesFromPackage(detail);
    if (aliases.length > 0) {
      relations.push({ identifier: entry.id, packageName: parsed.name || entry.id, aliases });
    }
  }
  relations.sort((a, b) =>
    (a.packageName || a.identifier).localeCompare(b.packageName || b.identifier, undefined, {
      sensitivity: "base",
    }),
  );
  return { packages, detailsByIdentifier, selfVariantRelations: relations };
};

let cachedPackageIndexResult: ParsedPackageIndexResult | null = null;
let cachedPackageIndexFetchedAt = 0;
let cachedPackageIndexResultPromise: Promise<ParsedPackageIndexResult> | null = null;
const cachedDirectPackageDetails = new Map<
  string,
  { detail: PackageDetail; fetchedAt: number }
>();
const PKG_INDEX_FETCH_TIMEOUT_MS = 30_000;

/**
 * How long a loaded catalogue (and a directly fetched detail) is reused before
 * it is fetched again, as the CLI's `catalogMaxAge`: a launcher left open then
 * picks up new mod versions. The requests use `cache: "no-cache"`, so the
 * WebView revalidates its HTTP cache with ETag/Last-Modified rather than
 * downloading unchanged documents again.
 */
export const PKG_INDEX_CACHE_TTL_MS = 10 * 60 * 1000;

const isPackageCacheFresh = (fetchedAt: number): boolean =>
  fetchedAt > 0 && Date.now() - fetchedAt < PKG_INDEX_CACHE_TTL_MS;

/** Whether a catalogue is loaded and younger than {@link PKG_INDEX_CACHE_TTL_MS}. */
export const isPackageIndexCacheFresh = (): boolean =>
  cachedPackageIndexResult !== null && isPackageCacheFresh(cachedPackageIndexFetchedAt);

// After a failed refetch the stale catalogue is served without retrying for
// this long, so an offline launcher does not wait on the network every call.
const PKG_INDEX_RETRY_INTERVAL_MS = 60_000;
let pkgIndexRetryAfter = 0;
// Loads are numbered so one that finishes after a newer one is discarded.
let pkgIndexLoadSeq = 0;
let pkgIndexAppliedSeq = 0;

const fetchPackageIndexResult = async (options?: {
  forceRefresh?: boolean;
  signal?: AbortSignal;
}): Promise<ParsedPackageIndexResult> => {
  const forceRefresh = options?.forceRefresh === true;
  const previous = cachedPackageIndexResult;

  if (
    !forceRefresh &&
    cachedPackageIndexResult &&
    (isPackageCacheFresh(cachedPackageIndexFetchedAt) || Date.now() < pkgIndexRetryAfter)
  ) {
    return cachedPackageIndexResult;
  }

  let load = forceRefresh ? null : cachedPackageIndexResultPromise;
  if (!load) {
    const seq = ++pkgIndexLoadSeq;
    let started: Promise<ParsedPackageIndexResult> | null = null;
    started = (async (): Promise<ParsedPackageIndexResult> => {
      const controller = new AbortController();
      let timeoutTriggered = false;
      const abort = () => controller.abort();
      const timeoutId = globalThis.setTimeout(() => {
        timeoutTriggered = true;
        controller.abort();
      }, PKG_INDEX_FETCH_TIMEOUT_MS);
      if (options?.signal) {
        if (options.signal.aborted) {
          controller.abort();
        } else {
          options.signal.addEventListener("abort", abort, { once: true });
        }
      }

      try {
        // Only mods whose latest version runs on the launcher's side and
        // platform are listed, and only theirs are fetched.
        const all = parseModCatalog(await fetchPackageJson(PKG_INDEX_URL, controller.signal));
        rememberIndexStats(all);
        const entries = launcherEntries(all);
        const details = await fetchCatalogModDetails(
          entries.map((entry) => entry.id),
          controller.signal,
        );
        if (entries.length > 0 && Object.keys(details).length === 0) {
          throw new Error("Failed to fetch package details");
        }
        // A detail that failed this time is reused from the previous load (as
        // Go's FetchDetails does); without one the mod is not listed.
        for (const entry of entries) {
          const old = previous?.detailsByIdentifier[entry.id]?.detail;
          if (!details[entry.id] && old) details[entry.id] = old;
        }
        const result = buildPackageIndexResult(entries, details);
        if (seq < pkgIndexAppliedSeq && cachedPackageIndexResult) {
          return cachedPackageIndexResult;
        }
        pkgIndexAppliedSeq = seq;
        cachedPackageIndexResult = result;
        cachedPackageIndexFetchedAt = Date.now();
        pkgIndexRetryAfter = 0;
        return result;
      } catch (error) {
        pkgIndexRetryAfter = Date.now() + PKG_INDEX_RETRY_INTERVAL_MS;
        if (timeoutTriggered) {
          throw new Error("ERR_PKG_INDEX_TIMEOUT");
        }
        throw error;
      } finally {
        globalThis.clearTimeout(timeoutId);
        options?.signal?.removeEventListener("abort", abort);
        if (cachedPackageIndexResultPromise === started) {
          cachedPackageIndexResultPromise = null;
        }
      }
    })();
    cachedPackageIndexResultPromise = started;
    load = started;
  }

  try {
    return await load;
  } catch (error) {
    // A failed (re)load keeps serving the previous catalogue, even a stale one.
    if (cachedPackageIndexResult) {
      return cachedPackageIndexResult;
    }
    throw error;
  }
};

/** The mods the launcher lists, in the index's order. */
export async function fetchPackagesIndex(options?: {
  forceRefresh?: boolean;
  signal?: AbortSignal;
}): Promise<PackageBasicInfo[]> {
  const result = await fetchPackageIndexResult(options);
  return result.packages;
}

export async function fetchPackageSelfVariantRelations(options?: {
  forceRefresh?: boolean;
  signal?: AbortSignal;
}): Promise<PackageSelfVariantRelation[]> {
  const result = await fetchPackageIndexResult(options);
  return result.selfVariantRelations;
}

/** The listed mods and their self-variant relations, from one load of the index. */
export async function fetchPackageModsSource(options?: {
  forceRefresh?: boolean;
  signal?: AbortSignal;
}): Promise<{
  packages: PackageBasicInfo[];
  selfVariantRelations: PackageSelfVariantRelation[];
}> {
  const result = await fetchPackageIndexResult(options);
  return {
    packages: result.packages,
    selfVariantRelations: result.selfVariantRelations,
  };
}

const findPackageDetail = (
  detailsByIdentifier: Record<string, PackageDetail>,
  identifier: string,
): PackageDetail | null => {
  const target = String(identifier || "").trim();
  if (!target) return null;
  if (detailsByIdentifier[target]) return detailsByIdentifier[target];

  const targetBase = target.split("#")[0];
  if (targetBase && detailsByIdentifier[targetBase]) {
    return detailsByIdentifier[targetBase];
  }

  const lowerTargetBase = targetBase.toLowerCase();
  for (const [candidateIdentifier, detail] of Object.entries(
    detailsByIdentifier,
  )) {
    if (candidateIdentifier.toLowerCase() === lowerTargetBase) {
      return detail;
    }
  }
  return null;
};

/**
 * A mod's detail: from the loaded catalogue when it lists the mod (and its
 * detail loaded), else fetched directly. A mod with no variant for the
 * launcher's side and platform comes back with no `variantDetails`. Null
 * when the catalogue has no such mod.
 */
export async function fetchPackageDetail(
  identifier: string,
  options?: {
    forceRefresh?: boolean;
    signal?: AbortSignal;
  },
): Promise<PackageDetail | null> {
  const result = await fetchPackageIndexResult(options);
  const cached = findPackageDetail(result.detailsByIdentifier, identifier);
  if (cached?.detail) return cached;

  const url = buildCatalogModDetailUrl(identifier);
  if (!url || options?.signal?.aborted) return cached;
  const controller = new AbortController();
  const abort = () => controller.abort();
  options?.signal?.addEventListener("abort", abort, { once: true });
  const timeoutId = globalThis.setTimeout(abort, PKG_INDEX_FETCH_TIMEOUT_MS);
  try {
    const detail = parseCatalogModDetail(await fetchPackageJson(url, controller.signal));
    if (!detail) return cached;
    const parsed = buildPackageDetail(cached ?? entryFromDetail(detail), detail);
    result.detailsByIdentifier[parsed.identifier] = parsed;
    cachedDirectPackageDetails.set(parsed.identifier.toLowerCase(), {
      detail: parsed,
      fetchedAt: Date.now(),
    });
    return parsed;
  } catch {
    return cached;
  } finally {
    globalThis.clearTimeout(timeoutId);
    options?.signal?.removeEventListener("abort", abort);
  }
}

/**
 * Fetches a single mod's detail directly (`<id>/index.json`) without loading
 * the full catalogue index first. Reuses the in-memory catalogue or direct
 * cache when available unless `forceRefresh` is true.
 */
export async function fetchPackageDetailDirect(
  identifier: string,
  options?: {
    forceRefresh?: boolean;
    signal?: AbortSignal;
  },
): Promise<PackageDetail | null> {
  const targetBase = String(identifier || "").trim().split("#")[0].trim();
  if (!targetBase) return null;

  const cacheKey = targetBase.toLowerCase();
  if (!options?.forceRefresh) {
    if (cachedPackageIndexResult && isPackageCacheFresh(cachedPackageIndexFetchedAt)) {
      const fromIndex = findPackageDetail(
        cachedPackageIndexResult.detailsByIdentifier,
        targetBase,
      );
      if (fromIndex?.detail) return fromIndex;
    }
    const fromDirect = cachedDirectPackageDetails.get(cacheKey);
    if (fromDirect?.detail.detail && isPackageCacheFresh(fromDirect.fetchedAt)) {
      return fromDirect.detail;
    }
  }

  const url = buildCatalogModDetailUrl(targetBase);
  if (!url || options?.signal?.aborted) return null;

  const controller = new AbortController();
  const abort = () => controller.abort();
  options?.signal?.addEventListener("abort", abort, { once: true });
  const timeoutId = globalThis.setTimeout(abort, PKG_INDEX_FETCH_TIMEOUT_MS);
  try {
    const detail = parseCatalogModDetail(await fetchPackageJson(url, controller.signal));
    if (!detail) return null;
    const existing = cachedPackageIndexResult
      ? findPackageDetail(cachedPackageIndexResult.detailsByIdentifier, targetBase)
      : null;
    const parsed = buildPackageDetail(existing ?? entryFromDetail(detail), detail);
    const cacheEntry = { detail: parsed, fetchedAt: Date.now() };
    cachedDirectPackageDetails.set(cacheKey, cacheEntry);
    cachedDirectPackageDetails.set(parsed.identifier.toLowerCase(), cacheEntry);
    if (cachedPackageIndexResult) {
      cachedPackageIndexResult.detailsByIdentifier[parsed.identifier] = parsed;
    }
    return parsed;
  } catch (error) {
    // Refetching a stale detail that fails keeps serving the stale one.
    if (options?.forceRefresh || options?.signal?.aborted) throw error;
    const stale =
      cachedDirectPackageDetails.get(cacheKey)?.detail ??
      (cachedPackageIndexResult
        ? findPackageDetail(cachedPackageIndexResult.detailsByIdentifier, targetBase)
        : null);
    if (stale?.detail) return stale;
    throw error;
  } finally {
    globalThis.clearTimeout(timeoutId);
    options?.signal?.removeEventListener("abort", abort);
  }
}
