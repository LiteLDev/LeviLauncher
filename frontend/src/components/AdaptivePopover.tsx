import React from "react";
import { Dropdown, Select } from "@heroui/react";
import { PopoverContext, useSlottedContext } from "react-aria-components";
import { chooseSide, overlayBoundary, type Side } from "@/components/OverlayBoundary";

// The popovers of dropdowns and selects open on the side of their trigger
// with room for them, measured each time they open, and stay below the title
// bar: on a small window a menu that has no room below opens above, to the
// right or to the left instead of being cut short.

const SIDES = new Set(["bottom", "top", "right", "left"]);

// naturalSize is the size of an opened popover's content, before any
// height limit: its own height plus what its scrolling parts hide.
const naturalSize = (node: HTMLElement) => {
  const rect = node.getBoundingClientRect();
  let hidden = 0;
  for (const el of node.querySelectorAll<HTMLElement>("*")) {
    if (/auto|scroll/.test(getComputedStyle(el).overflowY)) {
      hidden = Math.max(hidden, el.scrollHeight - el.clientHeight);
    }
  }
  return { width: rect.width, height: Math.max(rect.height, node.scrollHeight) + hidden };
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
        setSide(
          chooseSide(trigger.getBoundingClientRect(), area, size.width, size.height, preferredSide as Side),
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
  return { ref, placement: chosen };
};

type DropdownPopoverProps = React.ComponentProps<typeof Dropdown.Popover>;
type SelectPopoverProps = React.ComponentProps<typeof Select.Popover>;

// AdaptiveDropdownPopover is Dropdown.Popover opening where it has room.
export const AdaptiveDropdownPopover = ({ ref, placement, boundaryElement, ...props }: DropdownPopoverProps) => {
  const adaptive = useAdaptivePlacement(placement as string | undefined, ref as React.Ref<HTMLElement>);
  return (
    <Dropdown.Popover
      {...props}
      ref={adaptive.ref as any}
      placement={adaptive.placement as DropdownPopoverProps["placement"]}
      boundaryElement={boundaryElement ?? overlayBoundary()}
    />
  );
};

// AdaptiveSelectPopover is Select.Popover opening where it has room.
export const AdaptiveSelectPopover = ({ ref, placement, boundaryElement, ...props }: SelectPopoverProps) => {
  const adaptive = useAdaptivePlacement(placement as string | undefined, ref as React.Ref<HTMLElement>);
  return (
    <Select.Popover
      {...props}
      ref={adaptive.ref as any}
      placement={adaptive.placement as SelectPopoverProps["placement"]}
      boundaryElement={boundaryElement ?? overlayBoundary()}
    />
  );
};
