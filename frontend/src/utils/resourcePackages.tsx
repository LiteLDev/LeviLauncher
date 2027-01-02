import React, {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import {
  GetInstalledPackageStates,
  GetResourceMetas,
} from "bindings/github.com/liteldev/LeviLauncher/internal/app/minecraft";
import { routeTo } from "@/constants/routes";
import { useCurrentVersion } from "@/utils/CurrentVersionContext";
import {
  type ResourceContentKind,
  type ResourceItem,
  type ResourceMeta,
  type ResourcePackage,
  curseForgeProjectOf,
  indexMetas,
  contentPathKey,
  metaKey,
  parseResourceMetas,
  resourceFromMod,
  resourceFromPackage,
} from "@/utils/resourceItem";
import type { PackageGroupItem } from "@/utils/modIntelligenceResolver";
import type { ModInfo } from "bindings/github.com/liteldev/LeviLauncher/internal/types/models";

export type { ResourceContentKind } from "@/utils/resourceItem";
export { curseForgeProjectOf } from "@/utils/resourceItem";

// InstalledPackageInfo is an installed package of an instance, with the
// content it installed and what its package file says of it.
export type InstalledPackageInfo = ResourcePackage;

type ResourcePackagesValue = {
  instanceName: string;
  packages: InstalledPackageInfo[];
  loading: boolean;
  // refresh reads the installed packages again; with markets, it also
  // fetches their market descriptions again instead of using the cache.
  refresh: (options?: { markets?: boolean }) => Promise<void>;
  // metaFor is how a market describes a package, when one does.
  metaFor: (identifier: string) => ResourceMeta | undefined;
  // packageFor is the installed package with an id (any variant).
  packageFor: (identifier: string) => InstalledPackageInfo | undefined;
  // packageForPath is the package a pack or world folder (or a folder in
  // it) belongs to.
  packageForPath: (path: string) => InstalledPackageInfo | undefined;
};

const ResourcePackagesContext = createContext<ResourcePackagesValue>({
  instanceName: "",
  packages: [],
  loading: false,
  refresh: async () => {},
  metaFor: () => undefined,
  packageFor: () => undefined,
  packageForPath: () => undefined,
});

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
      logo: String(state?.logo || "").trim(),
      description: String(state?.description || "").trim(),
      tags: Array.isArray(state?.tags) ? state.tags.map(String).filter(Boolean) : [],
    });
  }
  return out;
};

// packageDisplayName is the name to show for a package.
export const packageDisplayName = (pkg: InstalledPackageInfo) =>
  pkg.name || pkg.identifier;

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
  const [metas, setMetas] = useState<ResourceMeta[]>([]);
  const [loading, setLoading] = useState(false);
  // seq drops the results of a load a later one replaced.
  const seq = useRef(0);
  const activeInstance = useRef(instanceName);
  // metaRequest is the last request for descriptions, by the instance and
  // package ids it asked for: reading the same packages again shares it.
  const metaRequest = useRef<{ key: string; promise: Promise<ResourceMeta[]> } | null>(null);

  const refresh = useCallback(
    async (options?: { markets?: boolean }) => {
      const name = String(instanceName || "").trim();
      if (instanceName !== activeInstance.current) return;
      const mine = ++seq.current;
      if (!name) {
        setPackages([]);
        setMetas([]);
        return;
      }
      setLoading(true);
      let next: InstalledPackageInfo[] = [];
      try {
        next = parseInstalledPackages(await GetInstalledPackageStates(name));
      } catch (e) {
        console.warn("Failed to read the installed packages", e);
      }
      if (mine !== seq.current) return;
      setPackages(next);
      setLoading(false);
      const ids = next.map((p) => p.identifier);
      const key = `${name}\n${ids.join("\n")}`;
      if (ids.length === 0) {
        metaRequest.current = null;
        setMetas([]);
        return;
      }
      let request = metaRequest.current;
      if (options?.markets || request?.key !== key) {
        request = {
          key,
          promise: GetResourceMetas(ids, Boolean(options?.markets)).then(parseResourceMetas),
        };
        metaRequest.current = request;
      }
      try {
        const result = await request.promise;
        if (metaRequest.current === request) setMetas(result);
      } catch (e) {
        if (metaRequest.current === request) metaRequest.current = null;
        console.warn("Failed to read the market descriptions of the packages", e);
      }
    },
    [instanceName],
  );

  useLayoutEffect(() => {
    activeInstance.current = instanceName;
    setLoading(false);
    setPackages([]);
    setMetas([]);
    metaRequest.current = null;
    void refresh();
  }, [instanceName, refresh]);

  const metaIndex = useMemo(() => indexMetas(metas), [metas]);
  const metaFor = useCallback(
    (identifier: string) => metaIndex.get(metaKey(identifier)),
    [metaIndex],
  );
  const packageIndex = useMemo(() => {
    const map = new Map<string, InstalledPackageInfo>();
    for (const p of packages) map.set(metaKey(p.identifier), p);
    return map;
  }, [packages]);
  const packageFor = useCallback(
    (identifier: string) => packageIndex.get(metaKey(identifier)),
    [packageIndex],
  );

  const index = useMemo(() => {
    const dirs: { dir: string; pkg: InstalledPackageInfo }[] = [];
    for (const pkg of packages) {
      for (const c of pkg.content) dirs.push({ dir: contentPathKey(c.path), pkg });
    }
    // Longest folders first, so a nested folder matches its own package.
    dirs.sort((a, b) => b.dir.length - a.dir.length);
    return dirs;
  }, [packages]);

  const packageForPath = useCallback(
    (path: string) => {
      const p = contentPathKey(path);
      if (!p) return undefined;
      return index.find(({ dir }) => p === dir || p.startsWith(`${dir}/`))?.pkg;
    },
    [index],
  );

  const value = useMemo(
    () => ({
      instanceName: String(instanceName || "").trim(),
      packages,
      loading,
      refresh,
      metaFor,
      packageFor,
      packageForPath,
    }),
    [instanceName, packages, loading, refresh, metaFor, packageFor, packageForPath],
  );
  return (
    <ResourcePackagesContext.Provider value={value}>
      {children}
    </ResourcePackagesContext.Provider>
  );
};

export const useResourcePackages = () => useContext(ResourcePackagesContext);

// CurrentResourcePackagesProvider gives the packages of the current
// instance to every page.
export const CurrentResourcePackagesProvider: React.FC<{ children: React.ReactNode }> = ({
  children,
}) => {
  const { currentVersionName } = useCurrentVersion();
  return (
    <ResourcePackagesProvider instanceName={currentVersionName}>{children}</ResourcePackagesProvider>
  );
};

// useFreshResourcePackages is useResourcePackages for a page that shows
// them: it reads them again when the page opens (another page may have
// installed or removed packages since).
export const useFreshResourcePackages = () => {
  const value = useResourcePackages();
  const { refresh } = value;
  useEffect(() => {
    void refresh();
  }, [refresh]);
  return value;
};

// useModResource describes a mod of the current instance the way the mods
// page does: as the market of the package that installed it, else as its
// manifest. Every place that lists mods names them the same way.
export const useModResource = () => {
  const { packages, metaFor } = useResourcePackages();
  const packageByFolder = useMemo(() => {
    const map = new Map<string, InstalledPackageInfo>();
    for (const pkg of packages) {
      for (const folder of pkg.folders) map.set(folder.toLowerCase(), pkg);
    }
    return map;
  }, [packages]);
  return useCallback(
    (mod: ModInfo, folder: string): ResourceItem => {
      const pkg = packageByFolder.get(String(folder || "").toLowerCase());
      return resourceFromMod(
        {
          folder,
          name: mod.name,
          author: mod.author,
          version: mod.version,
          entry: mod.entry,
          type: mod.type,
        },
        pkg,
        pkg ? metaFor(pkg.identifier) : undefined,
      );
    },
    [packageByFolder, metaFor],
  );
};

export const usePackageGroupResource = () => {
  const { packageFor, metaFor } = useResourcePackages();
  return (group: PackageGroupItem) =>
    resourceFromPackage(
      packageFor(group.identifier) ?? {
        identifier: group.identifier,
        name: group.packageName,
        version: group.installedVersion,
        explicit: group.explicitInstalled,
        folders: group.folders,
        content: [],
        logo: "",
        description: "",
        tags: [],
      },
      metaFor(group.identifier),
    );
};
