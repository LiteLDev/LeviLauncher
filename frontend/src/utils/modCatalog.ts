// The mod catalogue of levimc.org/mods as the launcher reads, searches and
// filters it: a port of the site's pure logic (the shared contract's A1-A5:
// mods/src/data/{featured-tags,licenses,sides}.ts, mods/src/lib/{search,
// catalog-query}.ts and preferredVariant of mods/src/lib/manifest.ts), so the
// launcher finds and counts exactly what the site does. The launcher forces
// the side ("client") and the platform (its RID), so it shows no Side or
// Platform filter; everything else matches the site.
//
// This module has no imports and no side effects: scripts/modCatalog.test.mjs
// runs it under node --test against the shared fixture in
// internal/modindex/testdata (the same bytes the Go modindex tests read).

// ------------------------------------------------------------------ JSON

/** Where an entry of a package file runs: the dedicated server or the client. */
export type ModSide = "server" | "client";

/** The sides, server first, as the JSON lists them. */
export const MOD_SIDES: readonly ModSide[] = ["server", "client"];

/** The side the launcher installs for. */
export const LAUNCHER_SIDE: ModSide = "client";

/** The platform (.NET RID) the launcher installs for (the Go engine's CurrentPlatform on Windows x64). */
export const LAUNCHER_PLATFORM = "win-x64";

/** A mod of `/mods/index.json` (`mods[]`). */
export interface ModCatalogEntry {
  /** `github.com/<owner>/<repo>`. */
  id: string;
  name: string;
  description: string;
  /** The repository owner: the author, linked to `https://github.com/<owner>`. */
  owner: string;
  /** The mod's logo, else the owner's avatar. */
  logo: string;
  /** Raw manifest tags. */
  tags: string[];
  side: ModSide[];
  /** RIDs any entry of the latest version runs on. */
  platform: string[];
  /** Minecraft versions any version runs on, newest first. */
  gameVersions: string[];
  /** What the latest version depends on: bare id → range. */
  deps: Record<string, string>;
  stars: number;
  /** How many times it was downloaded; undefined when the index does not say. */
  downloads?: number;
  /**
   * Its rank among all the mods of the index (popularityRanks): 0 is the
   * most popular; the popularity sort puts the lowest first.
   */
  percentile: number;
  /** The displayed popularity (popularityRanks); 0 when unknown. */
  heat: number;
  /** SPDX id, as GitHub reports it. */
  license?: string;
  updated: string;
  created?: string;
  url: string;
  json: string;
  requiredBy: number;
  /** Position in the index (its default order: "relevance" without a search). */
  order: number;
  /**
   * Whether the latest version is a modpack (an entry of it has `@modpack`):
   * the index's `modpack: true`, absent otherwise.
   */
  modpack: boolean;
  /**
   * What the latest version installs (the index's `kinds`): `["modpack"]`
   * alone, else any of mod, addon and world, in {@link MOD_CATEGORIES}' order.
   * An index without `kinds` gives `["modpack"]` or `["mod"]` by `modpack`.
   * See {@link categoriesOf}.
   */
  kinds: ModCategory[];
}

/** An entry of a variant of a version. */
export interface PackageEntry {
  side: ModSide;
  platform: string;
  /** Dependency key (`<id>[#<variant>]`) → version range, without the virtual dependencies. */
  deps: Record<string, string>;
  /** Whether `deps` has the virtual dependency `@modpack`: the entry is that of a modpack. */
  modpack: boolean;
  /** The range of its dependency on the client game (`github.com/LiteLDev/minecraft`), which is not in `deps`. */
  game?: string;
}

/** A version of a mod's detail (`versions[]`, newest first). */
export interface PackageVersion {
  version: string;
  prerelease: boolean;
  released?: string;
  releaseUrl: string;
  manifestUrl: string;
  /** 4 for a version read from a `lip.toml`; absent for one read from a `tooth.json` (format 3 and older). */
  format?: number;
  info: { name: string; description: string; tags: string[]; logo?: string };
  /**
   * Variant name (`""`: the default) → its entries, a `tooth.json` version's
   * legacy client variants folded ({@link foldLegacyClientVariants}).
   */
  variants: Record<string, PackageEntry[]>;
  /**
   * The client game versions (`major.minor.patch`, newest first) the
   * catalogue says the version runs on, worked out along its dependencies
   * (`games.client`); absent when the catalogue gives none.
   */
  clientGames?: string[];
}

/** A mod another one refers to. */
export interface CatalogModRef {
  id: string;
  name: string;
  owner: string;
  url?: string;
}

/** `/mods/<id>/index.json`. */
export interface CatalogModDetail {
  url: string;
  id: string;
  canonical?: string;
  name: string;
  description: string;
  owner: string;
  logo: string;
  repository: string;
  issues?: string;
  releases: string;
  stars: number;
  updated: string;
  published?: string;
  created?: string;
  license?: string;
  side: ModSide[];
  platform: string[];
  gameVersions: string[];
  tags: string[];
  latest: { variant: string; version: string; install: string };
  readmes: { file: string; lang: string | null; text: string }[];
  versions: PackageVersion[];
  /** By lower-case id. */
  dependencies: Record<string, CatalogModRef>;
  requiredBy: CatalogModRef[];
}

type JsonRecord = Record<string, unknown>;

const isRecord = (value: unknown): value is JsonRecord =>
  Boolean(value) && typeof value === "object" && !Array.isArray(value);

const str = (value: unknown): string => (typeof value === "string" ? value.trim() : "");

const optStr = (value: unknown): string | undefined => str(value) || undefined;

const strings = (value: unknown): string[] =>
  Array.isArray(value) ? value.map(str).filter(Boolean) : [];

const num = (value: unknown): number => {
  const n = typeof value === "number" ? value : Number(value);
  return Number.isFinite(n) ? n : 0;
};

const isSide = (value: string): value is ModSide => value === "server" || value === "client";

const sides = (value: unknown): ModSide[] => {
  const list = strings(value).map((s) => s.toLowerCase());
  return MOD_SIDES.filter((s) => list.includes(s));
};

/** The virtual dependency that marks the entry of a modpack, and its only value (lip.toml(5), "Keys"). */
export const MODPACK_KEY = "@modpack";
export const MODPACK_RANGE = "*";

/** Whether a key of `deps` is a virtual dependency: it starts with `@` and names no package. */
export const isVirtualDependency = (key: string): boolean => key.trim().startsWith("@");

/** A key of `deps` without a path prefix ("bds", "LeviLamina#client") is `github.com/LiteLDev/<name>`. */
export const expandBare = (key: string): string => {
  const k = key.trim();
  return /^[^/#@]+([#@]|$)/.test(k) ? `github.com/LiteLDev/${k}` : k;
};

/** Whether a key of `deps` is a game dependency (the client or the server), a virtual package never fetched. */
export const isGameDependency = (key: string): boolean =>
  /^github\.com\/liteldev\/(minecraft|bds)$/i.test(expandBare(key));

/** A package id or identity as the user sees it: without `levimc.internal/`. Never a key to look a package up by. */
export const displayPackageId = (id: string): string => (id || "").replace(/^levimc\.internal\//i, "");

/** The dependencies of `deps`, written in full, without the virtual ones and the game dependencies. */
const rangeMap = (value: unknown): Record<string, string> => {
  const out: Record<string, string> = {};
  if (!isRecord(value)) return out;
  for (const [key, range] of Object.entries(value)) {
    const k = expandBare(key);
    const r = str(range);
    if (k && r && !isVirtualDependency(k) && !isGameDependency(k)) out[k] = r;
  }
  return out;
};

/** The mods of `/mods/index.json`, in its order; an entry without an id is dropped. */
export function parseModCatalog(json: unknown): ModCatalogEntry[] {
  if (!isRecord(json) || !Array.isArray(json.mods)) return [];
  const out: ModCatalogEntry[] = [];
  for (const mod of json.mods) {
    if (!isRecord(mod)) continue;
    const id = str(mod.id);
    if (!id) continue;
    out.push({
      id,
      name: str(mod.name) || id.split("/").pop() || id,
      description: str(mod.description),
      owner: str(mod.owner) || ownerOf(id),
      logo: str(mod.logo),
      tags: strings(mod.tags),
      side: sides(mod.side),
      platform: strings(mod.platform),
      gameVersions: strings(mod.gameVersions),
      deps: rangeMap(mod.deps),
      stars: num(mod.stars),
      downloads: typeof mod.downloads === "number" && Number.isFinite(mod.downloads) ? mod.downloads : undefined,
      percentile: 1,
      heat: 0,
      license: optStr(mod.license),
      updated: str(mod.updated),
      created: optStr(mod.created),
      url: str(mod.url),
      json: str(mod.json),
      requiredBy: num(mod.requiredBy),
      order: out.length,
      modpack: mod.modpack === true,
      kinds: kindsOf(mod.kinds, mod.modpack === true),
    });
  }
  // Ranked among the whole index, before the launcher's side and platform.
  const ranks = popularityRanks(out.map((m) => m.stars), out.map((m) => m.downloads ?? 0));
  out.forEach((m, i) => {
    m.percentile = ranks[i].percentile;
    m.heat = ranks[i].heat;
  });
  return out;
}

/** How popular a mod is among the mods of the index (popularityRanks). */
export interface PopularityRank {
  /** k / N: 0 is the most popular. */
  percentile: number;
  /** The displayed popularity value. */
  heat: number;
}

/**
 * Ranks each mod by its stars and downloads (a missing count is 0) among
 * all the mods of the index, as every client of the catalogue does (the
 * site, lip, the launchers; internal/modindex.Ranks): k is how many mods
 * have more stars or more downloads than it, whichever is more, the
 * percentile is k / N and the heat is round(sqrt((S[k]+1) * (D[k]+1))) - 1
 * with S and D the stars and downloads sorted most first.
 */
export function popularityRanks(stars: readonly number[], downloads: readonly number[]): PopularityRank[] {
  const n = stars.length;
  const desc = (values: readonly number[]) => [...values].sort((a, b) => b - a);
  const s = desc(stars);
  const d = desc(stars.map((_, i) => downloads[i] ?? 0));
  // How many values of a list sorted most first exceed v.
  const above = (list: number[], v: number) => {
    let lo = 0;
    let hi = list.length;
    while (lo < hi) {
      const mid = (lo + hi) >> 1;
      if (list[mid] > v) lo = mid + 1;
      else hi = mid;
    }
    return lo;
  };
  return stars.map((mine, i) => {
    const k = Math.max(above(s, mine), above(d, downloads[i] ?? 0));
    return { percentile: k / n, heat: Math.round(Math.sqrt((s[k] + 1) * (d[k] + 1))) - 1 };
  });
}

const parseEntry = (value: unknown): PackageEntry | null => {
  if (!isRecord(value)) return null;
  const side = str(value.side).toLowerCase();
  const platform = str(value.platform);
  if (!isSide(side) || !platform) return null;
  const modpack = isRecord(value.deps) && str(value.deps[MODPACK_KEY]) === MODPACK_RANGE;
  // The game dependency of a client entry is no package: rangeMap leaves it
  // out, and it is kept apart as the range of the client game.
  let game = "";
  if (isRecord(value.deps)) {
    for (const [key, range] of Object.entries(value.deps)) {
      if (isGameDependency(key) && isClientGameKey(expandBare(key))) game = str(range);
    }
  }
  return { side, platform, deps: rangeMap(value.deps), modpack, ...(game ? { game } : {}) };
};

const parseVariants = (value: unknown): Record<string, PackageEntry[]> => {
  const out: Record<string, PackageEntry[]> = {};
  if (!isRecord(value)) return out;
  for (const [name, entries] of Object.entries(value)) {
    if (!Array.isArray(entries)) continue;
    out[name.trim()] = entries.map(parseEntry).filter((e): e is PackageEntry => e !== null);
  }
  return out;
};

const parseRef = (value: unknown): CatalogModRef | null => {
  if (!isRecord(value)) return null;
  const id = str(value.id);
  if (!id) return null;
  return { id, name: str(value.name) || id, owner: str(value.owner), url: optStr(value.url) };
};

/**
 * A mod's detail (`/mods/<id>/index.json`), or null when it is not one (no
 * id, or the earlier shape of the site: `tooth` instead of `id`).
 */
export function parseCatalogModDetail(json: unknown): CatalogModDetail | null {
  if (!isRecord(json)) return null;
  const id = str(json.id);
  if (!id || !Array.isArray(json.versions)) return null;
  const versions: PackageVersion[] = [];
  for (const v of json.versions) {
    if (!isRecord(v)) continue;
    const version = str(v.version);
    if (!version) continue;
    const info = isRecord(v.info) ? v.info : {};
    versions.push({
      version,
      // A pre-release is a version with a semver pre-release part ("-"),
      // as everywhere in the catalogue's clients.
      prerelease: version.includes("-"),
      released: optStr(v.released),
      releaseUrl: str(v.releaseUrl),
      manifestUrl: str(v.manifestUrl),
      ...(typeof v.format === "number" ? { format: v.format } : {}),
      info: { name: str(info.name), description: str(info.description), tags: strings(info.tags), logo: optStr(info.logo) },
      variants: parseVariants(v.variants),
      ...(isRecord(v.games) && strings(v.games.client).length > 0
        ? { clientGames: strings(v.games.client) }
        : {}),
    });
  }
  for (const v of versions) v.variants = foldLegacyClientVariants(v);
  const latest = isRecord(json.latest) ? json.latest : {};
  const dependencies: Record<string, CatalogModRef> = {};
  if (isRecord(json.dependencies)) {
    for (const [key, value] of Object.entries(json.dependencies)) {
      const ref = parseRef(value);
      if (ref) dependencies[key.toLowerCase()] = ref;
    }
  }
  return {
    url: str(json.url),
    id,
    canonical: optStr(json.canonical),
    name: str(json.name) || id.split("/").pop() || id,
    description: str(json.description),
    owner: str(json.owner) || ownerOf(id),
    logo: str(json.logo),
    repository: str(json.repository),
    issues: optStr(json.issues),
    releases: str(json.releases),
    stars: num(json.stars),
    updated: str(json.updated),
    published: optStr(json.published),
    created: optStr(json.created),
    license: optStr(json.license),
    side: sides(json.side),
    platform: strings(json.platform),
    gameVersions: strings(json.gameVersions),
    tags: strings(json.tags),
    latest: { variant: typeof latest.variant === "string" ? foldVariantName(latest.variant) : "", version: str(latest.version), install: str(latest.install) },
    readmes: Array.isArray(json.readmes)
      ? json.readmes.filter(isRecord).map((r) => ({ file: str(r.file), lang: typeof r.lang === "string" ? r.lang : null, text: typeof r.text === "string" ? r.text : "" }))
      : [],
    versions,
    dependencies,
    requiredBy: Array.isArray(json.requiredBy) ? json.requiredBy.map(parseRef).filter((r): r is CatalogModRef => r !== null) : [],
  };
}

// Legacy client variants. A version read from a `tooth.json` (format 3 and
// older) keeps its server build in the variant `""` and its client build in
// `client`, or in `client_<y>` next to `<y>`; one read from a `lip.toml` has
// both builds in `""` (or `<y>`). Version 5 of the catalogue folds them (as
// levimc.org/mods shows them); version 4 does not. The launcher folds them
// either way, never names them to the user, and asks the package engine for
// the legacy variant when it installs a `tooth.json` version (the backend's
// modindex.InstallVariant), since that is where the client build is.

/** The variant a legacy client variant stands for (`client` → `""`, `client_lua` → `lua`); `null` for any other name. */
export function legacyClientBase(name: string): string | null {
  if (name === "client") return "";
  return /^client_[A-Za-z0-9][A-Za-z0-9._-]*$/.test(name) ? name.slice("client_".length) : null;
}

/** A variant name as the launcher shows it: a legacy client variant as its base. */
export const foldVariantName = (name: string): string => legacyClientBase(name) ?? name;

/**
 * An identifier (`<id>#<variant>`) as the launcher shows it: `<id>#client`
 * as `<id>#` (the default variant), `<id>#client_<y>` as `<id>#<y>`. Without
 * `#` it is as it is.
 */
export function foldVariantIdentifier(identifier: string): string {
  const hash = identifier.indexOf("#");
  if (hash < 0) return identifier;
  return `${identifier.slice(0, hash)}#${foldVariantName(identifier.slice(hash + 1))}`;
}

/** An installed identity as the launcher shows it: `<id>#client` as `<id>`, `<id>#client_<y>` as `<id>#<y>`. */
export function displayIdentity(identity: string): string {
  const folded = foldVariantIdentifier(identity);
  return folded.endsWith("#") && folded !== identity ? folded.slice(0, -1) : folded;
}

/**
 * A version's variants with its legacy client variants folded: for a
 * `tooth.json` version, `client` (or `client_<y>`) with a client entry is
 * part of `""` (or `<y>`), its client entries taking the place of the
 * base's on their platforms, its server entries left out. One without a
 * client entry stays; a `lip.toml` version, or one already folded, is as it
 * is.
 */
export function foldLegacyClientVariants(version: Pick<PackageVersion, "format" | "variants">): Record<string, PackageEntry[]> {
  if ((version.format ?? 0) >= 4) return version.variants;
  const out: Record<string, PackageEntry[]> = { ...version.variants };
  for (const name of Object.keys(version.variants).sort()) {
    const base = legacyClientBase(name);
    const entries = version.variants[name];
    if (base === null || !entries.some((e) => e.side === "client")) continue;
    const client = entries.filter((e) => e.side === "client");
    const platforms = new Set(client.map((e) => e.platform.toLowerCase()));
    out[base] = [...(out[base] ?? []).filter((e) => !(e.side === "client" && platforms.has(e.platform.toLowerCase()))), ...client];
    delete out[name];
  }
  return out;
}

/**
 * Whether a detail's latest version (the one `latest` names, else the
 * newest) is a modpack: an entry of it has `@modpack`. The index says so
 * itself (`modpack: true`); a detail has no such flag.
 */
export function detailIsModpack(detail: Pick<CatalogModDetail, "latest" | "versions">): boolean {
  const want = detail.latest.version;
  const latest = (want && detail.versions.find((v) => v.version === want)) || detail.versions[0];
  return !!latest && Object.values(latest.variants).some((entries) => entries.some((e) => e.modpack));
}

/** The owner segment of an id (`github.com/<owner>/<repo>`). */
export function ownerOf(id: string): string {
  const parts = id.split("/").filter(Boolean);
  return parts.length >= 3 ? parts[1] : parts.length === 2 ? parts[0] : "";
}

/** The author's GitHub page (decision 2: the author is always the repository owner). */
export const ownerUrl = (owner: string): string => (owner ? `https://github.com/${encodeURIComponent(owner)}` : "");

// ------------------------------------------------------------------ dependencies, variants

export const LEVILAMINA_ID = "github.com/LiteLDev/LeviLamina";

/** A dependency key's bare id (`github.com/o/r#client` → `github.com/o/r`) and variant. */
export function splitDependency(key: string): { id: string; variant: string } {
  const hash = key.indexOf("#");
  return hash < 0 ? { id: key, variant: "" } : { id: key.slice(0, hash), variant: key.slice(hash + 1) };
}

/** The dependency key names LeviLamina (any variant, any case). */
export const isLeviLaminaKey = (key: string): boolean =>
  splitDependency(key.trim()).id.toLowerCase() === LEVILAMINA_ID.toLowerCase();

/**
 * The client game (lip-package(7), "The client game"): a virtual package,
 * never read from a repository, that the game of the instance satisfies.
 */
export const CLIENT_GAME_ID = "github.com/LiteLDev/minecraft";

/** The dependency key names the client game (any variant or ref, any case). Mirrors pkgmodel.IsClientGame. */
export const isClientGameKey = (key: string): boolean =>
  splitDependency(key.trim()).id.split("@")[0].toLowerCase() === CLIENT_GAME_ID.toLowerCase();

/** An entry runs on the side and the platform. */
export const entryMatches = (entry: PackageEntry, side: ModSide, platform: string): boolean =>
  entry.side === side && entry.platform.toLowerCase() === platform.toLowerCase();

const variantRank = (name: string) => (name === "client" ? 0 : name === "" ? 1 : 2);

/** Variant names in the order rule A2 prefers them: `client`, the default `""`, then the others alphabetically. */
export const compareVariantNames = (a: string, b: string): number =>
  variantRank(a) - variantRank(b) || (a < b ? -1 : a > b ? 1 : 0);

/**
 * The variants with an entry for the side (and the platform, when given),
 * in the order of {@link compareVariantNames}.
 */
export function qualifyingVariants(variants: Record<string, readonly PackageEntry[]>, side: ModSide, platform?: string): string[] {
  return Object.keys(variants)
    .filter((name) => variants[name].some((e) => e.side === side && (platform === undefined || e.platform.toLowerCase() === platform.toLowerCase())))
    .sort(compareVariantNames);
}

/**
 * The variant to install for a side and platform (rule A2): among those with
 * an entry for them, `client`, then `""`, then the others alphabetically.
 * `undefined`: none has one.
 */
export function preferredVariant(variants: Record<string, readonly PackageEntry[]>, side: ModSide, platform?: string): string | undefined {
  return qualifyingVariants(variants, side, platform)[0];
}

/** The entries of a variant of a version that run on the side and platform. */
export function variantEntries(version: PackageVersion, variant: string, side: ModSide, platform: string): PackageEntry[] {
  return (version.variants[variant] ?? []).filter((e) => entryMatches(e, side, platform));
}

/** `<id>#<variant>`: what installs a variant (`<id>#` for the default variant). */
export const variantIdentifier = (id: string, variant: string): string => `${splitDependency(id).id}#${variant}`;

/** One version of a variant, for the side and platform: its dependencies, and the LeviLamina ranges among them. */
export interface PackageVariantFile {
  version: string;
  prerelease: boolean;
  released?: string;
  /** Dependency key → range, over the matching entries. */
  deps: Record<string, string>;
  /** The LeviLamina ranges of {@link deps}. */
  llRanges: string[];
  /** The ranges of {@link deps} on the client game ({@link CLIENT_GAME_ID}). */
  gameRanges: string[];
  /** The other dependencies. */
  otherDeps: Record<string, string>;
  /** Whether the version is a modpack: an entry has `@modpack`. */
  modpack: boolean;
  /** The catalogue's client games of the version ({@link PackageVersion.clientGames}). */
  games?: string[];
}

/** The versions (newest first, as the detail lists them) of a variant that has an entry for the side and platform. */
export function variantFiles(detail: Pick<CatalogModDetail, "versions">, variant: string, side: ModSide, platform: string): PackageVariantFile[] {
  const out: PackageVariantFile[] = [];
  for (const v of detail.versions) {
    const entries = variantEntries(v, variant, side, platform);
    if (!entries.length) continue;
    const deps: Record<string, string> = {};
    const otherDeps: Record<string, string> = {};
    const llRanges: string[] = [];
    const gameRanges: string[] = [];
    for (const e of entries) {
      if (e.game && !gameRanges.includes(e.game)) gameRanges.push(e.game);
      for (const [key, range] of Object.entries(e.deps)) {
        deps[key] = range;
        if (isLeviLaminaKey(key)) {
          if (!llRanges.includes(range)) llRanges.push(range);
        } else if (isClientGameKey(key)) {
          if (!gameRanges.includes(range)) gameRanges.push(range);
        } else otherDeps[key] = range;
      }
    }
    const modpack = entries.some((e) => e.modpack);
    out.push({ version: v.version, prerelease: v.prerelease, released: v.released, deps, llRanges, gameRanges, otherDeps, modpack,
      ...(side === "client" && v.clientGames?.length ? { games: v.clientGames } : {}) });
  }
  return out;
}

/**
 * The `#alias` variants a mod's own dependencies name
 * (`LegacyScriptEngine#client_lua`), lower case and sorted: installed mods
 * whose folder or name is such an alias belong to the package.
 */
export function selfVariantAliases(detail: Pick<CatalogModDetail, "id" | "versions">): string[] {
  const base = detail.id.toLowerCase();
  const aliases = new Set<string>();
  for (const v of detail.versions) {
    for (const entries of Object.values(v.variants)) {
      for (const e of entries) {
        for (const key of Object.keys(e.deps)) {
          const { id, variant } = splitDependency(key.trim().toLowerCase());
          const alias = variant.trim();
          if (id === base && key.includes("#") && alias) aliases.add(alias);
        }
      }
    }
  }
  return [...aliases].sort((a, b) => (a < b ? -1 : a > b ? 1 : 0));
}

/** The catalogue entries the launcher can install: an entry for its side and platform in the latest version. */
export function launcherEntries(entries: readonly ModCatalogEntry[], side: ModSide = LAUNCHER_SIDE, platform: string = LAUNCHER_PLATFORM): ModCatalogEntry[] {
  const p = platform.toLowerCase();
  return entries.filter((e) => e.side.includes(side) && e.platform.some((x) => x.toLowerCase() === p));
}

/**
 * Whether a detail has a variant the launcher can install: one with an entry
 * for the side and platform in some version. The index's `side` and
 * `platform` are unions over the latest version's entries, so a mod with
 * client entries only for Android and server entries only for Windows passes
 * {@link launcherEntries} for Windows without being installable there; Go
 * (modindex ParsePackageFor) and LeviLauncher-Android (PackageIndex.parsePackage) leave
 * such a mod out, as they do one whose detail did not load.
 */
export function hasLauncherVariant(
  detail: Pick<CatalogModDetail, "versions"> | null | undefined,
  side: ModSide = LAUNCHER_SIDE,
  platform: string = LAUNCHER_PLATFORM,
): boolean {
  return !!detail && detail.versions.some((v) => qualifyingVariants(v.variants, side, platform).length > 0);
}

// ------------------------------------------------------------------ platforms, game versions

/** The platforms launchers force (and the site lists first, in this order). */
export const FORCED_PLATFORMS: readonly string[] = ["win-x64", "win-arm64", "linux-x64", "linux-arm64", "android-arm64"];

/** The order pages list platforms in: {@link FORCED_PLATFORMS} first, in that order, then the others by name. */
export function comparePlatforms(a: string, b: string): number {
  const rank = (p: string) => {
    const i = FORCED_PLATFORMS.indexOf(p);
    return i < 0 ? FORCED_PLATFORMS.length : i;
  };
  return rank(a) - rank(b) || (a < b ? -1 : a > b ? 1 : 0);
}

function parseVersion(version: string): { nums: number[]; pre: string } | null {
  const m = /^v?(\d+(?:\.\d+)*)(?:-([0-9A-Za-z.-]+))?(?:\+.*)?$/.exec(version.trim());
  if (!m) return null;
  return { nums: m[1].split(".").map(Number), pre: m[2] ?? "" };
}

function comparePre(a: string, b: string): number {
  if (a === b) return 0;
  if (!a) return 1;
  if (!b) return -1;
  const pa = a.split(".");
  const pb = b.split(".");
  for (let i = 0; i < Math.max(pa.length, pb.length); i++) {
    const x = pa[i];
    const y = pb[i];
    if (x === undefined) return -1;
    if (y === undefined) return 1;
    const nx = /^\d+$/.test(x) ? Number(x) : NaN;
    const ny = /^\d+$/.test(y) ? Number(y) : NaN;
    const d = !Number.isNaN(nx) && !Number.isNaN(ny) ? nx - ny : x < y ? -1 : x > y ? 1 : 0;
    if (d) return d;
  }
  return 0;
}

/** Semver-like order of game versions (the site's); unparsable versions sort first. */
export function compareGameVersions(a: string, b: string): number {
  const va = parseVersion(a);
  const vb = parseVersion(b);
  if (!va || !vb) return va ? 1 : vb ? -1 : a.localeCompare(b);
  for (let i = 0; i < Math.max(va.nums.length, vb.nums.length); i++) {
    const d = (va.nums[i] ?? 0) - (vb.nums[i] ?? 0);
    if (d) return d;
  }
  return comparePre(va.pre, vb.pre);
}

/** A game version as the catalogue spells it: the first three numbers (`1.21.50.07` → `1.21.50`). */
export function catalogGameVersion(version: string): string {
  const m = /^v?(\d+)\.(\d+)\.(\d+)/.exec(version.trim());
  return m ? `${Number(m[1])}.${Number(m[2])}.${Number(m[3])}` : version.trim();
}

// ------------------------------------------------------------------ tags (A4)

/** Labels in the site's languages (search finds featured tags by any of them). */
export interface PackageLabels {
  en: string;
  "zh-CN": string;
  "zh-Hant": string;
}

/** A kit sprite of a featured tag (`kit/assets/sprites.mjs` key). */
export type ModTagSprite =
  | "compass"
  | "bug"
  | "flower"
  | "emerald"
  | "sword"
  | "apple"
  | "cog"
  | "bookQuill"
  | "potion"
  | "server"
  | "target"
  | "spawnEgg"
  | "clock"
  | "chat"
  | "chest"
  | "torch"
  | "minecart"
  | "pickaxe"
  | "grass";

export interface FeaturedTag {
  /** The tag itself, and the filter value that selects the group (`catalog.tags.<id>` names it in the UI). */
  id: string;
  /** Other (normalised) tags that count as this one. */
  aliases: readonly string[];
  label: PackageLabels;
  icon: ModTagSprite;
}

/**
 * In the order filters and chips list them: Modrinth's mod categories, with
 * its ids and in its order (`https://api.modrinth.com/v2/tag/category`,
 * `project_type: "mod"`). The aliases are tags mods already use, the former
 * featured tags (`visual`, `teleport`, `anticheat`, `bugfix`, `protocol`)
 * among them, so that older manifests and links still group.
 */
export const FEATURED_TAGS: readonly FeaturedTag[] = [
  {
    id: "adventure",
    aliases: [],
    label: { en: "Adventure", "zh-CN": "冒险", "zh-Hant": "冒險" },
    icon: "compass",
  },
  {
    id: "cursed",
    aliases: [],
    label: { en: "Cursed", "zh-CN": "奇奇怪怪", "zh-Hant": "奇奇怪怪" },
    icon: "bug",
  },
  {
    id: "decoration",
    aliases: [],
    label: { en: "Decoration", "zh-CN": "装饰", "zh-Hant": "裝飾" },
    icon: "flower",
  },
  {
    id: "economy",
    aliases: ["money"],
    label: { en: "Economy", "zh-CN": "经济", "zh-Hant": "經濟" },
    icon: "emerald",
  },
  {
    id: "equipment",
    aliases: [],
    label: { en: "Equipment", "zh-CN": "装备", "zh-Hant": "裝備" },
    icon: "sword",
  },
  {
    id: "food",
    aliases: [],
    label: { en: "Food", "zh-CN": "食物", "zh-Hant": "食物" },
    icon: "apple",
  },
  {
    id: "game-mechanics",
    aliases: ["gameplay", "vanilla-plus", "achievement"],
    label: { en: "Game mechanics", "zh-CN": "游戏机制", "zh-Hant": "遊戲機制" },
    icon: "cog",
  },
  {
    id: "library",
    aliases: ["api", "modapi", "nativeapi", "event", "export", "form", "pland:library"],
    label: { en: "Library", "zh-CN": "前置库", "zh-Hant": "前置庫" },
    icon: "bookQuill",
  },
  {
    id: "magic",
    aliases: [],
    label: { en: "Magic", "zh-CN": "魔法", "zh-Hant": "魔法" },
    icon: "potion",
  },
  {
    id: "management",
    aliases: ["backup", "ban", "whitelist", "login", "command", "land", "checkbag", "anticheat", "antixray"],
    label: { en: "Management", "zh-CN": "管理", "zh-Hant": "管理" },
    icon: "server",
  },
  {
    id: "minigame",
    aliases: [],
    label: { en: "Minigame", "zh-CN": "小游戏", "zh-Hant": "小遊戲" },
    icon: "target",
  },
  {
    id: "mobs",
    aliases: [],
    label: { en: "Mobs", "zh-CN": "生物", "zh-Hant": "生物" },
    icon: "spawnEgg",
  },
  {
    id: "optimization",
    aliases: ["performance", "cleaner"],
    label: { en: "Optimization", "zh-CN": "优化", "zh-Hant": "優化" },
    icon: "clock",
  },
  {
    id: "social",
    aliases: ["chat"],
    label: { en: "Social", "zh-CN": "社交", "zh-Hant": "社交" },
    icon: "chat",
  },
  {
    id: "storage",
    aliases: [],
    label: { en: "Storage", "zh-CN": "存储", "zh-Hant": "儲存" },
    icon: "chest",
  },
  {
    id: "technology",
    aliases: ["redstone", "piston", "automation"],
    label: { en: "Technology", "zh-CN": "科技", "zh-Hant": "科技" },
    icon: "torch",
  },
  {
    id: "transportation",
    aliases: ["teleport", "tp", "waystones"],
    label: { en: "Transportation", "zh-CN": "交通运输", "zh-Hant": "交通運輸" },
    icon: "minecart",
  },
  {
    id: "utility",
    aliases: ["tools", "essential", "inventory", "waila", "info-display", "tooltip", "recipe-viewer", "item-list", "visual", "hud", "sidebar", "shader", "replay", "recording", "bugfix", "fix", "protocol", "multiversion"],
    label: { en: "Utility", "zh-CN": "实用", "zh-Hant": "實用" },
    icon: "pickaxe",
  },
  {
    id: "worldgen",
    aliases: ["terrain", "biome"],
    label: { en: "World generation", "zh-CN": "世界生成", "zh-Hant": "世界生成" },
    icon: "grass",
  },
];

export const FEATURED_BY_ID: ReadonlyMap<string, FeaturedTag> = new Map(FEATURED_TAGS.map((f) => [f.id, f]));

/** Featured id and alias → the featured tag. */
const GROUP = new Map<string, FeaturedTag>();
for (const f of FEATURED_TAGS) for (const tag of [f.id, ...f.aliases]) GROUP.set(tag, f);

/**
 * Tags nearly every mod carries, or that say what the side and the platform
 * already do (loader, kind, side): never shown or offered. `lse`, `quickjs`
 * and `nodejs` stay, as LSE plugins rarely declare their dependency on LSE.
 */
const HIDDEN = new Set(["levilamina", "ll", "mod", "plugin", "native", "client", "server", "minecraft-bedrock"]);
const HIDDEN_PREFIXES = ["platform:", "type:"];

/** A tag as the listing knows it: lower case, without a `category:` prefix (`category:Utility` → `utility`). */
export function normalizeTag(tag: string): string {
  const lower = tag.trim().toLowerCase();
  return lower.startsWith("category:") ? lower.slice("category:".length) : lower;
}

/** A normalised tag the listing never shows; an empty one too. */
export const isHiddenTag = (tag: string): boolean =>
  !tag || HIDDEN.has(tag) || HIDDEN_PREFIXES.some((prefix) => tag.startsWith(prefix));

/** A mod's tags as the listing shows them: normalised, hidden ones dropped, each once, in the manifest's order. */
export function visibleTags(tags: readonly string[]): string[] {
  return [...new Set(tags.map(normalizeTag))].filter((tag) => !isHiddenTag(tag));
}

/** The featured tag a tag (normalised or not) is or is an alias of. */
export const featuredOf = (tag: string): FeaturedTag | undefined => GROUP.get(normalizeTag(tag));

/**
 * The value a tag filters by: its featured tag's id when it is in a featured
 * group (`money` → `economy`), else the normalised tag; `null` for a hidden one.
 */
export function tagKey(tag: string): string | null {
  const normalized = normalizeTag(tag);
  if (isHiddenTag(normalized)) return null;
  return GROUP.get(normalized)?.id ?? normalized;
}

/** The filter values a mod's tags give, each once, in the manifest's order. */
export function tagKeys(tags: readonly string[]): string[] {
  return [...new Set(tags.map(tagKey).filter((key): key is string => key !== null))];
}

/** The featured tags of a mod, in the table's order, each with the raw tags that put it there (`Teleport [tp]`). */
export function featuredTagsOf(tags: readonly string[]): { tag: FeaturedTag; raw: string[] }[] {
  const raw = new Map<FeaturedTag, string[]>();
  for (const tag of visibleTags(tags)) {
    const f = GROUP.get(tag);
    if (f) raw.set(f, [...(raw.get(f) ?? []), tag]);
  }
  return FEATURED_TAGS.filter((f) => raw.has(f)).map((f) => ({ tag: f, raw: raw.get(f)! }));
}

/** A mod's visible tags that are in no featured group, in the manifest's order. */
export const plainTagsOf = (tags: readonly string[]): string[] => visibleTags(tags).filter((tag) => !GROUP.has(tag));

// ------------------------------------------------------------------ licenses (A5)

export type LicenseFamilyId = "permissive" | "weak-copyleft" | "copyleft" | "other" | "none";

export interface LicenseFamily {
  id: LicenseFamilyId;
  label: PackageLabels;
}

/** In the order filters list them (`catalog.license.<id>` names them in the UI). */
export const LICENSE_FAMILIES: readonly LicenseFamily[] = [
  { id: "permissive", label: { en: "Permissive", "zh-CN": "宽松", "zh-Hant": "寬鬆" } },
  { id: "weak-copyleft", label: { en: "Weak copyleft", "zh-CN": "弱著佐权", "zh-Hant": "弱著佐權" } },
  { id: "copyleft", label: { en: "Copyleft", "zh-CN": "著佐权", "zh-Hant": "著佐權" } },
  { id: "other", label: { en: "Other", "zh-CN": "其他", "zh-Hant": "其他" } },
  { id: "none", label: { en: "No license", "zh-CN": "无许可证", "zh-Hant": "無授權條款" } },
];

export const isLicenseFamily = (value: string): value is LicenseFamilyId => LICENSE_FAMILIES.some((f) => f.id === value);

/** Licenses GitHub cannot tell (it reports NOASSERTION), by lower-case `owner/repo`. */
export const LICENSE_OVERRIDES: Readonly<Record<string, string>> = {
  "copper-lamp/bschat": "AGPL-3.0",
  "ieckseyr/hologramlib": "MIT",
};

const FAMILY_IDS: readonly [LicenseFamilyId, RegExp][] = [
  ["permissive", /^(?:MIT|APACHE-2\.0|BSD-.+|ISC|ZLIB|CC0-1\.0|UNLICENSE|0BSD)$/],
  ["weak-copyleft", /^(?:LGPL-.+|MPL-2\.0|EPL-2\.0)$/],
  ["copyleft", /^(?:A?GPL-.+)$/],
];

/** The family of an SPDX id (any case); `none` without one. */
export function licenseFamily(spdx: string | undefined): LicenseFamilyId {
  if (!spdx) return "none";
  const id = spdx.toUpperCase();
  return FAMILY_IDS.find(([, re]) => re.test(id))?.[0] ?? "other";
}

const repoKey = (id: string) => id.toLowerCase().split("/").slice(-2).join("/");

/** A mod's license as the listing shows it: the override for its repository, else the SPDX id GitHub reports. */
export function licenseOf(mod: { id: string; license?: string | undefined }): string | undefined {
  return LICENSE_OVERRIDES[repoKey(mod.id)] ?? (mod.license || undefined);
}

/**
 * License filter values as the site's `license=` reads them: a family in any
 * case becomes its id; an SPDX id takes the spelling some mod has, or goes
 * when none has it (kept as typed while the ids are not known yet).
 * Duplicates in any case go.
 */
export function licenseFilterValues(values: readonly string[], spdxIds?: readonly string[]): string[] {
  const out: string[] = [];
  for (const v of values) {
    const lower = v.toLowerCase();
    const value = isLicenseFamily(lower) ? lower : spdxIds ? spdxIds.find((id) => id.toLowerCase() === lower) : v;
    if (value !== undefined && !out.some((x) => x.toLowerCase() === value.toLowerCase())) out.push(value);
  }
  return out;
}

// ------------------------------------------------------------------ search (A3)

/**
 * The text a mod is found by: name ×3; repository path and owner ×2; its
 * featured tags' labels in every language and its visible tags ×2;
 * description ×1. Lower case.
 */
export function searchFields(entry: Pick<ModCatalogEntry, "id" | "name" | "owner" | "tags" | "description">): [string, number][] {
  const labels = featuredTagsOf(entry.tags).flatMap(({ tag }) => Object.values(tag.label));
  const repo = entry.id.split("/").slice(1).join(" ");
  const fields: [string, number][] = [
    [entry.name, 3],
    [`${repo} ${entry.owner}`, 2],
    [[...new Set([...labels, ...visibleTags(entry.tags)])].join(" "), 2],
    [entry.description, 1],
  ];
  return fields.map(([text, weight]) => [text.toLowerCase(), weight]);
}

const WORD = /[\p{L}\p{N}]/u;

/** How well `token` matches `text`: 3 a whole word, 2 the start of a word, 1 anywhere, 0 not at all. */
function matchQuality(text: string, token: string): number {
  let best = 0;
  for (let at = text.indexOf(token); at >= 0; at = text.indexOf(token, at + 1)) {
    const start = at === 0 || !WORD.test(text[at - 1]);
    const end = at + token.length >= text.length || !WORD.test(text[at + token.length]);
    best = Math.max(best, start ? (end ? 3 : 2) : 1);
    if (best === 3) break;
  }
  return best;
}

interface SearchDoc {
  id: string;
  fields: [string, number][];
}

let searchCache: { entries: readonly ModCatalogEntry[]; docs: SearchDoc[] } | null = null;

function docsFor(entries: readonly ModCatalogEntry[]): SearchDoc[] {
  if (searchCache?.entries !== entries) searchCache = { entries, docs: entries.map((e) => ({ id: e.id, fields: searchFields(e) })) };
  return searchCache.docs;
}

/**
 * Relevance scores of the mods matching `query` (higher is better), or
 * `null` for an empty query. Every word of the query has to match; each adds
 * the weight of the fields it matches times how well it matches, and an
 * exact name scores highest.
 */
export function searchCatalog(entries: readonly ModCatalogEntry[], query: string): Map<string, number> | null {
  const q = query.trim().toLowerCase();
  if (!q) return null;
  const tokens = [...new Set(q.split(/[\s,，、]+/u).filter(Boolean))];
  const scores = new Map<string, number>();
  for (const doc of docsFor(entries)) {
    let total = 0;
    let all = true;
    for (const token of tokens) {
      let score = 0;
      for (const [text, weight] of doc.fields) score += weight * matchQuality(text, token);
      if (!score) {
        all = false;
        break;
      }
      total += score;
    }
    if (!all) continue;
    if (doc.fields[0][0] === q) total += 100;
    scores.set(doc.id, total);
  }
  return scores;
}

// ------------------------------------------------------------------ filters and sorting (A3)

/** The sorts, exactly the site's: relevance is the search score with a search, else the index order. */
export const MOD_SORTS = ["relevance", "popularity", "updated", "newest"] as const;
export type ModSortKey = (typeof MOD_SORTS)[number];

export const isModSortKey = (value: string): value is ModSortKey => (MOD_SORTS as readonly string[]).includes(value);

/** Values a filter group includes, and values it excludes. */
export interface ModFacet {
  inc: string[];
  exc: string[];
}

export const EMPTY_FACET: ModFacet = { inc: [], exc: [] };

/**
 * What a mod is (the site's Category filter): a modpack when its latest
 * version is one, and then nothing else; otherwise any of a mod, an add-on
 * (behavior or resource packs) and a world.
 */
export type ModCategory = "mod" | "modpack" | "addon" | "world";

/** The categories, in the order the Category filter lists them. */
export const MOD_CATEGORIES: readonly ModCategory[] = ["mod", "modpack", "addon", "world"];

export const isModCategory = (value: string): value is ModCategory => (MOD_CATEGORIES as readonly string[]).includes(value);

/** The index's `kinds`: the known ones, each once, in {@link MOD_CATEGORIES}' order; without any, `modpack` or `mod`. */
function kindsOf(value: unknown, modpack: boolean): ModCategory[] {
  const kinds = Array.isArray(value) ? MOD_CATEGORIES.filter((c) => value.includes(c)) : [];
  if (kinds.includes("modpack")) return ["modpack"];
  return kinds.length ? kinds : [modpack ? "modpack" : "mod"];
}

/** A mod's categories: its kinds (a mod in each of them). */
export const categoriesOf = (entry: Pick<ModCatalogEntry, "kinds">): readonly ModCategory[] => entry.kinds;

/** Category filter values as the site's `category=` reads them: known ones in any case, each once, in {@link MOD_CATEGORIES}' order. */
export function categoryValues(values: readonly string[]): ModCategory[] {
  const lower = values.map((v) => v.trim().toLowerCase());
  return MOD_CATEGORIES.filter((c) => lower.includes(c));
}

export interface PackageQueryState {
  q: string;
  /** Categories: any of them (OR); none is every mod. */
  category: ModCategory[];
  /** Game versions: any of them (OR). */
  gv: string[];
  /** Sides: any of them (OR); the launcher forces its side instead. */
  side: ModSide[];
  /** Platforms (RIDs): any of them (OR); the launcher forces its platform instead. */
  platform: string[];
  /** Tag keys: every included one (AND), none of the excluded. */
  tags: ModFacet;
  /** License families and SPDX ids: any of them (OR). */
  license: string[];
  /** Bare ids the latest version depends on, any case: every one (AND). */
  dep: string[];
  /** Owners, any case (OR). */
  author: string[];
  sort: ModSortKey;
}

export const DEFAULT_QUERY_STATE: PackageQueryState = {
  q: "",
  category: [],
  gv: [],
  side: [],
  platform: [],
  tags: EMPTY_FACET,
  license: [],
  dep: [],
  author: [],
  sort: "relevance",
};

/**
 * Tag filter values as the site reads them: `-tag` excludes; a tag both
 * included and excluded is excluded; hidden tags are dropped and aliases
 * become their featured tag.
 */
export function tagFacet(values: readonly string[]): ModFacet {
  const inc: string[] = [];
  const exc: string[] = [];
  for (const raw of values) {
    const excluded = raw.startsWith("-");
    const key = tagKey(excluded ? raw.slice(1) : raw);
    if (!key) continue;
    const into = excluded ? exc : inc;
    if (!into.includes(key)) into.push(key);
  }
  return { inc: inc.filter((key) => !exc.includes(key)), exc };
}

const toggleIn = (list: readonly string[], id: string) => (list.includes(id) ? list.filter((x) => x !== id) : [...list, id]);

/** Includes a tag, or takes it off when it is included (the site's filter groups). An excluded tag becomes included. */
export const includeTag = (f: ModFacet, id: string): ModFacet => ({ inc: toggleIn(f.inc, id), exc: f.exc.filter((x) => x !== id) });

/** Excludes a tag, or takes it off when it is excluded. An included tag becomes excluded. */
export const excludeTag = (f: ModFacet, id: string): ModFacet => ({ inc: f.inc.filter((x) => x !== id), exc: toggleIn(f.exc, id) });

/** Toggles a value of an OR/AND list, compared in any case. */
export function toggleValue(values: readonly string[], value: string): string[] {
  const l = value.toLowerCase();
  return values.some((v) => v.toLowerCase() === l) ? values.filter((v) => v.toLowerCase() !== l) : [...values, value];
}

/** How many filters are on: search and sort do not count. */
export function filterCount(state: PackageQueryState): number {
  return (
    state.category.length +
    state.gv.length +
    state.side.length +
    state.platform.length +
    state.tags.inc.length +
    state.tags.exc.length +
    state.license.length +
    state.dep.length +
    state.author.length
  );
}

/** The state without any filter: search and sort stay. */
export function clearFilters(state: PackageQueryState): PackageQueryState {
  return { ...DEFAULT_QUERY_STATE, q: state.q, sort: state.sort };
}

interface Facts {
  tags: Set<string>;
  license: string | undefined;
  family: LicenseFamilyId;
  deps: Set<string>;
  platform: Set<string>;
  owner: string;
}

const factsCache = new WeakMap<ModCatalogEntry, Facts>();

function factsOf(e: ModCatalogEntry): Facts {
  let facts = factsCache.get(e);
  if (!facts) {
    const license = licenseOf(e);
    facts = {
      tags: new Set(tagKeys(e.tags)),
      license: license?.toLowerCase(),
      family: licenseFamily(license),
      deps: new Set(Object.keys(e.deps).map((d) => d.toLowerCase())),
      platform: new Set(e.platform.map((p) => p.toLowerCase())),
      owner: e.owner.toLowerCase(),
    };
    factsCache.set(e, facts);
  }
  return facts;
}

type Filters = Pick<PackageQueryState, "category" | "gv" | "side" | "platform" | "tags" | "license" | "dep" | "author">;

/** Whether a mod passes the filters (the search is applied apart, see {@link searchCatalog}). */
export function matchesFilters(e: ModCatalogEntry, f: Filters): boolean {
  const facts = factsOf(e);
  return (
    (!f.category.length || categoriesOf(e).some((c) => f.category.includes(c))) &&
    (!f.gv.length || f.gv.some((v) => e.gameVersions.includes(v))) &&
    (!f.side.length || f.side.some((s) => e.side.includes(s))) &&
    (!f.platform.length || f.platform.some((p) => facts.platform.has(p.toLowerCase()))) &&
    f.tags.inc.every((key) => facts.tags.has(key)) &&
    !f.tags.exc.some((key) => facts.tags.has(key)) &&
    (!f.license.length || f.license.some((v) => v === facts.family || v.toLowerCase() === facts.license)) &&
    f.dep.every((d) => facts.deps.has(d.toLowerCase())) &&
    (!f.author.length || f.author.some((a) => a.toLowerCase() === facts.owner))
  );
}

const time = (iso: string | undefined) => {
  const t = iso ? Date.parse(iso) : NaN;
  return Number.isNaN(t) ? 0 : t;
};

/**
 * The order of the results. Relevance is the search score or, without a
 * search, the index's order (the site's default order), which also breaks
 * search ties.
 */
export function compareEntries(sort: ModSortKey, scores: Map<string, number> | null) {
  const byName = (a: ModCatalogEntry, b: ModCatalogEntry) =>
    a.id.toLowerCase() < b.id.toLowerCase() ? -1 : a.id.toLowerCase() > b.id.toLowerCase() ? 1 : 0;
  return (a: ModCatalogEntry, b: ModCatalogEntry): number => {
    let d: number;
    if (sort === "relevance") d = (scores ? (scores.get(b.id) ?? 0) - (scores.get(a.id) ?? 0) : 0) || a.order - b.order;
    else if (sort === "popularity") d = a.percentile - b.percentile || time(b.updated) - time(a.updated);
    else if (sort === "updated") d = time(b.updated) - time(a.updated) || a.percentile - b.percentile;
    else d = time(b.created) - time(a.created) || a.percentile - b.percentile;
    return d || byName(a, b);
  };
}

/** A license family and the SPDX ids under it. */
export interface LicenseOption {
  family: LicenseFamilyId;
  /** By how many mods have them (none for `none`). */
  ids: string[];
}

export interface ModFacetOptions {
  /** Always every one, in {@link MOD_CATEGORIES}' order. */
  category: ModCategory[];
  /** Newest first. */
  gv: string[];
  side: ModSide[];
  platform: string[];
  /** Tag keys: the featured tags some mod has, in their table's order, then every other by how many mods carry it. */
  tags: string[];
  license: LicenseOption[];
  /** Bare ids as the index spells them, by how many mods depend on them. */
  dep: string[];
  /** Owners, by how many mods they have. */
  author: string[];
}

const byFrequency = (values: Iterable<string>) => {
  const n = new Map<string, number>();
  for (const v of values) n.set(v, (n.get(v) ?? 0) + 1);
  return [...n.keys()].sort((a, b) => n.get(b)! - n.get(a)! || a.localeCompare(b));
};

const optionsCache = new WeakMap<readonly ModCatalogEntry[], ModFacetOptions>();

/** The values every filter group offers, from the whole catalogue. */
export function facetOptions(entries: readonly ModCatalogEntry[]): ModFacetOptions {
  const cached = optionsCache.get(entries);
  if (cached) return cached;
  const gv = [...new Set(entries.flatMap((e) => e.gameVersions))].sort((a, b) => compareGameVersions(b, a));
  const platform = [...new Set(entries.flatMap((e) => e.platform))].sort(comparePlatforms);
  const tagCounts = byFrequency(entries.flatMap((e) => [...factsOf(e).tags]));
  const featured = FEATURED_TAGS.map((f) => f.id).filter((id) => tagCounts.includes(id));
  const licenses = entries.map((e) => licenseOf(e));
  const license = LICENSE_FAMILIES.map((f) => f.id)
    .filter((family) => licenses.some((l) => licenseFamily(l) === family))
    .map((family) => ({
      family,
      ids: byFrequency(licenses.filter((l): l is string => !!l && licenseFamily(l) === family)),
    }));
  const options: ModFacetOptions = {
    category: [...MOD_CATEGORIES],
    gv,
    side: MOD_SIDES.filter((id) => entries.some((e) => e.side.includes(id))),
    platform,
    tags: [...featured, ...tagCounts.filter((key) => !featured.includes(key))],
    license,
    dep: byFrequency(entries.flatMap((e) => Object.keys(e.deps))),
    author: byFrequency(entries.map((e) => e.owner)),
  };
  optionsCache.set(entries, options);
  return options;
}

export interface ModFacetCounts {
  category: Record<string, number>;
  gv: Record<string, number>;
  side: Record<string, number>;
  platform: Record<string, number>;
  tags: Record<string, number>;
  license: Record<string, number>;
  dep: Record<string, number>;
  author: Record<string, number>;
}

export interface PackageQueryResult<T extends ModCatalogEntry = ModCatalogEntry> {
  /** Every mod matching the query, in order. */
  matched: T[];
  /**
   * How many results each filter option would give: an OR group's option
   * (category, game version, side, platform, license, author) as if it were the
   * group's only value; an AND group's (tags, dependencies) as if added to
   * the group (an excluded tag as if included instead).
   */
  counts: ModFacetCounts;
}

const withExtra = (options: readonly string[], selected: readonly string[]) => [
  ...options,
  ...selected.filter((v) => !options.some((o) => o.toLowerCase() === v.toLowerCase())),
];

/**
 * Applies a state to the catalogue. `scores` are the search's
 * ({@link searchCatalog}), `null` without a query. `extra` is a further
 * filter that every result and count respects (the launcher's LeviLamina
 * version).
 */
export function runQuery<T extends ModCatalogEntry>(
  entries: readonly T[],
  state: PackageQueryState,
  scores: Map<string, number> | null,
  extra?: (entry: T) => boolean,
): PackageQueryResult<T> {
  const searched = scores ? entries.filter((e) => scores.has(e.id)) : entries;
  const base = extra ? searched.filter(extra) : searched;
  const filters: Filters = {
    category: state.category,
    gv: state.gv,
    side: state.side,
    platform: state.platform,
    tags: state.tags,
    license: state.license,
    dep: state.dep,
    author: state.author,
  };
  const matched = base.filter((e) => matchesFilters(e, filters)).sort(compareEntries(state.sort, scores));

  const count = (patch: Partial<Filters>) => {
    const f = { ...filters, ...patch };
    return base.reduce((n, e) => n + (matchesFilters(e, f) ? 1 : 0), 0);
  };
  const has = (values: readonly string[], v: string) => values.some((x) => x.toLowerCase() === v.toLowerCase());
  const options = facetOptions(entries);
  const counts: ModFacetCounts = { category: {}, gv: {}, side: {}, platform: {}, tags: {}, license: {}, dep: {}, author: {} };
  for (const c of MOD_CATEGORIES) counts.category[c] = count({ category: [c] });
  for (const v of withExtra(options.gv, state.gv)) counts.gv[v] = count({ gv: [v] });
  for (const s of MOD_SIDES) counts.side[s] = count({ side: [s] });
  for (const p of withExtra(options.platform, state.platform)) counts.platform[p] = count({ platform: [p] });
  for (const key of withExtra(options.tags, [...state.tags.inc, ...state.tags.exc])) {
    const inc = state.tags.inc.includes(key) ? state.tags.inc : [...state.tags.inc, key];
    counts.tags[key] = count({ tags: { inc, exc: state.tags.exc.filter((x) => x !== key) } });
  }
  const licenseValues = [...LICENSE_FAMILIES.map((f) => f.id), ...options.license.flatMap((o) => o.ids)];
  for (const v of withExtra(licenseValues, state.license)) counts.license[v] = count({ license: [v] });
  for (const d of withExtra(options.dep, state.dep)) {
    counts.dep[d] = count({ dep: has(state.dep, d) ? state.dep : [...state.dep, d] });
  }
  for (const a of withExtra(options.author, state.author)) counts.author[a] = count({ author: [a] });
  return { matched, counts };
}
