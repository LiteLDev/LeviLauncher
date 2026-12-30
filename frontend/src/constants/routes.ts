export const ROUTES = {
  home: "/",
  download: "/download",
  downloadTasks: "/download/tasks",
  install: "/install",
  instances: "/instances",
  instanceSettings: "/instances/settings",
  mods: "/mods",
  curseForge: "/curseforge",
  curseForgeMod: "/curseforge/mod/:id",
  modCatalog: "/mods-catalog",
  modPackage: "/mods-catalog/package/:id",
  content: "/content",
  contentPackages: "/content/packages",
  contentWorlds: "/content/worlds",
  contentWorldEditor: "/content/worlds/worldEdit",
  contentResourcePacks: "/content/resourcePacks",
  contentBehaviorPacks: "/content/behaviorPacks",
  contentSkinPacks: "/content/skinPacks",
  contentScreenshots: "/content/screenshots",
  contentServers: "/content/servers",
  contentItem: "/content/item",
  settings: "/settings",
  about: "/about",
  updating: "/updating",
  onboarding: "/onboarding",
} as const;

export const routeTo = {
  curseForgeMod: (id: string | number): string =>
    ROUTES.curseForgeMod.replace(":id", encodeURIComponent(String(id))),
  modPackage: (id: string): string =>
    ROUTES.modPackage.replace(":id", encodeURIComponent(String(id))),
  /**
   * The package page opened by a levimc:// link: `link=1` makes the
   * page open its install dialog for `version` (the latest when empty) of
   * `variant` (the preferred one when empty), for the user to confirm.
   * `side=server` marks a link of the server that lip, which installs
   * server packages, was not found for: the page says to install lip.
   */
  modPackageFromLink: (link: {
    modulePath: string;
    version?: string;
    variant?: string;
    side?: string;
  }): string => {
    const id = link.variant
      ? `${link.modulePath}#${link.variant}`
      : link.modulePath;
    const params = new URLSearchParams({ link: "1" });
    if (link.version) params.set("version", link.version);
    if (link.side === "server") params.set("side", "server");
    return `${ROUTES.modPackage.replace(":id", encodeURIComponent(id))}?${params}`;
  },
  contentWorldEditor: (path: string): string =>
    `${ROUTES.contentWorldEditor}?path=${encodeURIComponent(path)}`,
  /** The page of a pack, world or mod of the current instance (its path, or mod folder). */
  contentItem: (kind: string, path: string): string =>
    `${ROUTES.contentItem}?${new URLSearchParams({ kind, path })}`,
  /** The page of an installed package no market has. */
  contentPackage: (identifier: string): string =>
    `${ROUTES.contentItem}?${new URLSearchParams({ package: identifier })}`,
  /** The details page of a resource (ResourceItem.detail). */
  resourceDetail: (
    detail:
      | { type: "catalog" | "curseforge" | "package"; id: string }
      | { type: "local"; kind: string; path: string },
  ): string => {
    switch (detail.type) {
      case "catalog":
        return routeTo.modPackage(detail.id);
      case "curseforge":
        return routeTo.curseForgeMod(detail.id);
      case "package":
        return routeTo.contentPackage(detail.id);
      default:
        return routeTo.contentItem(detail.kind, detail.path);
    }
  },
} as const;

export const isRouteActive = (pathname: string, route: string): boolean => {
  const currentPath = String(pathname || "");
  const targetRoute = String(route || "");

  if (!targetRoute) return false;
  if (targetRoute === ROUTES.home) return currentPath === ROUTES.home;
  // The task manager has its own navigation entry under the download route.
  if (targetRoute === ROUTES.download && isRouteActive(currentPath, ROUTES.downloadTasks)) {
    return false;
  }

  return (
    currentPath === targetRoute || currentPath.startsWith(`${targetRoute}/`)
  );
};
