import { System, Window } from "@wailsio/runtime";
import { useEffect } from "react";

// The Windows defaults for a double-click.
const DOUBLE_CLICK_MS = 500;
const DOUBLE_CLICK_PX = 4;

// The property is inherited, so this is the area Wails drags the window by:
// the bar and its labels, but not its buttons and links.
const isDragRegion = (target: EventTarget | null) =>
  target instanceof Element &&
  getComputedStyle(target).getPropertyValue("--wails-draggable").trim() ===
    "drag";

/**
 * Double-clicking a window drag region maximizes or restores the window, as a
 * native title bar does. Wails handles this itself on macOS only.
 *
 * Like Windows, this acts on the second press. The dblclick event would come
 * too late: Wails starts a drag, which swallows it, as soon as the pointer
 * moves by a pixel during that press.
 */
export const useTitleBarDoubleClick = (disabled: boolean) => {
  useEffect(() => {
    if (disabled || System.IsMac()) return;
    let first: PointerEvent | undefined;
    const onPointerDown = (event: PointerEvent) => {
      const previous = first;
      first = undefined;
      if (event.button !== 0 || !isDragRegion(event.target)) return;
      if (
        !previous ||
        event.timeStamp - previous.timeStamp > DOUBLE_CLICK_MS ||
        // Screen coordinates: the window follows the pointer during a drag.
        Math.abs(event.screenX - previous.screenX) > DOUBLE_CLICK_PX ||
        Math.abs(event.screenY - previous.screenY) > DOUBLE_CLICK_PX
      ) {
        first = event;
        return;
      }
      // Without the mouse events of this press Wails cannot start a drag.
      event.preventDefault();
      void Window.ToggleMaximise().catch((error) => {
        console.warn("Failed to toggle window maximization", error);
      });
    };
    window.addEventListener("pointerdown", onPointerDown);
    return () => window.removeEventListener("pointerdown", onPointerDown);
  }, [disabled]);
};
