import React, {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
} from "react";
import { GetInstalledPackageStates } from "bindings/github.com/liteldev/LeviLauncher/internal/app/minecraft";
import { routeTo } from "@/constants/routes";

// ResourceContentKind is a kind of Bedrock content a package installs.
export type ResourceContentKind = "behavior" | "resource" | "skin" | "world";

// InstalledPackageInfo is an installed package of an instance, with the
// content it installed.
export type InstalledPackageInfo = {
  identifier: string;
  name: string;
  version: string;
  explicit: boolean;
  // folders are its mod folders (under the instance's mods folder).
  folders: string[];
  // content are its packs and worlds (absolute folders).
  content: { kind: ResourceContentKind; path: string }[];
};

type ResourcePackagesValue = {
  packages: InstalledPackageInfo[];
  loading: boolean;
  refresh: () => Promise<void>;
  // packageForPath is the package a pack or world folder (or a folder in
  // it) belongs to.
  packageForPath: (path: string) => InstalledPackageInfo | undefined;
};

const ResourcePackagesContext = createContext<ResourcePackagesValue>({
  packages: [],
  loading: false,
  refresh: async () => {},
  packageForPath: () => undefined,
});

// normalizePath compares folders whatever their separators and case (the
// game's folders are on Windows).
const normalizePath = (path: string) =>
  String(path || "")
    .trim()
    .replace(/\\/g, "/")
    .replace(/\/+$/, "")
    .toLowerCase();

const KINDS = new Set<ResourceContentKind>([
  "behavior",
  "resource",
  "skin",
  "world",
]);

// parseInstalledPackages reads GetInstalledPackageStates.
export const parseInstalledPackages = (raw: unknown): InstalledPackageInfo[] => {
  if (!Array.isArray(raw)) return [];
  const out: InstalledPackageInfo[] = [];
  for (const entry of raw as any[]) {
    const state = entry?.state;
    const identifier = String(state?.identifier || entry?.identifierKey || "").trim();
    if (!identifier || !state?.installed) continue;
    const content = (Array.isArray(state?.content) ? state.content : [])
      .map((c: any) => ({ kind: String(c?.kind || "") as ResourceContentKind, path: String(c?.path || "") }))
      .filter((c: { kind: ResourceContentKind; path: string }) => KINDS.has(c.kind) && c.path);
    out.push({
      identifier,
      name: String(state?.name || "").trim(),
      version: String(state?.installedVersion || "").trim(),
      explicit: Boolean(state?.explicitInstalled),
      folders: Array.isArray(state?.folders) ? state.folders.map(String) : [],
      content,
    });
  }
  return out;
};

// packageDisplayName is the name to show for a package.
export const packageDisplayName = (pkg: InstalledPackageInfo) =>
  pkg.name || pkg.identifier;

// curseForgeProjectOf is the project id of a curseforge.com/<id> package.
export const curseForgeProjectOf = (identifier: string): string | null => {
  const m = /^curseforge\.com\/([1-9][0-9]*)$/i.exec(String(identifier || "").trim());
  return m ? m[1] : null;
};

// packageVersionLabel is the version to show: the CurseForge file of a
// CurseForge package ("file 1234567"), else the version.
export const packageVersionLabel = (
  pkg: InstalledPackageInfo,
  fileLabel: (fileId: string) => string,
) => {
  if (curseForgeProjectOf(pkg.identifier)) {
    const m = /^([0-9]+)\.0\.0/.exec(pkg.version);
    if (m) return fileLabel(m[1]);
  }
  return pkg.version;
};

// packageRoute is the page of a package: its CurseForge project, or its
// page in the mod catalogue.
export const packageRoute = (identifier: string) => {
  const project = curseForgeProjectOf(identifier);
  return project ? routeTo.curseForgeMod(project) : routeTo.modPackage(identifier);
};

export const ResourcePackagesProvider: React.FC<{
  instanceName: string;
  children: React.ReactNode;
}> = ({ instanceName, children }) => {
  const [packages, setPackages] = useState<InstalledPackageInfo[]>([]);
  const [loading, setLoading] = useState(false);

  const refresh = useCallback(async () => {
    const name = String(instanceName || "").trim();
    if (!name) {
      setPackages([]);
      return;
    }
    setLoading(true);
    try {
      setPackages(parseInstalledPackages(await GetInstalledPackageStates(name)));
    } catch (e) {
      console.warn("Failed to read the installed packages", e);
      setPackages([]);
    } finally {
      setLoading(false);
    }
  }, [instanceName]);

  useEffect(() => {
    void refresh();
  }, [refresh]);

  const index = useMemo(() => {
    const dirs: { dir: string; pkg: InstalledPackageInfo }[] = [];
    for (const pkg of packages) {
      for (const c of pkg.content) dirs.push({ dir: normalizePath(c.path), pkg });
    }
    // Longest folders first, so a nested folder matches its own package.
    dirs.sort((a, b) => b.dir.length - a.dir.length);
    return dirs;
  }, [packages]);

  const packageForPath = useCallback(
    (path: string) => {
      const p = normalizePath(path);
      if (!p) return undefined;
      return index.find(({ dir }) => p === dir || p.startsWith(`${dir}/`))?.pkg;
    },
    [index],
  );

  const value = useMemo(
    () => ({ packages, loading, refresh, packageForPath }),
    [packages, loading, refresh, packageForPath],
  );
  return (
    <ResourcePackagesContext.Provider value={value}>
      {children}
    </ResourcePackagesContext.Provider>
  );
};

export const useResourcePackages = () => useContext(ResourcePackagesContext);
