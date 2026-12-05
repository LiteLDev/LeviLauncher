import type { IconType } from "react-icons";
import {
  FaCamera,
  FaCogs,
  FaCube,
  FaGlobe,
  FaImage,
  FaServer,
  FaUserTag,
} from "react-icons/fa";
import { LuPackage } from "react-icons/lu";
import { SiCurseforge } from "react-icons/si";
import { ROUTES } from "@/constants/routes";

// The entries of resource management (the content page and the home page's
// card), in their default order; the user reorders them by dragging.
export const RESOURCE_ENTRY_IDS = [
  "worlds",
  "behaviorPacks",
  "resourcePacks",
  "skinPacks",
  "packages",
  "servers",
  "screenshots",
] as const;
export type ResourceEntryId = (typeof RESOURCE_ENTRY_IDS)[number];

export type ResourceEntry = {
  id: ResourceEntryId;
  labelKey: string;
  icon: IconType;
  // color is the icon's color, tint its background on the content page.
  color: string;
  tint: string;
  route: string;
  // forPlayer: the entry's content belongs to a player (the page opens on
  // the chosen player).
  forPlayer: boolean;
};

export const RESOURCE_ENTRIES: Record<ResourceEntryId, ResourceEntry> = {
  worlds: {
    id: "worlds",
    labelKey: "contentpage.worlds",
    icon: FaGlobe,
    color: "text-blue-500",
    tint: "bg-blue-50 dark:bg-blue-900/20",
    route: ROUTES.contentWorlds,
    forPlayer: true,
  },
  behaviorPacks: {
    id: "behaviorPacks",
    labelKey: "contentpage.behavior_packs",
    icon: FaCogs,
    color: "text-orange-500",
    tint: "bg-orange-50 dark:bg-orange-900/20",
    route: ROUTES.contentBehaviorPacks,
    forPlayer: false,
  },
  resourcePacks: {
    id: "resourcePacks",
    labelKey: "contentpage.resource_packs",
    icon: FaImage,
    color: "text-purple-500",
    tint: "bg-purple-50 dark:bg-purple-900/20",
    route: ROUTES.contentResourcePacks,
    forPlayer: false,
  },
  skinPacks: {
    id: "skinPacks",
    labelKey: "contentpage.skin_packs",
    icon: FaUserTag,
    color: "text-pink-500",
    tint: "bg-pink-50 dark:bg-pink-900/20",
    route: ROUTES.contentSkinPacks,
    forPlayer: true,
  },
  packages: {
    id: "packages",
    labelKey: "contentpage.packages",
    icon: LuPackage,
    color: "text-cyan-500",
    tint: "bg-cyan-50 dark:bg-cyan-900/20",
    route: ROUTES.contentPackages,
    forPlayer: false,
  },
  servers: {
    id: "servers",
    labelKey: "contentpage.servers",
    icon: FaServer,
    color: "text-indigo-500",
    tint: "bg-indigo-50 dark:bg-indigo-900/20",
    route: ROUTES.contentServers,
    forPlayer: true,
  },
  screenshots: {
    id: "screenshots",
    labelKey: "contentpage.screenshots",
    icon: FaCamera,
    color: "text-teal-500",
    tint: "bg-teal-50 dark:bg-teal-900/20",
    route: ROUTES.contentScreenshots,
    forPlayer: true,
  },
};

export const RESOURCE_ORDER_KEY = "launcher.resourceOrder.v1";

// The entries of the resource market, in their default order.
export const MARKET_ENTRY_IDS = ["levimc", "curseforge"] as const;
export type MarketEntryId = (typeof MARKET_ENTRY_IDS)[number];

export const MARKET_ENTRIES: Record<
  MarketEntryId,
  { id: MarketEntryId; label: string; labelKey?: string; icon: IconType; color: string; route: string }
> = {
  levimc: {
    id: "levimc",
    label: "LeviMC",
    icon: FaCube,
    color: "text-green-500",
    route: ROUTES.modCatalog,
  },
  curseforge: {
    id: "curseforge",
    label: "CurseForge",
    labelKey: "curseforge.title",
    icon: SiCurseforge,
    color: "text-[#f16436]",
    route: ROUTES.curseForge,
  },
};

export const MARKET_ORDER_KEY = "launcher.marketOrder.v1";
