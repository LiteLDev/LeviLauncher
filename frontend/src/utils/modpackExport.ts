// Pure helpers of the "Share as modpack" export (LiteLDev/LeviLauncher#311).

export type ModpackItemKind =
  | "dependency"
  | "config"
  | "world"
  | "behaviorPack"
  | "resourcePack"
  | "skinPack"
  | "mod"
  | "addon"
  | "localPackage";

export type ModpackItem = {
  id: string;
  kind: ModpackItemKind;
  name: string;
  detail?: string;
  size: number;
  files?: string[];
  required: boolean;
  owner?: string;
};

/** The order the preview groups items in. */
export const MODPACK_GROUP_ORDER: ModpackItemKind[] = [
  "dependency",
  "config",
  "mod",
  "localPackage",
  "world",
  "addon",
  "behaviorPack",
  "resourcePack",
  "skinPack",
];

export type ModpackGroup = { kind: ModpackItemKind; items: ModpackItem[] };

/** Groups the items of a plan by kind, in MODPACK_GROUP_ORDER. */
export const groupModpackItems = (items: ModpackItem[]): ModpackGroup[] =>
  MODPACK_GROUP_ORDER.map((kind) => ({
    kind,
    items: items.filter((item) => item.kind === kind),
  })).filter((group) => group.items.length > 0);

/**
 * Whether an item is exported: a required one always; configuration only
 * with the dependency whose mod it configures.
 */
export const isModpackItemIncluded = (
  item: ModpackItem,
  excluded: ReadonlySet<string>,
): boolean => {
  if (item.required) return true;
  if (excluded.has(item.id)) return false;
  return !item.owner || !excluded.has(item.owner);
};

/** The bytes the export puts into the archive. */
export const modpackExportSize = (
  items: ModpackItem[],
  excluded: ReadonlySet<string>,
): number =>
  items.reduce(
    (total, item) =>
      isModpackItemIncluded(item, excluded) ? total + (item.size || 0) : total,
    0,
  );

/** A package id path segment made from a name: lowercase, dashes. */
export const modpackSlug = (name: string): string => {
  const slug = String(name || "")
    .normalize("NFKD")
    .replace(/[̀-ͯ]/g, "")
    .toLowerCase()
    .replace(/[^a-z0-9._~-]+/g, "-")
    .replace(/^[-._~]+|[-._~]+$/g, "")
    .replace(/-{2,}/g, "-");
  return slug || "modpack";
};

/** The default package id of an export of the instance. */
export const defaultModpackId = (instanceName: string): string =>
  `modpack.local/${modpackSlug(instanceName)}`;

/** A file name for the modpack, `<name>-<version>.mcmodpack`: .mcmodpack is the extension of modpacks. */
export const modpackFileName = (name: string, version = ""): string => {
  const clean = (s: string) =>
    String(s || "")
      .replace(/[<>:"/\\|?*\u0000-\u001f]/g, "_")
      .trim()
      .replace(/[. ]+$/g, "");
  const v = clean(version);
  return `${clean(name) || "modpack"}${v ? `-${v}` : ""}.mcmodpack`;
};

const MODULE_ELEMENT = /^[a-z0-9._~-]+$/i;

/**
 * Whether the id is a Go module path as lip.toml(5) requires: slash-separated
 * elements, the first with a dot and lowercase.
 */
export const isValidModpackId = (id: string): boolean => {
  const parts = String(id || "").trim().split("/");
  if (parts.length < 2 && !parts[0]?.includes(".")) return false;
  if (!parts.every((p) => p && MODULE_ELEMENT.test(p) && !/^\.|\.$/.test(p))) {
    return false;
  }
  const first = parts[0];
  return first.includes(".") && first === first.toLowerCase();
};

const SEMVER =
  /^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(?:-((?:0|[1-9]\d*|\d*[a-zA-Z-][0-9a-zA-Z-]*)(?:\.(?:0|[1-9]\d*|\d*[a-zA-Z-][0-9a-zA-Z-]*))*))?(?:\+([0-9a-zA-Z-]+(?:\.[0-9a-zA-Z-]+)*))?$/;

/** Whether the version is a strict SemVer 2.0.0 version without a "v". */
export const isValidModpackVersion = (version: string): boolean =>
  SEMVER.test(String(version || "").trim());
