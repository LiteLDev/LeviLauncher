import React, { useEffect, useMemo, useState } from "react";
import { useLocation, useNavigate } from "react-router-dom";
import { Button, Dropdown, Label } from "@heroui/react";
import { useTranslation } from "react-i18next";
import { FaPuzzlePiece } from "react-icons/fa6";
import {
  LuArrowUpRight,
  LuBox,
  LuChevronDown,
  LuChevronsUpDown,
  LuSettings,
  LuUser,
} from "react-icons/lu";
import {
  GetVersionLogoDataUrl,
  ListVersionMetas,
} from "bindings/github.com/liteldev/LeviLauncher/internal/app/versionservice";
import { GetContentRoots } from "bindings/github.com/liteldev/LeviLauncher/internal/app/contentservice";
import { GetLocalUserGamertag } from "bindings/github.com/liteldev/LeviLauncher/internal/app/userservice";
import { AdaptiveDropdownPopover } from "@/components/AdaptivePopover";
import { COMPONENT_STYLES } from "@/constants/componentStyles";
import { LAYOUT } from "@/constants/layout";
import {
  MARKET_ENTRIES,
  MARKET_ENTRY_IDS,
  RESOURCE_ENTRIES,
  RESOURCE_ENTRY_IDS,
  RESOURCE_ORDER_KEY,
  type ResourceEntryId,
} from "@/constants/resourceEntries";
import { ROUTES, isRouteActive } from "@/constants/routes";
import { useCurrentVersion } from "@/utils/CurrentVersionContext";
import { useModIntelligence } from "@/utils/ModIntelligenceContext";
import { useModUpdatePreferences } from "@/utils/modUpdatePreferences";
import {
  getPlayerGamertagMap,
  listPlayers,
  resolvePlayerDisplayName,
} from "@/utils/content";
import {
  readSelectedPlayer,
  saveLastManageRoute,
  saveSelectedPlayer,
  subscribeSelectedPlayer,
} from "@/utils/selectedPlayer";
import { useStoredOrder } from "@/utils/sortableOrder";
import { cn } from "@/utils/cn";

const isCoreLoaderOrBridge = (value?: string | null) =>
  /(?:^|\/)(?:levilamina|leviwinebridge)(?:[@#]|$)/i.test(String(value || "").trim());

type InstanceOption = {
  name: string;
  gameVersion: string;
};

type NavEntry = {
  id: string;
  label: string;
  route: string;
  icon: React.ReactNode;
  badge?: number;
};

/**
 * Returns true when pathname is one of the per-instance management pages
 * (mods, resource management categories, or instance settings).
 */
export const isInstanceManageRoute = (pathname: string): boolean => {
  const p = String(pathname || "");
  if (p === ROUTES.contentItem || p.startsWith(`${ROUTES.contentItem}/`)) {
    return false;
  }
  return (
    isRouteActive(p, ROUTES.mods) ||
    isRouteActive(p, ROUTES.content) ||
    isRouteActive(p, ROUTES.instanceSettings)
  );
};

interface InstanceSidebarProps {
  navLocked: boolean;
  tryNavigate: (path: string | number) => void;
}

export const InstanceSidebar: React.FC<InstanceSidebarProps> = ({
  navLocked,
  tryNavigate,
}) => {
  const { t } = useTranslation();
  const location = useLocation();
  const navigate = useNavigate();
  const { currentVersionName, setCurrentVersionName } = useCurrentVersion();
  const { getInstanceSnapshot, snapshotRevision } = useModIntelligence();
  const [resourceOrder] = useStoredOrder(RESOURCE_ORDER_KEY, RESOURCE_ENTRY_IDS);
  const [instances, setInstances] = useState<InstanceOption[]>([]);
  const [logoUrl, setLogoUrl] = useState("");
  const [isGdkWithUsers, setIsGdkWithUsers] = useState(false);
  const [players, setPlayers] = useState<string[]>([]);
  const [playerGamertagMap, setPlayerGamertagMap] = useState<Record<string, string>>({});
  const [selectedPlayer, setSelectedPlayer] = useState("");
  const [isDesktop, setIsDesktop] = useState(() =>
    typeof window !== "undefined" && typeof window.matchMedia === "function"
      ? window.matchMedia("(min-width: 768px)").matches
      : true,
  );

  useEffect(() => {
    if (typeof window === "undefined" || typeof window.matchMedia !== "function") {
      return;
    }
    const mq = window.matchMedia("(min-width: 768px)");
    const onChange = (event: MediaQueryListEvent) => setIsDesktop(event.matches);
    setIsDesktop(mq.matches);
    mq.addEventListener("change", onChange);
    return () => mq.removeEventListener("change", onChange);
  }, []);

  const stateInstance =
    location.pathname === ROUTES.instanceSettings
      ? String((location.state as any)?.name || "").trim()
      : String((location.state as any)?.versionName || "").trim();
  const activeInstance = stateInstance || currentVersionName;
  const { isIgnored } = useModUpdatePreferences(activeInstance);

  // Remember the last visited management sub-page so Home's "View All" lands directly there.
  useEffect(() => {
    const p = location.pathname;
    if (
      p === ROUTES.mods ||
      (p.startsWith(`${ROUTES.content}/`) &&
        p !== ROUTES.contentWorldEditor &&
        p !== ROUTES.contentItem)
    ) {
      saveLastManageRoute(p);
    }
  }, [location.pathname]);

  useEffect(() => {
    let cancelled = false;
    const load = async () => {
      try {
        const list = await (ListVersionMetas as any)?.();
        if (cancelled || !Array.isArray(list)) return;
        const parsed: InstanceOption[] = list
          .filter((m: any) => m && typeof m.name === "string" && m.name.trim())
          .map((m: any) => ({
            name: String(m.name).trim(),
            gameVersion: String(m.gameVersion || "").trim(),
          }));
        setInstances(parsed);
      } catch {
        // Ignore transient errors in preview / offline state.
      }
    };
    void load();
    return () => {
      cancelled = true;
    };
  }, [activeInstance]);

  useEffect(() => {
    let cancelled = false;
    if (!activeInstance) {
      setLogoUrl("");
      return;
    }
    const loadLogo = async () => {
      try {
        const url = await GetVersionLogoDataUrl(activeInstance);
        if (!cancelled) setLogoUrl(String(url || "").trim());
      } catch {
        if (!cancelled) setLogoUrl("");
      }
    };
    void loadLogo();
    return () => {
      cancelled = true;
    };
  }, [activeInstance]);

  useEffect(() => {
    let cancelled = false;
    if (!activeInstance) {
      setIsGdkWithUsers(false);
      setPlayers([]);
      setPlayerGamertagMap({});
      setSelectedPlayer("");
      return;
    }
    const stored = readSelectedPlayer(activeInstance);
    setSelectedPlayer(stored);
    const loadPlayers = async () => {
      try {
        const roots = await GetContentRoots(activeInstance);
        if (cancelled) return;
        if (!roots || roots.packageType === "uwp" || !roots.usersRoot) {
          setIsGdkWithUsers(false);
          setPlayers([]);
          setPlayerGamertagMap({});
          setSelectedPlayer("");
          return;
        }
        setIsGdkWithUsers(true);
        const list = await listPlayers(roots.usersRoot).catch(() => [] as string[]);
        if (cancelled) return;
        setPlayers(list);
        const latestStored = readSelectedPlayer(activeInstance);
        const hasValidStored = Boolean(latestStored && list.includes(latestStored));
        const nextPlayer = hasValidStored ? latestStored : list[0] || "";
        setSelectedPlayer(nextPlayer);
        if (nextPlayer && !hasValidStored) {
          saveSelectedPlayer(activeInstance, nextPlayer);
        }
        const map: Record<string, string> = await getPlayerGamertagMap(
          roots.usersRoot,
        ).catch(() => ({} as Record<string, string>));
        if (cancelled) return;
        setPlayerGamertagMap(map);
        if (!hasValidStored && list.length > 1) {
          try {
            const tag = await GetLocalUserGamertag();
            if (cancelled || !tag) return;
            const matched = list.find((p) => map[p] === tag);
            if (matched && matched !== nextPlayer) {
              setSelectedPlayer(matched);
              saveSelectedPlayer(activeInstance, matched);
            }
          } catch {}
        }
      } catch {
        if (!cancelled) {
          setIsGdkWithUsers(false);
          setPlayers([]);
          setPlayerGamertagMap({});
        }
      }
    };
    void loadPlayers();
    const unsubscribe = subscribeSelectedPlayer(activeInstance, (next) => {
      setSelectedPlayer(next);
    });
    return () => {
      cancelled = true;
      unsubscribe();
    };
  }, [activeInstance]);

  const updatableModCount = useMemo(() => {
    if (!activeInstance) return 0;
    const snapshot = getInstanceSnapshot(activeInstance);
    if (!snapshot) return 0;
    let count = 0;
    for (const group of snapshot.pkgGroupItems || []) {
      const s = group.pkgState;
      if (
        s?.sourceType === "unique" &&
        s.canUpdate &&
        !isIgnored(s) &&
        !isCoreLoaderOrBridge(s.identifier || group.identifier) &&
        !isCoreLoaderOrBridge(group.packageName)
      ) {
        count++;
      }
    }
    for (const item of snapshot.normalItems || []) {
      const s = item.pkgState;
      if (
        s?.sourceType === "unique" &&
        s.canUpdate &&
        !isIgnored(s) &&
        !isCoreLoaderOrBridge(s.identifier) &&
        !isCoreLoaderOrBridge(item.mod?.name)
      ) {
        count++;
      }
    }
    return count;
  }, [activeInstance, getInstanceSnapshot, snapshotRevision, isIgnored]);

  const activeMeta = useMemo(
    () => instances.find((item) => item.name === activeInstance),
    [instances, activeInstance],
  );

  const resourceItems = useMemo<NavEntry[]>(
    () =>
      resourceOrder
        .filter((id): id is ResourceEntryId => id in RESOURCE_ENTRIES)
        .map((id) => {
          const entry = RESOURCE_ENTRIES[id];
          const Icon = entry.icon;
          return {
            id: entry.id,
            label: t(entry.labelKey),
            route: entry.route,
            icon: <Icon className={cn("h-4 w-4 shrink-0", entry.color)} />,
          };
        }),
    [resourceOrder, t],
  );

  const modItem = useMemo<NavEntry>(
    () => ({
      id: "mods",
      label: t("moddedcard.title"),
      route: ROUTES.mods,
      icon: <FaPuzzlePiece className="h-4 w-4 shrink-0 text-emerald-500" />,
      badge: updatableModCount,
    }),
    [t, updatableModCount],
  );

  const settingsItem = useMemo<NavEntry>(
    () => ({
      id: "instanceSettings",
      label: t("versions.edit.title"),
      route: ROUTES.instanceSettings,
      icon: <LuSettings className="h-4 w-4 shrink-0" />,
    }),
    [t],
  );

  const allItems = useMemo<NavEntry[]>(
    () => [modItem, ...resourceItems, settingsItem],
    [modItem, resourceItems, settingsItem],
  );

  const activeEntry = useMemo(() => {
    const found = allItems.find((item) =>
      isRouteActive(location.pathname, item.route),
    );
    if (found) return found;
    return {
      id: "content",
      label: t("launcherpage.content_manage"),
      route: ROUTES.content,
      icon: <LuBox className="h-4 w-4 shrink-0 text-brand-500" />,
    };
  }, [allItems, location.pathname, t]);

  const handleSelectNav = (route: string) => {
    if (navLocked) return;
    if (isRouteActive(location.pathname, route) && location.pathname === route) {
      return;
    }
    if (activeInstance && activeInstance !== currentVersionName) {
      setCurrentVersionName(activeInstance, "instance-sidebar");
    }
    if (route === ROUTES.instanceSettings) {
      navigate(ROUTES.instanceSettings, {
        state: {
          name: activeInstance,
          returnTo: ROUTES.home,
        },
      });
      return;
    }
    tryNavigate(route);
  };

  const handleSelectInstance = (nextName: string) => {
    const normalized = String(nextName || "").trim();
    if (!normalized || normalized === activeInstance || navLocked) return;
    setCurrentVersionName(normalized, "instance-sidebar");
    if (location.pathname === ROUTES.instanceSettings) {
      navigate(ROUTES.instanceSettings, {
        state: { name: normalized, returnTo: ROUTES.home },
        replace: true,
      });
      return;
    }
    if (location.pathname === ROUTES.contentWorldEditor) {
      navigate(ROUTES.contentWorlds, { replace: true });
      return;
    }
    if ((location.state as any)?.versionName || (location.state as any)?.player) {
      navigate(location.pathname, { state: null, replace: true });
    }
  };

  const handleSelectPlayer = (nextPlayer: string) => {
    const normalized = String(nextPlayer || "").trim();
    if (!normalized || normalized === selectedPlayer || navLocked || !activeInstance) return;
    setSelectedPlayer(normalized);
    saveSelectedPlayer(activeInstance, normalized);
  };

  const playerDisplayName = selectedPlayer
    ? resolvePlayerDisplayName(selectedPlayer, playerGamertagMap)
    : t("contentpage.no_players");

  const playerMenu = (
    <AdaptiveDropdownPopover className={COMPONENT_STYLES.dropdown.content}>
      <Dropdown.Menu
        aria-label={t("contentpage.players_aria") as string}
        selectionMode="single"
        disallowEmptySelection
        selectedKeys={selectedPlayer ? new Set([selectedPlayer]) : new Set()}
        onSelectionChange={(keys) => {
          if (keys === "all") return;
          const next = Array.from(keys)[0];
          if (next) handleSelectPlayer(String(next));
        }}
      >
        {players.map((p) => (
          <Dropdown.Item
            key={p}
            id={p}
            textValue={resolvePlayerDisplayName(p, playerGamertagMap)}
          >
            <Label className="truncate">
              {resolvePlayerDisplayName(p, playerGamertagMap)}
            </Label>
            <Dropdown.ItemIndicator />
          </Dropdown.Item>
        ))}
      </Dropdown.Menu>
    </AdaptiveDropdownPopover>
  );

  const instanceIcon = logoUrl ? (
    <img
      src={logoUrl}
      alt=""
      className="size-7 shrink-0 rounded-lg object-cover shadow-xs"
    />
  ) : (
    <LuBox size={18} className="shrink-0 text-brand-600 dark:text-brand-400" />
  );

  const instanceMenu = (
    <AdaptiveDropdownPopover className={COMPONENT_STYLES.dropdown.content}>
      <Dropdown.Menu
        aria-label={t("contentpage.current_version")}
        selectionMode="single"
        disallowEmptySelection
        selectedKeys={activeInstance ? new Set([activeInstance]) : new Set()}
        onSelectionChange={(keys) => {
          if (keys === "all") return;
          const next = Array.from(keys)[0];
          if (next) handleSelectInstance(String(next));
        }}
      >
        {instances.map((inst) => (
          <Dropdown.Item
            key={inst.name}
            id={inst.name}
            textValue={inst.name}
          >
            <div className="flex min-w-0 flex-1 flex-col">
              <Label className="truncate">{inst.name}</Label>
              {inst.gameVersion && (
                <span className="truncate text-[11px] tabular-nums text-muted">
                  {inst.gameVersion}
                </span>
              )}
            </div>
            <Dropdown.ItemIndicator />
          </Dropdown.Item>
        ))}
      </Dropdown.Menu>
    </AdaptiveDropdownPopover>
  );

  const renderDesktopItem = (item: NavEntry) => {
    const active = isRouteActive(location.pathname, item.route);
    return (
      <button
        key={item.id}
        type="button"
        disabled={navLocked}
        aria-current={active ? "page" : undefined}
        onClick={() => handleSelectNav(item.route)}
        className={cn(
          "flex w-full items-center gap-2.5 rounded-xl px-2.5 py-1.5 text-left text-sm transition-colors duration-150 select-none cursor-pointer disabled:opacity-50 disabled:cursor-not-allowed",
          active
            ? "bg-brand-500/12 text-brand-700 dark:text-brand-300 font-semibold"
            : "text-foreground/75 hover:bg-surface-secondary/75 hover:text-foreground font-medium",
        )}
      >
        {item.icon}
        <span className="min-w-0 flex-1 truncate">{item.label}</span>
        {item.badge ? (
          <span className="shrink-0 rounded-full bg-brand-500/15 px-1.5 py-0.5 text-xs font-semibold leading-none tabular-nums text-brand-700 dark:text-brand-300">
            {item.badge}
          </span>
        ) : null}
      </button>
    );
  };

  if (!isDesktop) {
    return (
      /* Narrow window compact bar (< 768px) */
      <div className="flex shrink-0 items-center gap-2 px-4 pt-[var(--content-pt)] pb-1">
        <Dropdown>
          <Button
            size="sm"
            variant="secondary"
            isDisabled={navLocked}
            className="h-9 rounded-full border border-black/5 dark:border-white/10 bg-surface/85 px-3.5 text-sm font-medium shadow-sm"
          >
            {activeEntry.icon}
            <span className="truncate">{activeEntry.label}</span>
            <LuChevronDown size={14} className="opacity-60" />
          </Button>
          <AdaptiveDropdownPopover className={COMPONENT_STYLES.dropdown.content}>
            <Dropdown.Menu
              aria-label={t("launcherpage.content_manage")}
              selectionMode="single"
              disallowEmptySelection
              selectedKeys={new Set([activeEntry.id])}
              onSelectionChange={(keys) => {
                if (keys === "all") return;
                const key = String(Array.from(keys)[0] || "");
                const target = allItems.find((item) => item.id === key);
                if (target) {
                  handleSelectNav(target.route);
                  return;
                }
                const market = MARKET_ENTRY_IDS.map((id) => MARKET_ENTRIES[id]).find(
                  (m) => `market:${m.id}` === key,
                );
                if (market) tryNavigate(market.route);
              }}
            >
              {allItems.map((item) => (
                <Dropdown.Item
                  key={item.id}
                  id={item.id}
                  textValue={item.label}
                >
                  {item.icon}
                  <Label>{item.label}</Label>
                  <Dropdown.ItemIndicator />
                </Dropdown.Item>
              ))}
              {MARKET_ENTRY_IDS.map((id) => {
                const entry = MARKET_ENTRIES[id];
                const Icon = entry.icon;
                return (
                  <Dropdown.Item
                    key={`market:${id}`}
                    id={`market:${id}`}
                    textValue={t(entry.labelKey)}
                  >
                    <Icon className={cn("h-4 w-4 shrink-0", entry.color)} />
                    <Label>{t(entry.labelKey)}</Label>
                    <Dropdown.ItemIndicator />
                  </Dropdown.Item>
                );
              })}
            </Dropdown.Menu>
          </AdaptiveDropdownPopover>
        </Dropdown>

        {isGdkWithUsers && players.length > 0 && (
          players.length > 1 ? (
            <Dropdown>
              <Button
                size="sm"
                variant="secondary"
                isDisabled={navLocked}
                className="h-9 max-w-[34%] rounded-full border border-black/5 dark:border-white/10 bg-surface/85 px-3 text-sm font-medium shadow-sm"
              >
                <LuUser size={13} className="shrink-0 text-muted" />
                <span className="truncate">{playerDisplayName}</span>
                <LuChevronsUpDown size={12} className="shrink-0 opacity-60" />
              </Button>
              {playerMenu}
            </Dropdown>
          ) : (
            <span
              className="flex max-w-[34%] items-center gap-1.5 rounded-full bg-surface-secondary/70 px-2.5 py-1.5 text-xs font-medium text-muted"
              title={playerDisplayName}
            >
              <LuUser size={12} className="shrink-0" />
              <span className="truncate">{playerDisplayName}</span>
            </span>
          )
        )}

        {activeInstance && instances.length > 1 ? (
          <Dropdown>
            <Button
              size="sm"
              variant="secondary"
              isDisabled={navLocked}
              className="ml-auto h-9 max-w-[48%] rounded-full border border-black/5 dark:border-white/10 bg-surface/85 px-3 text-sm font-medium shadow-sm"
            >
              {logoUrl ? (
                <img src={logoUrl} alt="" className="size-4 shrink-0 rounded object-cover" />
              ) : (
                <LuBox size={14} className="shrink-0 text-brand-500" />
              )}
              <span className="truncate">{activeInstance}</span>
              <LuChevronsUpDown size={13} className="shrink-0 opacity-60" />
            </Button>
            {instanceMenu}
          </Dropdown>
        ) : activeInstance ? (
          <span className="ml-auto max-w-[48%] truncate text-xs font-medium text-muted">
            {activeInstance}
          </span>
        ) : null}
      </div>
    );
  }

  return (
      /* Desktop secondary instance sidebar (>= 768px) */
      <aside
        aria-label={t("launcherpage.content_manage")}
        className="flex w-[184px] shrink-0 pt-[var(--content-pt)] pb-4 pl-4"
      >
        <div
          className={cn(
            LAYOUT.GLASS_CARD.BASE,
            "flex h-full w-full flex-col overflow-hidden rounded-3xl",
          )}
        >
          <div className="shrink-0 border-b border-border/60 p-2 dark:border-white/10">
            {(() => {
              const info = (
                <div className="flex min-w-0 flex-1 items-center gap-2.5">
                  {instanceIcon}
                  <div className="min-w-0 flex-1">
                    <div
                      className="truncate text-[15px] font-bold text-foreground leading-tight"
                      title={activeInstance}
                    >
                      {activeInstance || t("contentpage.none")}
                    </div>
                    {activeMeta?.gameVersion && (
                      <div className="mt-0.5 truncate text-xs tabular-nums text-muted leading-tight">
                        {activeMeta.gameVersion}
                      </div>
                    )}
                  </div>
                </div>
              );
              return instances.length > 1 ? (
                <Dropdown>
                  <Button
                    variant="ghost"
                    isDisabled={navLocked}
                    className="flex h-auto w-full items-center justify-between gap-2 rounded-2xl px-2 py-1.5 text-left hover:bg-surface-secondary"
                  >
                    {info}
                    <LuChevronsUpDown size={14} className="shrink-0 text-muted" />
                  </Button>
                  {instanceMenu}
                </Dropdown>
              ) : (
                <div className="flex items-center gap-2 px-2 py-1.5">{info}</div>
              );
            })()}

            {isGdkWithUsers && (
              <div className="mt-0.5">
                {players.length > 1 ? (
                  <Dropdown>
                    <Button
                      variant="ghost"
                      size="sm"
                      isDisabled={navLocked}
                      className="flex h-8 w-full items-center justify-between gap-2 rounded-xl px-2 text-left text-[13px] font-medium text-foreground/75 hover:bg-surface-secondary hover:text-foreground"
                    >
                      <span className="flex min-w-0 flex-1 items-center gap-2">
                        <LuUser size={14} className="shrink-0" />
                        <span className="truncate" title={playerDisplayName}>
                          {playerDisplayName}
                        </span>
                      </span>
                      <LuChevronsUpDown size={13} className="shrink-0 opacity-70" />
                    </Button>
                    {playerMenu}
                  </Dropdown>
                ) : (
                  <div
                    className="flex h-7 items-center gap-2 rounded-xl px-2 text-[13px] text-foreground/75"
                    title={playerDisplayName}
                  >
                    <LuUser size={14} className="shrink-0 opacity-80" />
                    <span className="truncate">{playerDisplayName}</span>
                  </div>
                )}
              </div>
            )}
          </div>

          <nav className="flex min-h-0 flex-1 flex-col gap-0.5 overflow-y-auto px-2 py-2 scrollbar-hide">
            {renderDesktopItem(modItem)}
            <div className="my-1 mx-1.5 border-t border-border/50 dark:border-white/10" />
            {resourceItems.map(renderDesktopItem)}
            <div className="my-1 mx-1.5 border-t border-border/50 dark:border-white/10" />
            {MARKET_ENTRY_IDS.map((id) => {
              const entry = MARKET_ENTRIES[id];
              const Icon = entry.icon;
              const label = t(entry.labelKey);
              return (
                <button
                  key={id}
                  type="button"
                  disabled={navLocked}
                  onClick={() => tryNavigate(entry.route)}
                  className="flex w-full items-center gap-2.5 rounded-xl px-2.5 py-1.5 text-left text-sm font-medium text-foreground/75 transition-colors duration-150 hover:bg-surface-secondary/75 hover:text-foreground select-none cursor-pointer disabled:opacity-50"
                >
                  <Icon className={cn("h-4 w-4 shrink-0", entry.color)} />
                  <span className="min-w-0 flex-1 truncate">{label}</span>
                  <LuArrowUpRight size={14} className="shrink-0 opacity-50" />
                </button>
              );
            })}
          </nav>

          <div className="shrink-0 border-t border-border/60 p-2 dark:border-white/10">
            {renderDesktopItem(settingsItem)}
          </div>
        </div>
      </aside>
  );
};

export const InstanceManageShell: React.FC<{
  navLocked: boolean;
  tryNavigate: (path: string | number) => void;
  children: React.ReactNode;
}> = ({ navLocked, tryNavigate, children }) => {
  const location = useLocation();
  const { currentVersionName } = useCurrentVersion();
  const show = isInstanceManageRoute(location.pathname);

  if (!show) {
    return <>{children}</>;
  }

  return (
    <div className="flex h-full min-h-0 w-full flex-col md:flex-row overflow-hidden">
      <InstanceSidebar navLocked={navLocked} tryNavigate={tryNavigate} />
      <div
        key={currentVersionName || "__none__"}
        className="min-w-0 min-h-0 flex-1 h-full overflow-hidden max-md:[--content-pt:0.5rem]"
      >
        {children}
      </div>
    </div>
  );
};
