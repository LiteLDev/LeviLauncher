import React from "react";
import { Chip } from "@heroui/react";
import { Browser } from "@wailsio/runtime";
import { useTranslation } from "react-i18next";
import { useNavigate } from "react-router-dom";
import type { TFunction } from "i18next";
import { LuClock, LuDownload, LuFlame } from "react-icons/lu";
import { ModTagChips } from "@/components/ModTagChips";
import { ResourceIcon } from "@/components/resource/ResourceIcon";
import {
  RESOURCE_TAG_CHIP_CLASS,
  ResourceListCard,
  type ResourceStat,
} from "@/components/resource/ResourceListCard";
import { routeTo } from "@/constants/routes";
import { cn } from "@/utils/cn";
import {
  formatDateStr,
  formatFullNumber,
  formatNumber,
  formatRelativeDate,
} from "@/utils/formatting";
import type { ResourceItem } from "@/utils/resourceItem";
import { renderMcText, stripMcText } from "@/utils/mcformat";

/**
 * The statistics a list row of the Resource Hub (LeviMC and CurseForge) shows, in this order:
 * downloads, heat (the LeviMC catalogue's popularity), how long ago it was
 * updated. A count that is missing or 0 is left out; counts are compact and
 * the date relative, with the full count and the date as tooltips.
 */
export const marketStats = (
  t: TFunction,
  s: { downloads?: number; heat?: number; updated?: string },
): ResourceStat[] => {
  const stats: ResourceStat[] = [];
  if (s.downloads) {
    stats.push({
      key: "downloads",
      icon: <LuDownload aria-hidden="true" />,
      value: formatNumber(s.downloads),
      title: t("catalog.downloads_count", {
        count: s.downloads,
        value: formatFullNumber(s.downloads),
      }),
    });
  }
  if (s.heat) {
    stats.push({
      key: "heat",
      icon: <LuFlame className="text-orange-500" aria-hidden="true" />,
      value: formatNumber(s.heat),
      title: t("catalog.sort_options.popularity"),
    });
  }
  if (s.updated) {
    stats.push({
      key: "updated",
      icon: <LuClock aria-hidden="true" />,
      value: formatRelativeDate(s.updated),
      title: t("catalog.updated_date", { date: formatDateStr(s.updated) }),
    });
  }
  return stats;
};

/** The statistics a market gives a resource (marketStats). */
export const useResourceStats = (item: ResourceItem): ResourceStat[] => {
  const { t } = useTranslation();
  return marketStats(t, item);
};

/** A resource's tags, as its market shows them. */
export const ResourceTags: React.FC<{ item: ResourceItem; max?: number; className?: string }> = ({
  item,
  max = 5,
  className = "mt-2",
}) => {
  if (item.tags.length === 0) return null;
  if (item.tagStyle === "catalog") {
    return (
      <ModTagChips tags={item.tags} max={max} className={className} chipClassName={RESOURCE_TAG_CHIP_CLASS} />
    );
  }
  const shown = item.tags.slice(0, max);
  return (
    <div className={cn("flex flex-wrap gap-1", className)}>
      {shown.map((tag) => (
        <Chip key={tag} size="sm" variant="soft" className={cn("rounded-sm", RESOURCE_TAG_CHIP_CLASS)}>
          <Chip.Label>{tag}</Chip.Label>
        </Chip>
      ))}
      {item.tags.length > shown.length ? (
        <Chip size="sm" variant="soft" className={cn("rounded-sm", RESOURCE_TAG_CHIP_CLASS)}>
          <Chip.Label>+{item.tags.length - shown.length}</Chip.Label>
        </Chip>
      ) : null}
    </div>
  );
};

/** The chip naming where a resource is described from. */
export const ResourceSourceChip: React.FC<{ item: ResourceItem }> = ({ item }) => {
  const { t } = useTranslation();
  return (
    <Chip size="sm" variant="soft" color={item.source === "unmanaged" ? "default" : "accent"}>
      <Chip.Label>{t(`resource.source.${item.source}`)}</Chip.Label>
    </Chip>
  );
};

/** useOpenResource opens the details page of a resource. */
export const useOpenResource = () => {
  const navigate = useNavigate();
  return (item: ResourceItem) => {
    if (item.detail) navigate(routeTo.resourceDetail(item.detail));
  };
};

type Props = {
  item: ResourceItem;
  /** Opens its details when the card is clicked; undefined: not clickable. */
  onOpen?: () => void;
  leading?: React.ReactNode;
  badges?: React.ReactNode;
  actions?: React.ReactNode;
  footer?: React.ReactNode;
  /** Statistics after the market's (size, date...). */
  extraStats?: ResourceStat[];
  selected?: boolean;
  testId?: string;
  /** Renders Minecraft formatting codes in the title and description. */
  mcText?: boolean;
};

/**
 * ResourceItemCard is a resource of a management list, as the resource
 * markets show it: their card filled from a ResourceItem.
 */
export const ResourceItemCard: React.FC<Props> = ({
  item,
  onOpen,
  leading,
  badges,
  actions,
  footer,
  extraStats,
  selected,
  testId,
  mcText,
}) => {
  const { t } = useTranslation();
  const stats = [...useResourceStats(item), ...(extraStats || [])];
  const text = (value: string) => (mcText ? renderMcText(value) : value);
  const name = mcText ? stripMcText(item.title) : item.title;
  return (
    <ResourceListCard
      onOpen={onOpen}
      ariaLabel={t("audit.mods.view_details", { name })}
      icon={<ResourceIcon srcs={item.icons} kind={item.kind} alt={name} />}
      leading={leading}
      title={<span title={name}>{text(item.title)}</span>}
      author={
        item.author
          ? {
              label: t("catalog.by_author_inline", { author: item.author.name }),
              title: item.author.url,
              onOpen: item.author.url ? () => void Browser.OpenURL(item.author!.url!) : undefined,
            }
          : undefined
      }
      description={item.summary ? text(item.summary) : t("catalog.no_description")}
      stats={stats}
      tags={<ResourceTags item={item} />}
      badges={badges}
      actions={actions}
      footer={footer}
      selected={selected}
      testId={testId}
    />
  );
};
