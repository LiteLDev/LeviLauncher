import React, { useMemo } from "react";
import { Checkbox, Chip } from "@heroui/react";
import { useTranslation } from "react-i18next";
import {
  ResourceItemCard,
  ResourceSourceChip,
  useOpenResource,
} from "@/components/resource/ResourceItemCard";
import type { ResourceStat } from "@/components/resource/ResourceListCard";
import { type LocalContent, resourceFromContent } from "@/utils/resourceItem";
import { stripMcText } from "@/utils/mcformat";
import { useResourcePackages } from "@/utils/resourcePackages";

/**
 * ContentResourceCard is a pack or world of a content page: described by
 * the market of the package that installed it (its own name kept as the
 * subtitle), else by its own files. In select mode a click selects it,
 * otherwise it opens its details.
 */
export const ContentResourceCard: React.FC<{
  content: LocalContent;
  selectMode: boolean;
  selected: boolean;
  onToggleSelect: () => void;
  extraStats?: ResourceStat[];
  actions?: React.ReactNode;
  testId?: string;
}> = ({ content, selectMode, selected, onToggleSelect, extraStats, actions, testId }) => {
  const { t } = useTranslation();
  const openResource = useOpenResource();
  const { packageForPath, metaFor } = useResourcePackages();
  const pkg = packageForPath(content.path);
  const meta = pkg ? metaFor(pkg.identifier) : undefined;
  const item = useMemo(() => resourceFromContent(content, pkg, meta), [content, pkg, meta]);
  return (
    <ResourceItemCard
      item={item}
      testId={testId}
      mcText
      onOpen={selectMode ? onToggleSelect : () => openResource(item)}
      selected={selectMode && selected}
      leading={
        selectMode ? (
          <Checkbox
            aria-label={t("contentpage.select_item", { name: stripMcText(item.subtitle || item.title) })}
            isSelected={selected}
            onChange={onToggleSelect}
            className={"group"}
          >
            <Checkbox.Content>
              <Checkbox.Control className={"bg-surface shadow-lg"}>
                <Checkbox.Indicator />
              </Checkbox.Control>
              <span></span>
            </Checkbox.Content>
          </Checkbox>
        ) : undefined
      }
      badges={
        pkg ? (
          <>
            <ResourceSourceChip item={item} />
            {item.packageSize && item.packageSize > 1 ? (
              <Chip size="sm" variant="soft">
                <Chip.Label>{t("resource.package_items", { count: item.packageSize })}</Chip.Label>
              </Chip>
            ) : null}
          </>
        ) : undefined
      }
      extraStats={extraStats}
      actions={actions}
    />
  );
};
