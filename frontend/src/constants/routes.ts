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
   * The package page opened by a levilauncher:// link: `link=1` makes the
   * page open its install dialog for `version` (the latest when empty) of
   * `variant` (the preferred one when empty), for the user to confirm.
   */
  modPackageFromLink: (link: {
    modulePath: string;
    version?: string;
    variant?: string;
  }): string => {
    const id = link.variant
      ? `${link.modulePath}#${link.variant}`
      : link.modulePath;
    const params = new URLSearchParams({ link: "1" });
    if (link.version) params.set("version", link.version);
    return `${ROUTES.modPackage.replace(":id", encodeURIComponent(id))}?${params}`;
  },
  contentWorldEditor: (path: string): string =>
    `${ROUTES.contentWorldEditor}?path=${encodeURIComponent(path)}`,
} as const;

export const isRouteActive = (pathname: string, route: string): boolean => {
  const currentPath = String(pathname || "");
  const targetRoute = String(route || "");

  if (!targetRoute) return false;
  if (targetRoute === ROUTES.home) return currentPath === ROUTES.home;

  return (
    currentPath === targetRoute || currentPath.startsWith(`${targetRoute}/`)
  );
};
