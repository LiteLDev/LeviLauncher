import React from "react";

// The area popovers may use: the window below the title bar (TopBar, 56px
// tall). On short windows a popover that opens upward would otherwise cover
// the title bar and the window controls.
const OVERLAY_BOUNDARY_ID = "launcher-overlay-boundary";

export const OverlayBoundary: React.FC = () => (
  <div
    id={OVERLAY_BOUNDARY_ID}
    aria-hidden="true"
    className="pointer-events-none fixed inset-x-0 top-14 bottom-0 -z-10"
  />
);

// overlayBoundary is the element to pass as a popover's boundaryElement;
// undefined (the whole window) before the app has rendered it.
export const overlayBoundary = (): Element | undefined =>
  document.getElementById(OVERLAY_BOUNDARY_ID) ?? undefined;

export type Side = "bottom" | "top" | "right" | "left";
const OPPOSITE: Record<Side, Side> = { bottom: "top", top: "bottom", right: "left", left: "right" };

// sideOrder is the order the sides are tried in: the preferred side, its
// opposite, then the others (below before above, right before left).
const sideOrder = (preferred: Side): Side[] => {
  const first = [preferred, OPPOSITE[preferred]];
  return [...first, ...(["bottom", "top", "right", "left"] as Side[]).filter((s) => !first.includes(s))];
};

// chooseSide picks where a popover of width x height opens next to trigger
// within area: the first side (preferred first) as wide as it with at least
// minHeight of room (a list scrolls the rest), else the side as wide as it
// with the most height, else the side with the most room for it. gap is the
// space between the trigger and the popover, padding the space kept from the
// area's edges.
export const chooseSide = (
  trigger: { top: number; bottom: number; left: number; right: number },
  area: { top: number; bottom: number; left: number; right: number },
  width: number,
  height: number,
  preferred: Side = "bottom",
  minHeight = height,
  gap = 8,
  padding = 12,
): Side => {
  const SIDES = sideOrder(preferred);
  const along = {
    bottom: area.bottom - trigger.bottom - gap - padding,
    top: trigger.top - area.top - gap - padding,
    right: area.right - trigger.right - gap - padding,
    left: trigger.left - area.left - gap - padding,
  };
  const across = {
    vertical: area.right - area.left - 2 * padding,
    horizontal: area.bottom - area.top - 2 * padding,
  };
  const room = (side: Side) =>
    side === "bottom" || side === "top"
      ? { w: across.vertical, h: along[side] }
      : { w: along[side], h: across.horizontal };
  const fit = SIDES.find((side) => {
    const r = room(side);
    return r.w >= width && r.h >= Math.min(minHeight, height);
  });
  if (fit) return fit;
  // A popover too tall for every side scrolls, but one cut across its width
  // hides its content (a long select list opened to the left loses its
  // labels): among the sides as wide as the popover, the tallest.
  const wide = SIDES.filter((side) => room(side).w >= width);
  if (wide.length > 0) {
    const tall = (side: Side) => Math.max(0, Math.min(room(side).h, height));
    return wide.reduce((best, side) => (tall(side) > tall(best) ? side : best), wide[0]);
  }
  // Most of the popover shown: the largest visible part of width x height.
  const shown = (side: Side) => {
    const r = room(side);
    return Math.max(0, Math.min(r.w, width)) * Math.max(0, Math.min(r.h, height));
  };
  return SIDES.reduce((best, side) => (shown(side) > shown(best) ? side : best), SIDES[0]);
};
