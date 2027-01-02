import * as types from "bindings/github.com/liteldev/LeviLauncher/internal/types/models";
import {
  compareSemverLike,
  isGameVersionCompatible,
  gamesIncludeVersion,
  isLeviLaminaVersionCompatible,
  type PackageBasicInfo,
  type PackageFileInfo,
  type PackageSelfVariantRelation,
} from "@/utils/content";
import { foldVariantName } from "@/utils/modCatalog";
import { compareVersions } from "@/utils/version";

const LEVILAMINA_NORMALIZED = "levilamina";

type MappingKind = "none" | "name" | "self_variant" | "install";

export type ModPackageState = {
  sourceType: "none" | "ambiguous" | "unique" | "levilamina";
  identifier: string;
  identifierKey: string;
  targetVersion: string;
  canUpdate: boolean;
  packageName: string;
  mappingKind: MappingKind;
  matchedAlias: string;
};

export type ModListItem = {
  kind: "mod";
  key: string;
  folder: string;
  mod: types.ModInfo;
  pkgState: ModPackageState;
};

export type PackageGroupItem = {
  kind: "packages";
  key: string;
  identifier: string;
  identifierKey: string;
  displayIdentifier: string;
  packageName: string;
  installedVersion: string;
  explicitInstalled: boolean;
  folders: string[];
  mods: types.ModInfo[];
  childLabels: string[];
  childPreview: string;
  extraChildrenCount: number;
  allEnabled: boolean;
  anyEnabled: boolean;
  pkgState: ModPackageState;
};

export type PackageInstallState = {
  installed: boolean;
  explicitInstalled: boolean;
  installedVersion: string;
  error: string;
  /**
   * The package id the package manager recorded (install records only; "" in
   * states built without one).
   */
  identifier?: string;
  /**
   * The mod folders the workspace records as the package's files
   * ("mods/<folder>/..."), when the package manager reports them.
   */
  folders?: string[];
};

/**
 * A package the install records give a mod folder to. The display name is
 * filled from the catalogue when the package is listed there.
 */
export type InstalledPackageFolderBinding = {
  identifier: string;
  identifierKey: string;
  packageName: string;
};

type PackageAliasCandidate = {
  identifier: string;
  identifierKey: string;
  lookupKey: string;
  packageName: string;
  alias: string;
  matchTokens: string[];
  packageHints: string[];
};

const normalizeName = (value: string): string =>
  String(value || "")
    .trim()
    .toLowerCase();

const normalizeIdentifier = (value: string): string =>
  String(value || "").trim();

// package states are keyed by package id, lowercased: the package manager matches an
// installed package by its id whatever its variant, so "LiteLDev/Foo",
// "github.com/LiteLDev/Foo#client" and "github.com/liteldev/foo@1.0.0" all
// share the key "github.com/liteldev/foo".
export const normalizeIdentifierLookupKey = (value: string): string => {
  let key = String(value || "")
    .trim()
    .toLowerCase()
    .replace(/^https?:\/\//, "");
  const versionIndex = key.indexOf("@");
  if (versionIndex >= 0) key = key.slice(0, versionIndex);
  const variantIndex = key.indexOf("#");
  if (variantIndex >= 0) key = key.slice(0, variantIndex);
  const parts = key.split("/").filter(Boolean);
  if (parts.length === 2 && !parts[0].includes(".")) {
    return `github.com/${parts.join("/")}`;
  }
  return parts.join("/");
};

const normalizeVersionForCompare = (value: string): string =>
  String(value || "")
    .trim()
    .replace(/^v/i, "")
    .toLowerCase();

const normalizeMatchValue = (value: string): string =>
  String(value || "")
    .trim()
    .toLowerCase()
    .replace(/\s+/g, "");

const slugifyText = (value: string): string =>
  String(value || "")
    .replace(/([a-z0-9])([A-Z])/g, "$1-$2")
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "");

const isStableVersion = (value: string): boolean =>
  !String(value || "")
    .trim()
    .includes("-");

const ALIAS_GENERIC_TOKENS = new Set([
  "client",
  "server",
  "mod",
  "mods",
  "plugin",
  "plugins",
  "pack",
  "package",
]);

const buildAliasMatchTokens = (alias: string): string[] => {
  const normalized = normalizeMatchValue(alias);
  if (!normalized) return [];

  const set = new Set<string>();
  const add = (value: string) => {
    const token = normalizeMatchValue(value);
    if (!token || token.length < 3) return;
    if (ALIAS_GENERIC_TOKENS.has(token)) return;
    set.add(token);
  };

  add(normalized);
  add(normalized.replace(/_/g, "-"));
  add(normalized.replace(/-/g, "_"));

  const stripped = normalized.replace(
    /^(client|server|mod|mods|plugin|plugins|pack|package)[_-]/,
    "",
  );
  if (stripped && stripped !== normalized) {
    add(stripped);
    add(stripped.replace(/_/g, "-"));
    add(stripped.replace(/-/g, "_"));
  }

  for (const part of normalized.split(/[_-]+/)) {
    add(part);
  }

  const parts = normalized.split(/[_-]+/).filter(Boolean);
  if (parts.length > 1) {
    add(parts[parts.length - 1]);
  }

  return Array.from(set);
};

const buildPackageHints = (
  packageName: string,
  identifier: string,
): string[] => {
  const set = new Set<string>();
  const add = (value: string) => {
    const slug = slugifyText(value);
    if (!slug || slug.length < 4) return;
    set.add(slug);
    set.add(slug.replace(/-/g, ""));
  };

  add(packageName);

  const normalizedIdentifier =
    normalizeIdentifierLookupKey(identifier).split("#")[0];
  const parts = normalizedIdentifier.split("/").filter(Boolean);
  if (parts.length > 0) {
    add(parts[parts.length - 1]);
  }
  if (parts.length > 1) {
    add(`${parts[parts.length - 2]}-${parts[parts.length - 1]}`);
  }

  return Array.from(set);
};

const isTokenMatchedInValue = (token: string, rawValue: string): boolean => {
  const value = normalizeMatchValue(rawValue);
  if (!token || !value) return false;

  const tokenVariants = [
    token,
    token.replace(/_/g, "-"),
    token.replace(/-/g, "_"),
  ];
  const valueVariants = [
    value,
    value.replace(/_/g, "-"),
    value.replace(/-/g, "_"),
  ];

  for (const tokenVariant of tokenVariants) {
    for (const valueVariant of valueVariants) {
      if (valueVariant === tokenVariant) return true;
      if (valueVariant.endsWith(`-${tokenVariant}`)) return true;
      if (valueVariant.endsWith(`_${tokenVariant}`)) return true;
      if (valueVariant.split(/[_-]+/).includes(tokenVariant)) return true;
    }
  }

  return false;
};

const isPackageHintMatched = (hint: string, rawValue: string): boolean => {
  const value = normalizeMatchValue(rawValue);
  if (!hint || !value) return false;
  if (value.includes(hint)) return true;
  const normalizedHint = hint.replace(/-/g, "");
  if (normalizedHint && value.includes(normalizedHint)) return true;
  return false;
};

const isSelfVariantCandidateFuzzyMatched = (
  candidate: PackageAliasCandidate,
  values: string[],
): boolean => {
  const hasAliasTokenMatch = candidate.matchTokens.some((token) =>
    values.some((value) => isTokenMatchedInValue(token, value)),
  );
  if (!hasAliasTokenMatch) return false;

  if (candidate.packageHints.length === 0) return true;
  return candidate.packageHints.some((hint) =>
    values.some((value) => isPackageHintMatched(hint, value)),
  );
};

const NUMERIC_VERSION_CORE = /^\d+(?:\.\d+)*$/;

/**
 * Orders mod versions: semver, plus what mods' manifests also carry (a
 * fourth number, fewer numbers, build metadata). "1.2.3.0" equals "1.2.3",
 * "1.10" is newer than "1.9", a prerelease is older than its release.
 */
export const compareModVersions = (a: string, b: string): number => {
  const strip = (value: string) =>
    normalizeVersionForCompare(value).replace(/\+.*$/, "");
  const split = (value: string): [string, string] => {
    const index = value.indexOf("-");
    return index < 0 ? [value, ""] : [value.slice(0, index), value.slice(index + 1)];
  };
  const left = strip(a);
  const right = strip(b);
  const [leftCore, leftPre] = split(left);
  const [rightCore, rightPre] = split(right);
  if (
    !NUMERIC_VERSION_CORE.test(leftCore) ||
    !NUMERIC_VERSION_CORE.test(rightCore)
  ) {
    return compareSemverLike(left, right);
  }
  const core = Math.sign(compareVersions(leftCore, rightCore));
  if (core !== 0) return core;
  if (!leftPre || !rightPre) return leftPre ? -1 : rightPre ? 1 : 0;
  return compareSemverLike(`0.0.0-${leftPre}`, `0.0.0-${rightPre}`);
};

/**
 * Whether `target` is a newer version than `installed` (an unknown installed
 * version counts as older). Never offers a downgrade or the same version.
 */
export const isNewerVersion = (target: string, installed: string): boolean => {
  const normalizedTarget = normalizeVersionForCompare(target);
  if (!normalizedTarget) return false;
  const normalizedInstalled = normalizeVersionForCompare(installed);
  if (normalizedTarget === normalizedInstalled) return false;
  return compareModVersions(normalizedTarget, normalizedInstalled) > 0;
};

/**
 * The LeviLamina versions an instance can run, to judge which mod releases
 * suit it: those the version DB maps its game version to; else the installed
 * LeviLamina version (game version or DB unknown, or a game version the DB
 * does not list); else none when the DB does not list the game version (only
 * releases that need no LeviLamina fit), or null when nothing is known
 * (every release counts).
 */
export const resolveCompatibleLLVersions = (args: {
  gameVersion: string;
  gameToLLVersions: Record<string, string[]> | null | undefined;
  installedLLVersion?: string;
}): string[] | null => {
  const gameVersion = String(args.gameVersion || "")
    .trim()
    .replace(/^v/i, "");
  const db = args.gameToLLVersions;
  const installedLL = String(args.installedLLVersion || "").trim();
  if (gameVersion && db && Object.keys(db).length > 0) {
    const list = Array.isArray(db[gameVersion])
      ? db[gameVersion].map((item) => String(item || "").trim()).filter(Boolean)
      : [];
    if (list.length > 0) return list;
    // A game version the DB does not list (yet): LeviLamina, when it is
    // installed anyway, is what the mods run on.
    return installedLL ? [installedLL] : [];
  }
  return installedLL ? [installedLL] : null;
};

/**
 * The game version and LeviLamina version of a new instance on which a
 * release runs, as the package manager sets up the game (and the loader) of
 * a pack from its game dependency. With the LeviLamina ranges `llRanges`:
 * the first pair found by searching the LeviLamina versions of
 * `gameToLLVersions` that satisfy them, stable ones first and then newest
 * first, and taking for each the newest game version the DB lists it for
 * that satisfies `gameRanges` (the ranges of its dependencies on the client
 * game, none: any) among `availableGames` (every game version when null);
 * mirrors modindex.SetupTarget. With `gameRanges` alone: the newest of
 * `availableGames` (else of the DB's game versions) that satisfies them, and
 * `llVersion` "", as the release needs no LeviLamina; mirrors
 * modindex.GameSetupTarget. null when there is none.
 */
export const pickSetupTarget = (args: {
  llRanges: string[];
  gameRanges?: string[];
  gameToLLVersions: Record<string, string[]> | null | undefined;
  availableGames?: string[] | null;
}): { gameVersion: string; llVersion: string } | null => {
  const ranges = (args.llRanges || [])
    .map((item) => String(item || "").trim())
    .filter(Boolean);
  const gameRanges = (args.gameRanges || [])
    .map((item) => String(item || "").trim())
    .filter(Boolean);
  const db = args.gameToLLVersions || {};
  const satisfiesGameRanges = (game: string) =>
    gameRanges.length === 0 || isGameVersionCompatible(game, gameRanges);
  const available = args.availableGames
    ? args.availableGames
        .map((game) => String(game || "").trim().replace(/^v/i, ""))
        .filter(Boolean)
    : null;
  if (ranges.length === 0) {
    if (gameRanges.length === 0) return null;
    const candidates = (available || Object.keys(db).map((game) => game.trim()))
      .filter(Boolean)
      .sort((a, b) => compareVersions(b, a));
    const gameVersion = candidates.find((game) => satisfiesGameRanges(game));
    return gameVersion ? { gameVersion, llVersion: "" } : null;
  }
  const games = Object.keys(db)
    .map((game) => game.trim())
    .filter(Boolean)
    .filter(satisfiesGameRanges)
    .sort((a, b) => compareVersions(b, a));
  // "1.21.50.7" is the build "1.21.50.07".
  const isAvailable = (game: string) =>
    !available || available.some((item) => compareVersions(item, game) === 0);
  const loaders: string[] = [];
  for (const game of games) {
    for (const raw of db[game] || []) {
      const ll = String(raw || "").trim();
      if (ll && !loaders.includes(ll) && isLeviLaminaVersionCompatible(ll, ranges)) {
        loaders.push(ll);
      }
    }
  }
  loaders.sort((a, b) => {
    const stableA = isStableVersion(a);
    const stableB = isStableVersion(b);
    if (stableA !== stableB) return stableA ? -1 : 1;
    return compareModVersions(b, a);
  });
  for (const llVersion of loaders) {
    for (const gameVersion of games) {
      if (!isAvailable(gameVersion)) continue;
      if ((db[gameVersion] || []).some((ll) => String(ll || "").trim() === llVersion)) {
        return { gameVersion, llVersion };
      }
    }
  }
  return null;
};

/**
 * Whether a release can run on the instance. `compatibleLLVersions` are the
 * LeviLamina versions the instance can run (null when unknown, then every
 * release counts); a release that depends on no LeviLamina range runs on any.
 * `gameVersion` is the instance's game version, which must satisfy the
 * release's dependencies on the client game ("" when unknown: any does).
 */
const isFileCompatible = (
  file: Pick<PackageFileInfo, "llDependencyRanges" | "gameDependencyRanges" | "games">,
  compatibleLLVersions: string[] | null,
  gameVersion = "",
): boolean => {
  // The catalogue's games, worked out along every dependency, decide the
  // game; the LeviLamina ranges are still checked.
  if (gameVersion && file.games?.length && !gamesIncludeVersion(file.games, gameVersion)) {
    return false;
  }
  const gameRanges = Array.isArray(file.gameDependencyRanges)
    ? file.gameDependencyRanges
    : [];
  if (
    gameVersion &&
    !file.games?.length &&
    gameRanges.length > 0 &&
    !isGameVersionCompatible(gameVersion, gameRanges)
  ) {
    return false;
  }
  if (!compatibleLLVersions) return true;
  const ranges = Array.isArray(file.llDependencyRanges)
    ? file.llDependencyRanges
    : [];
  if (ranges.length === 0) return true;
  return compatibleLLVersions.some((llVersion) =>
    isLeviLaminaVersionCompatible(llVersion, ranges),
  );
};

/**
 * The release to offer for a package among those compatible with the
 * instance: the newest stable one, or the newest one when the installed
 * version is a prerelease and no stable one is newer than it (or when the
 * package has no stable release at all). "" when no release is compatible.
 * Whether it is an update is for isNewerVersion to say.
 */
export const pickTargetVersion = (
  pkg: Pick<PackageBasicInfo, "versions" | "files"> | null | undefined,
  installedVersion: string,
  compatibleLLVersions: string[] | null,
  gameVersion = "",
): string => {
  const files: Pick<
    PackageFileInfo,
    "version" | "prerelease" | "llDependencyRanges" | "gameDependencyRanges"
  >[] =
    Array.isArray(pkg?.files) && pkg.files.length > 0
      ? pkg.files
      : (Array.isArray(pkg?.versions) ? pkg.versions : []).map((version) => ({
          version,
          prerelease: !isStableVersion(version),
          llDependencyRanges: [],
        }));
  const compatible = files
    .map((file) => ({
      version: String(file?.version || "").trim(),
      // A pre-release is a version with a "-" (the catalogue's rule).
      prerelease: !isStableVersion(String(file?.version || "")),
      llDependencyRanges: file?.llDependencyRanges || [],
      gameDependencyRanges: file?.gameDependencyRanges || [],
    }))
    .filter(
      (file) =>
        Boolean(file.version) &&
        isFileCompatible(file, compatibleLLVersions, gameVersion),
    )
    .sort((a, b) => compareModVersions(b.version, a.version));
  if (compatible.length === 0) return "";

  const newest = compatible[0].version;
  const stable = compatible.find((file) => !file.prerelease)?.version || "";
  if (!stable) return newest;
  const installed = String(installedVersion || "").trim();
  if (isNewerVersion(stable, installed)) return stable;
  // A prerelease is offered only to an instance already on a prerelease.
  if (installed && !isStableVersion(installed)) return newest;
  return stable;
};

const formatChildPreview = (
  labels: string[],
): { preview: string; extra: number; deduped: string[] } => {
  const deduped = Array.from(
    new Set(labels.map((item) => String(item || "").trim()).filter(Boolean)),
  );
  deduped.sort((a, b) =>
    a.localeCompare(b, undefined, { sensitivity: "base" }),
  );
  const previewItems = deduped.slice(0, 2);
  return {
    preview: previewItems.join(", "),
    extra: Math.max(0, deduped.length - previewItems.length),
    deduped,
  };
};

export const buildDefaultModPackageState = (): ModPackageState => ({
  sourceType: "none",
  identifier: "",
  identifierKey: "",
  targetVersion: "",
  canUpdate: false,
  packageName: "",
  mappingKind: "none",
  matchedAlias: "",
});

export const resolveModFolder = (mod: types.ModInfo): string => {
  const folder = String((mod as any)?.folder || "").trim();
  if (folder) return folder;
  return String(mod?.name || "").trim();
};

export const isLeviLaminaMod = (mod: types.ModInfo): boolean =>
  normalizeName(mod?.name || "") === LEVILAMINA_NORMALIZED;

export const filterVisibleMods = (
  mods: types.ModInfo[] | null | undefined,
): types.ModInfo[] =>
  Array.isArray(mods) ? mods.filter((mod) => !isLeviLaminaMod(mod)) : [];

export const parsePackageInstallState = (
  value: unknown,
): PackageInstallState => {
  if (!value || typeof value !== "object" || Array.isArray(value)) {
    return {
      installed: false,
      explicitInstalled: false,
      installedVersion: "",
      error: "",
    };
  }
  const record = value as Record<string, unknown>;
  const folders = Array.isArray(record.folders)
    ? Array.from(
        new Set(
          record.folders
            .map((folder) => String(folder ?? "").trim())
            .filter(Boolean),
        ),
      )
    : [];
  return {
    installed: Boolean(record.installed),
    explicitInstalled: Boolean(record.explicitInstalled),
    installedVersion: String(record.installedVersion ?? "").trim(),
    error: String(record.error ?? "").trim(),
    identifier: String(record.identifier ?? "").trim(),
    folders,
  };
};

export const buildSelfVariantCandidates = (
  relations: PackageSelfVariantRelation[],
): PackageAliasCandidate[] => {
  const dedup = new Map<string, PackageAliasCandidate>();

  for (const relation of relations || []) {
    const identifier = String(relation.identifier || "").trim();
    const identifierKey = normalizeIdentifier(identifier);
    const lookupKey = normalizeIdentifierLookupKey(identifierKey);
    if (!identifier || !identifierKey || !lookupKey) continue;
    const packageName = String(relation.packageName || "").trim() || identifier;
    const packageHints = buildPackageHints(packageName, identifier);

    for (const rawAlias of relation.aliases || []) {
      const alias = normalizeName(rawAlias || "");
      if (!alias) continue;

      const key = `${lookupKey}::${alias}`;
      if (dedup.has(key)) continue;

      dedup.set(key, {
        identifier,
        identifierKey,
        lookupKey,
        packageName,
        alias,
        matchTokens: buildAliasMatchTokens(alias),
        packageHints,
      });
    }
  }

  return Array.from(dedup.values());
};

/**
 * Maps the mod folders the package manager records to the package that owns
 * them, keyed by folder in lower case. The install record is authoritative: a
 * package's display name need not match its mods' manifest names (TACZ
 * Bedrock installs the "tacz" folder), while the heuristics below only know a
 * package through its catalogue name.
 */
export const buildInstalledPackageFolders = (
  states: Iterable<PackageInstallState>,
): Map<string, InstalledPackageFolderBinding> => {
  const map = new Map<string, InstalledPackageFolderBinding>();
  for (const state of states) {
    if (!state?.installed) continue;
    const identifier = String(state.identifier || "").trim();
    if (!identifier) continue;
    const folders = Array.isArray(state.folders) ? state.folders : [];
    for (const raw of folders) {
      const folder = String(raw || "").trim();
      const key = folder.toLowerCase();
      if (!key || map.has(key)) continue;
      map.set(key, {
        identifier,
        identifierKey: normalizeIdentifier(identifier),
        packageName: identifier,
      });
    }
  }
  return map;
};

export const buildModPackageStateByFolder = (args: {
  modsInfo: types.ModInfo[];
  pkgSourceLoaded: boolean;
  selfVariantCandidates: PackageAliasCandidate[];
  pkgPackagesByName: Record<string, PackageBasicInfo[]>;
  pkgPackageByIdentifier: Record<string, PackageBasicInfo>;
  /**
   * The mod folders the install records give each package. A folder recorded
   * by a package belongs to it whatever the mod's manifest or the package
   * name; the name heuristics only handle workspaces without install records.
   */
  installedPackageFolders?: Map<string, InstalledPackageFolderBinding>;
  /**
   * The LeviLamina versions the instance can run; only releases compatible
   * with one of them are offered. Null or omitted when unknown.
   */
  compatibleLLVersions?: string[] | null;
  /**
   * The instance's game version; only releases whose dependencies on the
   * client game it satisfies are offered. "" or omitted when unknown.
   */
  gameVersion?: string;
}): Map<string, ModPackageState> => {
  const map = new Map<string, ModPackageState>();
  const {
    modsInfo,
    pkgSourceLoaded,
    selfVariantCandidates,
    pkgPackagesByName,
    pkgPackageByIdentifier,
    installedPackageFolders,
  } = args;
  const compatibleLLVersions = args.compatibleLLVersions ?? null;
  const gameVersion = String(args.gameVersion || "").trim();

  const selfVariantCandidatesByAlias = new Map<string, PackageAliasCandidate[]>();
  for (const candidate of selfVariantCandidates) {
    const list = selfVariantCandidatesByAlias.get(candidate.alias) || [];
    list.push(candidate);
    selfVariantCandidatesByAlias.set(candidate.alias, list);
  }

  for (const mod of modsInfo) {
    const folder = resolveModFolder(mod);
    if (!folder) continue;

    if (isLeviLaminaMod(mod)) {
      map.set(folder, {
        sourceType: "levilamina",
        identifier: "",
        identifierKey: "",
        targetVersion: "",
        canUpdate: false,
        packageName: "",
        mappingKind: "none",
        matchedAlias: "",
      });
      continue;
    }

    if (!pkgSourceLoaded) {
      map.set(folder, buildDefaultModPackageState());
      continue;
    }

    // The install record is authoritative: the package manager writes the
    // files of the package's mods under mods/<folder>/.
    const installedPackage = installedPackageFolders?.get(
      folder.trim().toLowerCase(),
    );
    if (installedPackage) {
      const matchedPackage =
        pkgPackageByIdentifier[
          normalizeIdentifierLookupKey(
            installedPackage.identifierKey || installedPackage.identifier,
          )
        ];
      const targetVersion = pickTargetVersion(
        matchedPackage,
        mod.version || "",
        compatibleLLVersions,
        gameVersion,
      );
      const canUpdate = isNewerVersion(targetVersion, mod.version || "");
      const identifier = String(
        matchedPackage?.identifier || installedPackage.identifier,
      ).trim();
      const identifierKey = normalizeIdentifier(identifier);

      map.set(folder, {
        sourceType: "unique",
        identifier,
        identifierKey,
        targetVersion,
        canUpdate,
        packageName:
          String(matchedPackage?.name || "").trim() ||
          installedPackage.packageName ||
          identifier,
        mappingKind: "install",
        matchedAlias: "",
      });
      continue;
    }

    const aliasesToCheck = [
      normalizeName(mod.name || ""),
      normalizeName(folder),
    ]
      .filter(Boolean)
      .filter((value, index, arr) => arr.indexOf(value) === index);

    const aliasMatchesMap = new Map<string, PackageAliasCandidate>();
    for (const alias of aliasesToCheck) {
      const candidates = selfVariantCandidatesByAlias.get(alias) || [];
      for (const candidate of candidates) {
        aliasMatchesMap.set(candidate.lookupKey, candidate);
      }
    }

    if (aliasMatchesMap.size === 0) {
      const valuesToMatch = [
        normalizeMatchValue(mod.name || ""),
        normalizeMatchValue(folder),
      ]
        .filter(Boolean)
        .filter((value, index, arr) => arr.indexOf(value) === index);

      for (const candidate of selfVariantCandidates) {
        if (!isSelfVariantCandidateFuzzyMatched(candidate, valuesToMatch)) {
          continue;
        }
        aliasMatchesMap.set(candidate.lookupKey, candidate);
      }
    }

    const aliasMatches = Array.from(aliasMatchesMap.values());
    if (aliasMatches.length > 1) {
      map.set(folder, {
        sourceType: "ambiguous",
        identifier: "",
        identifierKey: "",
        targetVersion: "",
        canUpdate: false,
        packageName: "",
        mappingKind: "self_variant",
        matchedAlias: "",
      });
      continue;
    }

    if (aliasMatches.length === 1) {
      const matched = aliasMatches[0];
      const matchedPackage = pkgPackageByIdentifier[matched.lookupKey];
      const targetVersion = pickTargetVersion(
        matchedPackage,
        mod.version || "",
        compatibleLLVersions,
        gameVersion,
      );
      const canUpdate = isNewerVersion(targetVersion, mod.version || "");
      const resolvedIdentifier = String(
        matchedPackage?.identifier || matched.identifier,
      ).trim();
      const resolvedIdentifierKey = normalizeIdentifier(
        resolvedIdentifier || matched.identifierKey,
      );

      map.set(folder, {
        sourceType: matchedPackage ? "unique" : "none",
        identifier: resolvedIdentifier,
        identifierKey: resolvedIdentifierKey,
        targetVersion,
        canUpdate,
        packageName:
          String(matchedPackage?.name || "").trim() || matched.packageName,
        mappingKind: "self_variant",
        matchedAlias: matched.alias,
      });
      continue;
    }

    const normalizedModName = normalizeName(mod.name || "");
    const nameCandidates = normalizedModName
      ? pkgPackagesByName[normalizedModName] || []
      : [];

    if (nameCandidates.length === 0) {
      map.set(folder, buildDefaultModPackageState());
      continue;
    }

    if (nameCandidates.length > 1) {
      map.set(folder, {
        sourceType: "ambiguous",
        identifier: "",
        identifierKey: "",
        targetVersion: "",
        canUpdate: false,
        packageName: "",
        mappingKind: "name",
        matchedAlias: "",
      });
      continue;
    }

    const matched = nameCandidates[0];
    const targetVersion = pickTargetVersion(
      matched,
      mod.version || "",
      compatibleLLVersions,
      gameVersion,
    );
    const canUpdate = isNewerVersion(targetVersion, mod.version || "");
    const resolvedIdentifier = String(matched.identifier || "").trim();
    const resolvedIdentifierKey = normalizeIdentifier(resolvedIdentifier);

    map.set(folder, {
      sourceType: "unique",
      identifier: resolvedIdentifier,
      identifierKey: resolvedIdentifierKey,
      targetVersion,
      canUpdate,
      packageName: matched.name || "",
      mappingKind: "name",
      matchedAlias: "",
    });
  }

  return map;
};

export type CandidatePackageIdentifier = {
  identifier: string;
  identifierKey: string;
};

export const collectCandidatePackageIdentifiers = (
  modPackageStateByFolder: Map<string, ModPackageState>,
): CandidatePackageIdentifier[] => {
  const identifiers = new Map<string, CandidatePackageIdentifier>();
  for (const state of modPackageStateByFolder.values()) {
    if (state.sourceType !== "unique") continue;
    const identifier = String(state.identifier || "").trim();
    const identifierKey = normalizeIdentifier(
      state.identifierKey || state.identifier,
    );
    const lookupKey = normalizeIdentifierLookupKey(identifierKey || identifier);
    if (!identifier || !identifierKey || !lookupKey) continue;
    if (!identifiers.has(lookupKey)) {
      identifiers.set(lookupKey, { identifier, identifierKey });
    }
  }
  return Array.from(identifiers.values()).sort((a, b) =>
    a.identifierKey.localeCompare(b.identifierKey, undefined, {
      sensitivity: "base",
    }),
  );
};

export const buildListItems = (args: {
  modsInfo: types.ModInfo[];
  modPackageStateByFolder: Map<string, ModPackageState>;
  pkgInstallStateByIdentifier: Map<string, PackageInstallState>;
  enabledByFolder: Map<string, boolean>;
  sortDirection?: "asc" | "desc";
}): { pkgGroupItems: PackageGroupItem[]; normalItems: ModListItem[] } => {
  const {
    modsInfo,
    modPackageStateByFolder,
    pkgInstallStateByIdentifier,
    enabledByFolder,
    sortDirection = "asc",
  } = args;

  const grouped = new Map<
    string,
    {
      identifier: string;
      identifierKey: string;
      packageName: string;
      mods: types.ModInfo[];
      folders: string[];
      childLabels: string[];
      targetVersion: string;
      hasSelfVariantMapping: boolean;
    }
  >();

  for (const mod of modsInfo) {
    const folder = resolveModFolder(mod);
    if (!folder) continue;

    const state = modPackageStateByFolder.get(folder);
    if (
      !state ||
      state.sourceType !== "unique" ||
      !state.identifier ||
      !state.identifierKey
    ) {
      continue;
    }

    const lookupKey = normalizeIdentifierLookupKey(
      state.identifierKey || state.identifier,
    );
    if (!lookupKey) {
      continue;
    }

    if (!grouped.has(lookupKey)) {
      grouped.set(lookupKey, {
        identifier: state.identifier,
        identifierKey: state.identifierKey,
        packageName: state.packageName || mod.name || state.identifier,
        mods: [],
        folders: [],
        childLabels: [],
        targetVersion: state.targetVersion,
        hasSelfVariantMapping: false,
      });
    }

    const current = grouped.get(lookupKey)!;
    current.mods.push(mod);
    current.folders.push(folder);
    current.hasSelfVariantMapping =
      current.hasSelfVariantMapping || state.mappingKind === "self_variant";

    // a legacy client variant's alias (`client_lua`) is shown as the variant
    // it is folded into (`lua`; `client` is the default one, so the mod's name)
    const childLabel =
      (state.mappingKind === "self_variant" && state.matchedAlias
        ? foldVariantName(state.matchedAlias)
        : "") || normalizeName(mod.name || "") || normalizeName(folder);
    if (childLabel) current.childLabels.push(childLabel);
  }

  const pkgGroupItems: PackageGroupItem[] = [];
  for (const group of grouped.values()) {
    const installState = pkgInstallStateByIdentifier.get(
      normalizeIdentifierLookupKey(group.identifierKey),
    );
    const installedByPackage = Boolean(installState?.installed);
    const queryError = String(installState?.error || "").trim();
    const treatedAsPackage =
      installedByPackage ||
      (group.hasSelfVariantMapping && Boolean(queryError));
    if (!treatedAsPackage) continue;

    const uniqueFolders = Array.from(new Set(group.folders));
    const allEnabled =
      uniqueFolders.length > 0 &&
      uniqueFolders.every((folder) => Boolean(enabledByFolder.get(folder)));
    const anyEnabled = uniqueFolders.some((folder) =>
      Boolean(enabledByFolder.get(folder)),
    );

    const targetVersion = group.targetVersion || "";
    const installedVersionFromState = String(
      installState?.installedVersion || "",
    ).trim();
    const uniqueModVersions = Array.from(
      new Set(
        group.mods
          .map((mod) => String(mod.version || "").trim())
          .filter(Boolean),
      ),
    );
    const installedVersion =
      installedVersionFromState ||
      (uniqueModVersions.length === 1 ? uniqueModVersions[0] : "");
    const explicitInstalled = Boolean(installState?.explicitInstalled);
    // lip's installed version when it has one: a package's mods can carry
    // versions of their own.
    const canUpdate = installedVersionFromState
      ? isNewerVersion(targetVersion, installedVersionFromState)
      : group.mods.some((mod) =>
          isNewerVersion(targetVersion, mod.version || ""),
        );

    const previewData = formatChildPreview(group.childLabels);

    pkgGroupItems.push({
      kind: "packages",
      key: `pkg:${group.identifierKey}`,
      identifier: group.identifier,
      identifierKey: group.identifierKey,
      displayIdentifier: group.identifier,
      packageName: group.packageName || group.identifier,
      installedVersion,
      explicitInstalled,
      folders: uniqueFolders,
      mods: group.mods,
      childLabels: previewData.deduped,
      childPreview: previewData.preview,
      extraChildrenCount: previewData.extra,
      allEnabled,
      anyEnabled,
      pkgState: {
        sourceType: "unique",
        identifier: group.identifier,
        identifierKey: group.identifierKey,
        targetVersion,
        canUpdate,
        packageName: group.packageName || group.identifier,
        mappingKind: group.hasSelfVariantMapping ? "self_variant" : "name",
        matchedAlias: "",
      },
    });
  }

  pkgGroupItems.sort((a, b) => {
    const nameA = String(a.packageName || "").toLowerCase();
    const nameB = String(b.packageName || "").toLowerCase();
    if (nameA < nameB) return sortDirection === "asc" ? -1 : 1;
    if (nameA > nameB) return sortDirection === "asc" ? 1 : -1;
    return 0;
  });

  const pkgManagedFolderSet = new Set<string>();
  for (const group of pkgGroupItems) {
    for (const folder of group.folders) {
      pkgManagedFolderSet.add(folder);
    }
  }

  const normalMods = modsInfo.filter((mod) => {
    const folder = resolveModFolder(mod);
    return folder ? !pkgManagedFolderSet.has(folder) : false;
  });

  normalMods.sort((a, b) => {
    const nameA = String(a.name || "").toLowerCase();
    const nameB = String(b.name || "").toLowerCase();
    if (nameA < nameB) return sortDirection === "asc" ? -1 : 1;
    if (nameA > nameB) return sortDirection === "asc" ? 1 : -1;
    return 0;
  });

  const normalItems: ModListItem[] = normalMods.map((mod) => {
    const folder = resolveModFolder(mod);
    return {
      kind: "mod",
      key: `mod:${folder}`,
      folder,
      mod,
      pkgState: modPackageStateByFolder.get(folder) || buildDefaultModPackageState(),
    };
  });

  return { pkgGroupItems, normalItems };
};

type ModRow = ModListItem | PackageGroupItem;

export const modRowVersion = (item: ModRow) =>
  item.kind === "mod" ? item.mod.version : item.installedVersion;

export const sortModRows = (items: ModRow[], direction: "asc" | "desc" = "asc") => {
  const name = (item: ModRow) =>
    item.kind === "mod" ? item.mod.name : item.packageName;
  const order = direction === "asc" ? 1 : -1;
  const collator = new Intl.Collator(undefined, { numeric: true, sensitivity: "base" });
  return items.sort((a, b) => order * collator.compare(name(a), name(b)));
};
