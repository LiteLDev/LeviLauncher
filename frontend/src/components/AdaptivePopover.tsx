import React from "react";
import { Dropdown, Select } from "@heroui/react";
import { PopoverContext, useSlottedContext } from "react-aria-components";
import { chooseSide, overlayBoundary, type Side } from "@/components/OverlayBoundary";

// The popovers of dropdowns and selects open below their trigger whenever
// at least MIN_ROWS of their items fit there, show at most MAX_ROWS items
// (the rest scroll), and stay below the title bar. Only when MIN_ROWS fit
// neither below nor above does one open to the right or to the left, where
// it has room, measured each time it opens.

const SIDES = new Set(["bottom", "top", "right", "left"]);

// The items a popover shows at most, and the fewest that must fit on a side
// for the popover to open there.
const MAX_ROWS = 10;
const MIN_ROWS = 5;
const ITEMS = '[role="option"], [role="menuitem"], [role="menuitemcheckbox"], [role="menuitemradio"]';

// The sizes below are layout sizes: a popover opens with a zoom animation,
// and its bounding box is scaled while that runs, its scroll sizes are not.
const scaleOf = (node: HTMLElement) =>
  node.offsetHeight > 0 ? node.getBoundingClientRect().height / node.offsetHeight : 1;

// naturalSize is the size of an opened popover's content, before any
// height limit: its own height plus what its scrolling parts hide.
const naturalSize = (node: HTMLElement) => {
  let hidden = 0;
  for (const el of node.querySelectorAll<HTMLElement>("*")) {
    if (/auto|scroll/.test(getComputedStyle(el).overflowY)) {
      hidden = Math.max(hidden, el.scrollHeight - el.clientHeight);
    }
  }
  const border = node.offsetHeight - node.clientHeight;
  return { width: node.offsetWidth, height: Math.max(node.offsetHeight, node.scrollHeight + border) + hidden };
};

// heightToRow is the height of an opened popover showing its first rows
// items whole (with its padding and border below them): its natural height
// when it has no more items than that.
const heightToRow = (node: HTMLElement, natural: number, rows: number) => {
  const items = node.querySelectorAll<HTMLElement>(ITEMS);
  if (items.length <= rows) return natural;
  // Item positions in the popover's content, wherever it is scrolled.
  const scale = scaleOf(node) || 1;
  const top = node.getBoundingClientRect().top;
  const bottomOf = (item: HTMLElement) => (item.getBoundingClientRect().bottom - top) / scale + node.scrollTop;
  const below = Math.max(0, natural - bottomOf(items[items.length - 1]));
  return Math.min(natural, Math.ceil(bottomOf(items[rows - 1]) + below));
};

const useAdaptivePlacement = (
  placement: string | undefined,
  forwardedRef: React.Ref<HTMLElement> | undefined,
) => {
  const context = useSlottedContext(PopoverContext) as
    | { triggerRef?: React.RefObject<Element | null>; placement?: string }
    | null;
  const preferredPlacement = placement ?? context?.placement ?? "bottom";
  const [preferredSide, align] = preferredPlacement.split(" ");
  // Logical placements (start, end: submenus) keep React Aria's positioning.
  const adaptive = SIDES.has(preferredSide);
  const [side, setSide] = React.useState<Side | null>(null);
  const [maxHeight, setMaxHeight] = React.useState<number | undefined>(undefined);

  // Stops following the open popover (see ref).
  const stopRef = React.useRef<(() => void) | null>(null);

  const ref = React.useCallback(
    (node: HTMLElement | null) => {
      if (typeof forwardedRef === "function") forwardedRef(node);
      else if (forwardedRef) (forwardedRef as React.MutableRefObject<HTMLElement | null>).current = node;
      stopRef.current?.();
      stopRef.current = null;
      if (!node) {
        setSide(null);
        setMaxHeight(undefined);
        return;
      }
      if (!adaptive) return;
      const update = () => {
        const trigger = context?.triggerRef?.current;
        if (!trigger || !node.isConnected) return;
        const area = overlayBoundary()?.getBoundingClientRect() ?? {
          top: 0,
          left: 0,
          right: window.innerWidth,
          bottom: window.innerHeight,
        };
        const size = naturalSize(node);
        const height = heightToRow(node, size.height, MAX_ROWS);
        const minHeight = heightToRow(node, size.height, MIN_ROWS);
        setMaxHeight(height < size.height ? height : undefined);
        setSide(
          chooseSide(trigger.getBoundingClientRect(), area, size.width, height, preferredSide as Side, minHeight),
        );
      };
      update();
      // The content can still be laying out when the popover attaches (and
      // grows as it loads): measure again over the next frames and on resize.
      let frames = 0;
      let raf = requestAnimationFrame(function tick() {
        update();
        if (++frames < 10) raf = requestAnimationFrame(tick);
      });
      const resize = new ResizeObserver(update);
      resize.observe(node);
      for (const child of Array.from(node.children)) resize.observe(child);
      stopRef.current = () => {
        cancelAnimationFrame(raf);
        resize.disconnect();
      };
    },
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [adaptive, preferredSide, context?.triggerRef, forwardedRef],
  );

  const chosen =
    !adaptive || !side || side === preferredSide
      ? preferredPlacement
      : side === "bottom" || side === "top"
        ? [side, align].filter(Boolean).join(" ")
        : side;
  // The side is chosen here: React Aria must not flip it to the other one.
  return { ref, placement: chosen, maxHeight, shouldFlip: adaptive ? false : undefined };
};

type DropdownPopoverProps = React.ComponentProps<typeof Dropdown.Popover>;
type SelectPopoverProps = React.ComponentProps<typeof Select.Popover>;

// AdaptiveDropdownPopover is Dropdown.Popover opening where it has room.
export const AdaptiveDropdownPopover = ({ ref, placement, boundaryElement, maxHeight, shouldFlip, ...props }: DropdownPopoverProps) => {
  const adaptive = useAdaptivePlacement(placement as string | undefined, ref as React.Ref<HTMLElement>);
  return (
    <Dropdown.Popover
      {...props}
      ref={adaptive.ref as any}
      placement={adaptive.placement as DropdownPopoverProps["placement"]}
      maxHeight={maxHeight ?? adaptive.maxHeight}
      shouldFlip={shouldFlip ?? adaptive.shouldFlip}
      boundaryElement={boundaryElement ?? overlayBoundary()}
    />
  );
};

// AdaptiveSelectPopover is Select.Popover opening where it has room.
export const AdaptiveSelectPopover = ({ ref, placement, boundaryElement, maxHeight, shouldFlip, ...props }: SelectPopoverProps) => {
  const adaptive = useAdaptivePlacement(placement as string | undefined, ref as React.Ref<HTMLElement>);
  return (
    <Select.Popover
      {...props}
      ref={adaptive.ref as any}
      placement={adaptive.placement as SelectPopoverProps["placement"]}
      maxHeight={maxHeight ?? adaptive.maxHeight}
      shouldFlip={shouldFlip ?? adaptive.shouldFlip}
      boundaryElement={boundaryElement ?? overlayBoundary()}
    />
  );
};
