import { Card, ScrollShadow } from "@heroui/react";

import { useTranslation } from "react-i18next";
import { useNavigate } from "react-router-dom";
import { FaCloudDownloadAlt } from "react-icons/fa";
import { HomeSortableRow } from "@/components/HomeSortableRow";
import { LAYOUT } from "@/constants/layout";
import {
  MARKET_ENTRIES,
  MARKET_ENTRY_IDS,
  MARKET_ORDER_KEY,
  type MarketEntryId,
} from "@/constants/resourceEntries";
import { cn } from "@/utils/cn";
import { useSortable, useStoredOrder } from "@/utils/sortableOrder";

// ContentDownloadCard is the resource market of the home page: its entries
// in the order the user dragged them into, as rows like those of the
// resource management card next to it.
export const ContentDownloadCard = () => {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const [order, setOrder] = useStoredOrder(MARKET_ORDER_KEY, MARKET_ENTRY_IDS);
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
          <div className="shrink-0 p-1.5 rounded-lg bg-orange-500/10 text-orange-600 dark:text-orange-400">
            <FaCloudDownloadAlt size={16} />
          </div>
          <h3
            className="truncate whitespace-nowrap text-base font-bold text-foreground dark:text-zinc-100"
            title={t("contentdownload.title")}
          >
            {t("contentdownload.title")}
          </h3>
        </div>
      </Card.Header>
      <Card.Content className="p-0 flex-1 min-h-0 relative">
        <ScrollShadow className={LAYOUT.HOME_CARD_LIST}>
          {sortable.order.map((id) => {
            const entry = MARKET_ENTRIES[id as MarketEntryId];
            const Icon = entry.icon;
            return (
              <HomeSortableRow
                key={id}
                icon={<Icon size={16} aria-hidden="true" />}
                color={entry.color}
                label={entry.labelKey ? t(entry.labelKey) : entry.label}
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
