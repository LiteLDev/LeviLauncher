import React from "react";
import { Card, Spinner } from "@heroui/react";
import { AnimatePresence, motion } from "framer-motion";
import { LAYOUT } from "@/constants/layout";
import { cn } from "@/utils/cn";

// ContentLinkCard is a card of the content page that opens a list: an icon,
// a label and a count.
export const ContentLinkCard: React.FC<{
  icon: React.ReactNode;
  iconClassName: string;
  label: React.ReactNode;
  count: number | null;
  onPress: () => void;
  // sortableProps make the card one the user can drag to reorder
  // (useSortable); isDragging dims it while it is dragged.
  sortableProps?: React.HTMLAttributes<HTMLDivElement>;
  isDragging?: boolean;
}> = ({ icon, iconClassName, label, count, onPress, sortableProps, isDragging }) => (
  <div
    {...sortableProps}
    className={cn(
      "h-full rounded-[inherit] transition-opacity",
      sortableProps && "cursor-grab active:cursor-grabbing",
      isDragging && "opacity-40",
    )}
  >
  <Card className={cn("h-full", LAYOUT.GLASS_CARD.BASE)}>
    <button
      type="button"
      className="w-full cursor-pointer text-left rounded-[inherit] focus-visible:outline-2 focus-visible:outline-focus"
      onClick={onPress}
    >
      <Card.Content className="p-6">
        <div className="flex items-center justify-between w-full">
          <div className="flex items-center gap-3">
            <div className={cn("p-2 rounded-xl", iconClassName)}>{icon}</div>
            <span className="text-lg font-medium">{label}</span>
          </div>
          <AnimatePresence mode="wait">
            {count === null ? (
              <motion.div
                key="spinner"
                initial={{ opacity: 0 }}
                animate={{ opacity: 1 }}
                exit={{ opacity: 0 }}
                transition={{ duration: 0.2 }}
              >
                <Spinner size="sm" />
              </motion.div>
            ) : (
              <motion.span
                key="count"
                initial={{ opacity: 0 }}
                animate={{ opacity: 1 }}
                exit={{ opacity: 0 }}
                transition={{ duration: 0.2 }}
                className="text-2xl font-bold"
              >
                {count}
              </motion.span>
            )}
          </AnimatePresence>
        </div>
      </Card.Content>
    </button>
  </Card>
  </div>
);
