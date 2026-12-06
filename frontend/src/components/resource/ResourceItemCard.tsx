import React from "react";
import { Chip } from "@heroui/react";
import { Browser } from "@wailsio/runtime";
import { useTranslation } from "react-i18next";
import { useNavigate } from "react-router-dom";
import { LuClock, LuDownload, LuStar } from "react-icons/lu";
import { ModTagChips } from "@/components/ModTagChips";
import { ResourceIcon } from "@/components/resource/ResourceIcon";
import {
  RESOURCE_TAG_CHIP_CLASS,
  ResourceListCard,
  type ResourceStat,
} from "@/components/resource/ResourceListCard";
import { routeTo } from "@/constants/routes";
import { cn } from "@/utils/cn";
import { formatDateStr, formatNumber } from "@/utils/formatting";
import type { ResourceItem } from "@/utils/resourceItem";
import { renderMcText } from "@/utils/mcformat";

/** The statistics a market gives a resource: stars or downloads, update date. */
export const useResourceStats = (item: ResourceItem): ResourceStat[] => {
  const { t } = useTranslation();
  const stats: ResourceStat[] = [];
  if (item.stars !== undefined) {
    stats.push({
      key: "stars",
      icon: <LuStar className="text-amber-500" aria-hidden="true" />,
      value: item.stars,
      title: t("catalog.sort_options.stars"),
    });
  }
  if (item.downloads !== undefined) {
    stats.push({
      key: "downloads",
      icon: <LuDownload aria-hidden="true" />,
      value: formatNumber(item.downloads),
      title: t("curseforge.downloads"),
    });
  }
  if (item.updated) {
    stats.push({
      key: "updated",
      icon: <LuClock aria-hidden="true" />,
      value: formatDateStr(item.updated),
      title: t("catalog.sort_options.updated"),
    });
  }
  return stats;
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
  return (
    <ResourceListCard
      onOpen={onOpen}
      ariaLabel={t("audit.mods.view_details", { name: item.title })}
      icon={<ResourceIcon srcs={item.icons} kind={item.kind} alt={item.title} />}
      leading={leading}
      title={<span title={item.title}>{text(item.title)}</span>}
      subtitle={item.subtitle ? text(item.subtitle) : undefined}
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
