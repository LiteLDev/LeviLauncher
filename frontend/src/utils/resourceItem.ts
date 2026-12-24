// resourceItem is the common ground of the resource markets (the mod
// catalogue, CurseForge) and the resource management pages: one way to
// describe a resource whatever lists it, so both show it alike. A resource
// the package manager tracks is described as its market describes it; only
// what was imported by hand falls back to what its own files say.

/** Where a resource is described from. */
export type ResourceSource =
  // The mod catalogue (levimc.org) describes it.
  | "catalog"
  // CurseForge describes it.
  | "curseforge"
  // A package no market has: its package file describes it.
  | "lip-local"
  // Not a package's: its own files describe it.
  | "unmanaged";

/** What a resource is. */
export type ResourceKind = "mod" | "behavior" | "resource" | "skin" | "world" | "mixed";

/** A kind of Bedrock content a package installs. */
export type ResourceContentKind = "behavior" | "resource" | "skin" | "world";

/** How a resource market describes a package (GetResourceMetas). */
export type ResourceMeta = {
  id: string;
  source: "catalog" | "curseforge";
  name: string;
  summary: string;
  author: string;
  authorUrl: string;
  logo: string;
  tags: string[];
  stars: number;
  downloads: number;
  /** The catalogue's popularity value (0 for CurseForge). */
  heat: number;
  updated: string;
  created: string;
  license: string;
  projectUrl: string;
  sourceUrl: string;
  issuesUrl: string;
  websiteUrl: string;
};

/** An installed package of an instance, as the package manager records it. */
export type ResourcePackage = {
  identifier: string;
  name: string;
  version: string;
  explicit: boolean;
  folders: string[];
  content: { kind: ResourceContentKind; path: string }[];
  logo: string;
  description: string;
  tags: string[];
};

/** Where the details of a resource are shown. */
export type ResourceDetail =
  | { type: "catalog"; id: string }
  | { type: "curseforge"; id: string }
  | { type: "package"; id: string }
  | { type: "local"; kind: ResourceKind; path: string };

/** How a resource's tags are shown: as the catalogue's or as plain names. */
export type ResourceTagStyle = "catalog" | "plain";

/** A resource as every list and detail page shows it. */
export type ResourceItem = {
  key: string;
  source: ResourceSource;
  kind: ResourceKind;
  /** Images to try in turn; the kind's icon when none loads. */
  icons: string[];
  title: string;
  /** The resource's own name when the market's is the title. */
  subtitle?: string;
  author?: { name: string; url?: string };
  summary: string;
  tags: string[];
  tagStyle: ResourceTagStyle;
  /** How many times it was downloaded, when the market counts it. */
  downloads?: number;
  /** The catalogue's popularity value, when it has one. */
  heat?: number;
  updated?: string;
  created?: string;
  license?: string;
  links: { project?: string; source?: string; issues?: string; website?: string };
  detail?: ResourceDetail;
  /** The package that installed it, when one did. */
  packageId?: string;
  /** How many resources the package installed (mod folders, packs, worlds). */
  packageSize?: number;
};

const str = (value: unknown) => (typeof value === "string" ? value.trim() : "");
const num = (value: unknown) => (typeof value === "number" && Number.isFinite(value) ? value : 0);
const strings = (value: unknown) =>
  Array.isArray(value) ? value.map(str).filter((s) => s.length > 0) : [];

/** The CurseForge project of a curseforge.com/<id> package id, or null. */
export const curseForgeProjectOf = (identifier: string): string | null => {
  const m = /^curseforge\.com\/([1-9][0-9]*)(?:#.*)?$/i.exec(str(identifier));
  return m ? m[1] : null;
};

/**
 * metaKey matches a package id with the id a market describes it by,
 * whatever its case and variant: "github.com/A/B#client" is "github.com/a/b".
 */
export const metaKey = (identifier: string): string =>
  str(identifier).split("#")[0].replace(/\/+$/, "").toLowerCase();

/** parseResourceMetas reads GetResourceMetas. */
export const parseResourceMetas = (raw: unknown): ResourceMeta[] => {
  if (!Array.isArray(raw)) return [];
  const out: ResourceMeta[] = [];
  for (const m of raw as any[]) {
    const id = str(m?.id);
    const source = str(m?.source);
    if (!id || (source !== "catalog" && source !== "curseforge")) continue;
    out.push({
      id,
      source,
      name: str(m.name),
      summary: str(m.summary),
      author: str(m.author),
      authorUrl: str(m.authorUrl),
      logo: str(m.logo),
      tags: strings(m.tags),
      stars: num(m.stars),
      downloads: num(m.downloads),
      heat: num(m.heat),
      updated: str(m.updated),
      created: str(m.created),
      license: str(m.license),
      projectUrl: str(m.projectUrl),
      sourceUrl: str(m.sourceUrl),
      issuesUrl: str(m.issuesUrl),
      websiteUrl: str(m.websiteUrl),
    });
  }
  return out;
};

/** The owner of a "github.com/<owner>/<repo>" id, or "". */
const githubOwnerOf = (identifier: string) => {
  const m = /^github\.com\/([^/#]+)\/[^/#]+/i.exec(str(identifier));
  return m ? m[1] : "";
};

/** The https URL of an "<host>/<path>" package id, or "". */
const projectUrlOf = (identifier: string) => {
  const id = str(identifier).split("#")[0];
  return /^[a-z0-9.-]+\.[a-z]{2,}\/[^\s]+$/i.test(id) && !curseForgeProjectOf(id) ? `https://${id}` : "";
};

/** The kind of the resources a package installed ("mixed" for several). */
export const packageKindOf = (pkg: Pick<ResourcePackage, "folders" | "content">): ResourceKind => {
  const kinds = new Set<ResourceKind>();
  if (pkg.folders.length > 0) kinds.add("mod");
  for (const c of pkg.content) kinds.add(c.kind);
  if (kinds.size === 1) return [...kinds][0];
  return kinds.size === 0 ? "mod" : "mixed";
};

/** The details of a package: its market's page, or its own. */
export const packageDetailOf = (identifier: string, meta?: ResourceMeta): ResourceDetail => {
  const project = curseForgeProjectOf(identifier);
  if (project) return { type: "curseforge", id: project };
  if (meta?.source === "catalog") return { type: "catalog", id: str(identifier) };
  return { type: "package", id: str(identifier) };
};

const uniq = (values: (string | undefined)[]) => [
  ...new Set(values.map((v) => str(v)).filter((v) => v.length > 0)),
];

/** The fields a market (or else the package file) gives a package's resources. */
const describedBy = (pkg: ResourcePackage, meta?: ResourceMeta) => {
  if (meta) {
    return {
      source: meta.source as ResourceSource,
      title: meta.name || pkg.name || pkg.identifier,
      icons: uniq([meta.logo, pkg.logo]),
      author: meta.author ? { name: meta.author, url: meta.authorUrl || undefined } : undefined,
      summary: meta.summary || pkg.description,
      tags: meta.tags.length > 0 ? meta.tags : pkg.tags,
      tagStyle: (meta.source === "catalog" ? "catalog" : "plain") as ResourceTagStyle,
      downloads: meta.downloads || undefined,
      heat: meta.source === "catalog" ? meta.heat || undefined : undefined,
      updated: meta.updated || undefined,
      created: meta.created || undefined,
      license: meta.license || undefined,
      links: {
        project: meta.projectUrl || undefined,
        source: meta.sourceUrl || undefined,
        issues: meta.issuesUrl || undefined,
        website: meta.websiteUrl || undefined,
      },
    };
  }
  const owner = githubOwnerOf(pkg.identifier);
  const project = projectUrlOf(pkg.identifier);
  return {
    source: "lip-local" as ResourceSource,
    title: pkg.name || pkg.identifier,
    icons: uniq([pkg.logo]),
    author: owner ? { name: owner, url: `https://github.com/${owner}` } : undefined,
    summary: pkg.description,
    tags: pkg.tags,
    tagStyle: "plain" as ResourceTagStyle,
    downloads: undefined,
    heat: undefined,
    updated: undefined,
    created: undefined,
    license: undefined,
    links: { project: project || undefined, source: project || undefined },
  };
};

const packageSizeOf = (pkg: ResourcePackage) => pkg.folders.length + pkg.content.length;

/** A package of an instance, described by its market when one has it. */
export const resourceFromPackage = (pkg: ResourcePackage, meta?: ResourceMeta): ResourceItem => {
  const d = describedBy(pkg, meta);
  return {
    key: `package:${pkg.identifier}`,
    ...d,
    kind: packageKindOf(pkg),
    detail: packageDetailOf(pkg.identifier, meta),
    packageId: pkg.identifier,
    packageSize: packageSizeOf(pkg),
  };
};

/** What a pack's or world's own files say of it. */
export type LocalContent = {
  kind: ResourceContentKind;
  path: string;
  name: string;
  description?: string;
  /** Its icon (a data URL or an image URL); "" for none. */
  icon?: string;
};

/**
 * A pack or world: described by the market of the package that installed
 * it (else by the package file), its own name kept as the subtitle; by its
 * own files when no package installed it.
 */
export const resourceFromContent = (
  content: LocalContent,
  pkg?: ResourcePackage,
  meta?: ResourceMeta,
): ResourceItem => {
  const own = str(content.name);
  if (pkg) {
    const d = describedBy(pkg, meta);
    return {
      key: `${content.kind}:${content.path}`,
      ...d,
      icons: uniq([...d.icons, content.icon]),
      subtitle: own && own !== d.title ? own : undefined,
      summary: d.summary || str(content.description),
      kind: content.kind,
      detail: packageDetailOf(pkg.identifier, meta),
      packageId: pkg.identifier,
      packageSize: packageSizeOf(pkg),
    };
  }
  return {
    key: `${content.kind}:${content.path}`,
    source: "unmanaged",
    kind: content.kind,
    icons: uniq([content.icon]),
    title: own || content.path.split(/[\\/]/).filter(Boolean).pop() || content.path,
    summary: str(content.description),
    tags: [],
    tagStyle: "plain",
    links: {},
    detail: { type: "local", kind: content.kind, path: content.path },
  };
};

/** What a mod's own manifest says of it. */
export type LocalMod = {
  folder: string;
  name: string;
  author?: string;
  version?: string;
  entry?: string;
  type?: string;
};

/**
 * A mod: described by the market of the package that installed it (else by
 * the package file), its own name kept as the subtitle; by its own manifest
 * when no package installed it. A mod no package installed may still be one
 * the catalogue has under its name (catalogMeta).
 */
export const resourceFromMod = (
  mod: LocalMod,
  pkg?: ResourcePackage,
  meta?: ResourceMeta,
  catalogMeta?: ResourceMeta,
): ResourceItem => {
  const own = str(mod.name) || mod.folder;
  if (pkg) {
    const d = describedBy(pkg, meta);
    return {
      key: `mod:${mod.folder}`,
      ...d,
      subtitle: own !== d.title ? own : undefined,
      summary: d.summary || str(mod.entry) || str(mod.type),
      author: d.author || (mod.author ? { name: str(mod.author) } : undefined),
      kind: "mod",
      detail: packageDetailOf(pkg.identifier, meta),
      packageId: pkg.identifier,
      packageSize: packageSizeOf(pkg),
    };
  }
  return {
    key: `mod:${mod.folder}`,
    source: "unmanaged",
    kind: "mod",
    icons: uniq([catalogMeta?.logo]),
    title: own,
    author: mod.author ? { name: str(mod.author) } : undefined,
    summary: str(mod.entry) || str(mod.type),
    tags: [],
    tagStyle: "plain",
    links: {},
    detail: { type: "local", kind: "mod", path: mod.folder },
  };
};

/**
 * indexMetas maps the descriptions of GetResourceMetas by metaKey, for
 * looking them up by any form of a package id.
 */
export const indexMetas = (metas: ResourceMeta[]): Map<string, ResourceMeta> => {
  const map = new Map<string, ResourceMeta>();
  for (const m of metas) map.set(metaKey(m.id), m);
  return map;
};

/** The script of a Chinese language tag ("zh-cn", "zh-hant-tw"...): "hant" or "hans"; "" for another language. */
const chineseScript = (tag: string): string => {
  const parts = tag.split("-");
  if (parts[0] !== "zh") return "";
  if (parts.includes("hans")) return "hans";
  return parts.some((p) => ["hant", "tw", "hk", "mo"].includes(p)) ? "hant" : "hans";
};

/**
 * pickReadme is the README of a catalogue mod to show in language (an
 * i18n code such as "zh_CN"): the one in that language; for Chinese, else
 * the one in the same script (zh-Hans for zh_CN, zh-Hant for zh_HK), else
 * any Chinese one; else one in its language family, else the default one
 * (no language), else the first; "" for none.
 */
export const pickReadme = (
  readmes: readonly { lang: string | null; text: string }[] | null | undefined,
  language: string,
): string => {
  const list = (readmes || []).filter((r) => str(r?.text));
  if (list.length === 0) return "";
  const norm = (v: string | null) => str(v).replace(/_/g, "-").toLowerCase();
  const want = norm(language);
  const family = want.split("-")[0];
  const script = chineseScript(want);
  const pick =
    list.find((r) => norm(r.lang) === want) ||
    (script && list.find((r) => chineseScript(norm(r.lang)) === script)) ||
    list.find((r) => norm(r.lang).split("-")[0] === family && family) ||
    list.find((r) => !norm(r.lang)) ||
    list[0];
  return pick.text;
};

// Both paths come from the backend. Preserve POSIX spelling (including
// literal backslashes); Windows drive and UNC paths accept either separator.
export function contentPathKey(path: string): string {
  const value = String(path || "");
  if (/^(?:[a-z]:[\\/]|[\\/]{2})/i.test(value)) {
    return value.replace(/\\/g, "/").replace(/\/+$/, "").toLowerCase();
  }
  return value.replace(/\/+$/, "");
}
