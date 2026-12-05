import React from "react";
import { FaChevronDown } from "react-icons/fa";
import { cn } from "@/utils/cn";

// HomeSortableRow is a row of a home page card (resource management,
// resource market): an icon, a label, an optional count; the user drags it
// to reorder the card's rows (useSortable). Its height is the height of the
// rows of the mod card, so the cards' rows line up.
export const HomeSortableRow: React.FC<{
  icon: React.ReactNode;
  color: string;
  label: React.ReactNode;
  count?: React.ReactNode;
  onPress: () => void;
  sortableProps: React.HTMLAttributes<HTMLElement>;
  isDragging: boolean;
}> = ({ icon, color, label, count, onPress, sortableProps, isDragging }) => (
  <button
    type="button"
    {...(sortableProps as React.ButtonHTMLAttributes<HTMLButtonElement>)}
    className={cn(
      "group/item flex w-full min-h-11 min-w-0 shrink-0 items-center justify-between gap-2 px-2 text-left rounded-xl",
      "hover:bg-surface-tertiary/50 cursor-pointer active:cursor-grabbing transition-all duration-200",
      "focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand-500",
      isDragging && "opacity-40",
    )}
    onClick={onPress}
  >
    <div className="flex min-w-0 items-center gap-3">
      <div
        className={cn(
          "shrink-0 p-1.5 rounded-lg bg-surface-secondary dark:bg-surface/20",
          color,
        )}
      >
        {icon}
      </div>
      <span className="font-medium text-sm truncate">{label}</span>
    </div>
    <div className="flex shrink-0 items-center gap-2">
      {count !== undefined && (
        <span className="text-base font-bold tabular-nums">{count}</span>
      )}
      <FaChevronDown className="-rotate-90" size={10} />
    </div>
  </button>
);
