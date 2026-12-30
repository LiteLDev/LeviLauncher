import React from "react";
import { Button, Card, ScrollShadow } from "@heroui/react";
import { useTranslation } from "react-i18next";
import { useNavigate } from "react-router-dom";
import { FaArrowRight, FaCube } from "react-icons/fa";
import { HomeSortableRow } from "@/components/HomeSortableRow";
import { LAYOUT } from "@/constants/layout";
import {
  RESOURCE_ENTRIES,
  RESOURCE_ENTRY_IDS,
  RESOURCE_ORDER_KEY,
  type ResourceEntryId,
} from "@/constants/resourceEntries";
import { ROUTES } from "@/constants/routes";
import { readLastManageRoute } from "@/utils/selectedPlayer";
import { cn } from "@/utils/cn";
import { useSortable, useStoredOrder } from "@/utils/sortableOrder";

// ResourceManagementCard is the home page's resource management card: the
// entries of the content page in the order the user dragged them into
// (there or here), with their counts; it fills the height it is given and
// scrolls when the entries need more.
export const ResourceManagementCard: React.FC<{
  counts: Record<ResourceEntryId, number | string>;
}> = ({ counts }) => {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const [order, setOrder] = useStoredOrder(RESOURCE_ORDER_KEY, RESOURCE_ENTRY_IDS);
  const sortable = useSortable(order, setOrder);

  return (
    <Card
      className={cn(
        "flex-1 min-h-0 flex flex-col transition-all group",
        LAYOUT.GLASS_CARD.BASE,
        "rounded-3xl",
      )}
    >
      <Card.Header className={LAYOUT.HOME_CARD_HEADER}>
        <div className="flex min-w-0 items-center gap-2">
          <div className="shrink-0 p-1.5 rounded-lg bg-pink-500/10 text-pink-600 dark:text-pink-400">
            <FaCube size={16} />
          </div>
          <h3
            className="truncate whitespace-nowrap text-base font-bold text-foreground dark:text-zinc-100"
            title={t("launcherpage.content_manage")}
          >
            {t("launcherpage.content_manage")}
          </h3>
        </div>
        <Button
          size="sm"
          aria-label={t("common.view_all")}
          onPress={() => {
            const last = readLastManageRoute();
            const fallback =
              RESOURCE_ENTRIES[order[0] as ResourceEntryId]?.route ||
              ROUTES.content;
            navigate(last && last.startsWith(`${ROUTES.content}/`) ? last : fallback);
          }}
          variant={"ghost"}
          className={
            "shrink-0 -mr-2.5 text-xs text-foreground dark:text-zinc-300 data-[hovered]:text-foreground dark:data-[hovered]:text-zinc-200"
          }
        >
          {/* Narrow columns (side by side under 1024px) keep only the arrow. */}
          <span className="home-row:max-lg:hidden">{t("common.view_all")}</span>
          {<FaArrowRight size={10} />}
        </Button>
      </Card.Header>
      <Card.Content className="p-0 flex-1 min-h-0 relative">
        <ScrollShadow className={LAYOUT.HOME_CARD_LIST}>
          {sortable.order.map((id) => {
            const entry = RESOURCE_ENTRIES[id as ResourceEntryId];
            const Icon = entry.icon;
            return (
              <HomeSortableRow
                key={id}
                icon={<Icon size={16} />}
                color={entry.color}
                label={t(entry.labelKey)}
                count={counts[entry.id]}
                onPress={() => navigate(entry.route)}
                sortableProps={sortable.itemProps(id)}
                isDragging={sortable.dragging === id}
              />
            );
          })}
        </ScrollShadow>
      </Card.Content>
    </Card>
  );
};
