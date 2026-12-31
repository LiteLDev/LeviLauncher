import { Button, Tooltip } from "@heroui/react";
import { cn } from "@/utils/cn";

import React from "react";
import { WindowControls } from "./WindowControls";
import { UserAvatar } from "@/components/UserAvatar";
import { AdministratorBadge } from "@/components/AdministratorBadge";

import { IoArrowBack, IoArrowForward, IoChevronForward } from "react-icons/io5";
import { useLocation, Link } from "react-router-dom";
import { LeviIcon } from "@/icons/LeviIcon";
import { useTranslation } from "react-i18next";
import { useNavigationHistory } from "@/utils/NavigationHistoryContext";
import { ROUTES } from "@/constants/routes";
import { getRouteLabelKey, ROUTE_LABEL_KEYS } from "@/constants/routeLabels";
import { System } from "@wailsio/runtime";
import { useMacTrafficLightInset } from "@/hooks/useMacTrafficLightInset";

interface TopBarProps {
  navLocked: boolean;
  isOnboardingMode: boolean;
  tryNavigate: (path: string | number) => void;
}

export const TopBar: React.FC<TopBarProps> = ({
  navLocked,
  isOnboardingMode,
  tryNavigate,
}) => {
  const { t } = useTranslation();
  const isMac = System.IsMac();
  const showTrafficLightInset = useMacTrafficLightInset();
  const location = useLocation();
  const {
    historyStack,
    currentIndex,
    canGoBack,
    canGoForward,
    getBackEntry,
    getForwardEntry,
    currentTitle,
  } = useNavigationHistory();

  const pathnames = location.pathname.split("/").filter((x) => x);

  const isDetailPath = (pathname: string) =>
    pathname.startsWith("/mods-catalog/package/") ||
    pathname.startsWith("/curseforge/mod/") ||
    pathname === ROUTES.contentItem;

  const breadcrumbItems = React.useMemo(() => {
    if (pathnames.length === 0) return [];
    const items: Array<{ to: string; name: string; isLast: boolean }> = [];

    // On detail pages, derive parent crumbs from the nearest non-detail route
    // in navigation history so breadcrumb and back navigation share one truth.
    let originPath = "";
    const explicitOrigin = String(
      (location.state as { breadcrumbFrom?: string } | null)?.breadcrumbFrom || "",
    );
    if (isDetailPath(location.pathname) && ROUTE_LABEL_KEYS[explicitOrigin]) {
      originPath = explicitOrigin;
    }
    if (!originPath && isDetailPath(location.pathname) && currentIndex > 0) {
      for (let i = currentIndex - 1; i >= 0; i--) {
        const p = historyStack[i]?.pathname || "";
        if (!p || isDetailPath(p)) continue;
        if (p !== ROUTES.home && ROUTE_LABEL_KEYS[p]) {
          originPath = p;
        }
        break;
      }
    }

    if (originPath) {
      const originParts = originPath.split("/").filter((x) => x);
      for (let i = 0; i < originParts.length; i++) {
        const to = `/${originParts.slice(0, i + 1).join("/")}`;
        if (!ROUTE_LABEL_KEYS[to]) continue;
        items.push({ to, name: t(getRouteLabelKey(to)), isLast: false });
      }
      items.push({
        to: location.pathname,
        name: currentTitle || t(getRouteLabelKey(location.pathname)),
        isLast: true,
      });
      return items;
    }

    for (let i = 0; i < pathnames.length; i++) {
      const to = `/${pathnames.slice(0, i + 1).join("/")}`;
      const isLast = i === pathnames.length - 1;
      // Intermediate path segments without a real page (e.g. /mods-catalog/package
      // or /curseforge/mod) are URL prefixes rather than navigable parent pages.
      if (!isLast && !ROUTE_LABEL_KEYS[to]) continue;
      items.push({
        to,
        name: isLast && currentTitle ? currentTitle : t(getRouteLabelKey(to)),
        isLast,
      });
    }
    return items;
  }, [currentIndex, currentTitle, historyStack, location.pathname, pathnames, t]);

  const getHistoryTitle = (entry: ReturnType<typeof getBackEntry>, fallback: string) =>
    entry ? entry.title || t(getRouteLabelKey(entry.pathname)) : t(fallback);

  return (
    <>
      <div
        id="wails-draggable"
        className="fixed top-0 right-0 left-0 h-14 z-[60] flex items-center justify-between pr-4"
      >
        <div className="flex items-center gap-2 overflow-hidden">
          {isMac ? (
            <>
              {showTrafficLightInset && (
                <div className="w-[78px] shrink-0" aria-hidden="true" />
              )}
              <div className={cn("shrink-0 flex items-center justify-center mr-0.5", !showTrafficLightInset && "ml-4")}>
                <LeviIcon width={26} height={26} />
              </div>
            </>
          ) : (
            <div className="w-14 shrink-0 flex items-center justify-center">
              <LeviIcon width={32} height={32} />
            </div>
          )}

          <div className="flex items-center gap-1 shrink-0">
            <Tooltip
              delay={500}
              closeDelay={0}
              isDisabled={!canGoBack || navLocked}
            >
              <Button
                isIconOnly
                size="sm"
                onPress={() => tryNavigate(-1)}
                isDisabled={navLocked || !canGoBack}
                aria-label={t("nav.back")}
                variant={"ghost"}
                className={cn(
                  "rounded-full",
                  "wails-no-drag text-muted dark:text-zinc-400",
                )}
              >
                <IoArrowBack size={20} />
              </Button>
              <Tooltip.Content>
                {getHistoryTitle(getBackEntry(), "nav.back")}
              </Tooltip.Content>
            </Tooltip>
            <Tooltip
              delay={500}
              closeDelay={0}
              isDisabled={!canGoForward || navLocked}
            >
              <Button
                isIconOnly
                size="sm"
                onPress={() => tryNavigate(1)}
                isDisabled={navLocked || !canGoForward}
                aria-label={t("nav.forward")}
                variant={"ghost"}
                className={cn(
                  "rounded-full",
                  "wails-no-drag text-muted dark:text-zinc-400",
                )}
              >
                <IoArrowForward size={20} />
              </Button>
              <Tooltip.Content>
                {getHistoryTitle(getForwardEntry(), "nav.forward")}
              </Tooltip.Content>
            </Tooltip>
          </div>

          <div className="w-px h-5 bg-surface-quaternary/50 mx-1 shrink-0" />

          <nav
            aria-label={t("nav.breadcrumb")}
            className="flex items-center text-sm font-medium whitespace-nowrap overflow-hidden text-ellipsis min-w-0"
          >
            {navLocked ? (
              <span
                className={`${
                  pathnames.length === 0
                    ? "font-bold text-lg text-brand-700 dark:text-brand-300"
                    : "text-muted dark:text-zinc-400"
                }`}
              >
                {pathnames.length === 0 ? "LeviLauncher" : t("nav.home")}
              </span>
            ) : (
              <Link
                to={ROUTES.home}
                onClick={(e) => {
                  e.preventDefault();
                  tryNavigate(ROUTES.home);
                }}
                className={`wails-no-drag transition-colors hover:opacity-80 ${
                  pathnames.length === 0
                    ? "font-bold text-lg text-brand-700 dark:text-brand-300"
                    : "text-muted dark:text-zinc-400 hover:text-foreground dark:hover:text-zinc-200"
                }`}
              >
                {pathnames.length === 0 ? "LeviLauncher" : t("nav.home")}
              </Link>
            )}
            {breadcrumbItems.map(({ to, name, isLast }) => (
                <React.Fragment key={to}>
                  <IoChevronForward className="mx-1 text-muted shrink-0" />
                  {isLast || navLocked ? (
                    <span
                      title={name}
                      aria-current={isLast ? "page" : undefined}
                      className={`${
                        isLast
                          ? "font-bold text-foreground dark:text-zinc-100"
                          : "text-muted dark:text-zinc-400"
                      } truncate`}
                    >
                      {name}
                    </span>
                  ) : (
                    <Link
                      to={to}
                      title={name}
                      onClick={(e) => {
                        e.preventDefault();
                        tryNavigate(to);
                      }}
                      className="wails-no-drag text-muted dark:text-zinc-400 hover:text-foreground dark:hover:text-zinc-200 transition-colors truncate"
                    >
                      {name}
                    </Link>
                  )}
                </React.Fragment>
            ))}
          </nav>
        </div>

        <div className="flex items-center gap-2 shrink-0">
          <AdministratorBadge />
          <div
            className={`hidden sm:block ${navLocked ? "pointer-events-none opacity-50" : ""}`}
          >
            <UserAvatar />
          </div>

          <div
            inert
            className="opacity-0 pointer-events-none"
            aria-hidden="true"
          >
            <WindowControls
              navLocked={navLocked}
              isOnboardingMode={isOnboardingMode}
            />
          </div>
        </div>
      </div>

      <div className="fixed top-0 right-0 h-14 z-[80] flex items-center justify-end pr-4 pointer-events-none">
        <div className="pointer-events-auto">
          <WindowControls
            navLocked={navLocked}
            isOnboardingMode={isOnboardingMode}
            hideSeparator
          />
        </div>
      </div>
    </>
  );
};
