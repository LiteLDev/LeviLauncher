import React from "react";
import { Tabs } from "@heroui/react";

// BalancedTabList is Tabs.List whose tabs never wrap their labels: they sit
// in equal columns as wide as the widest tab, on one row when it fits, else
// on as few rows as needed with the tabs spread evenly over them (8 tabs on
// two rows are 4 and 4), so the columns line up.

const GAP = 4;

// naturalWidth is a tab's width with its label on one line.
const naturalWidth = (tab: HTMLElement) => {
  const previous = tab.style.width;
  tab.style.width = "max-content";
  const width = tab.getBoundingClientRect().width;
  tab.style.width = previous;
  return Math.ceil(width);
};

// columnsFor is the number of columns for count tabs at most tabWidth wide
// in a row inner wide: the fewest rows, then the tabs spread evenly.
export const columnsFor = (count: number, tabWidth: number, inner: number) => {
  if (count <= 0 || tabWidth <= 0 || inner <= 0) return count || 1;
  const fit = Math.max(1, Math.floor((inner + GAP) / (tabWidth + GAP)));
  const rows = Math.ceil(count / fit);
  return Math.ceil(count / rows);
};

type TabListProps = React.ComponentProps<typeof Tabs.List>;

export const BalancedTabList = ({ ref, style, className, ...props }: TabListProps) => {
  const listRef = React.useRef<HTMLElement | null>(null);
  const [columns, setColumns] = React.useState<number | null>(null);

  React.useLayoutEffect(() => {
    const list = listRef.current;
    if (!list) return;
    const measure = () => {
      const tabs = Array.from(list.querySelectorAll<HTMLElement>('[role="tab"]'));
      if (tabs.length === 0) return;
      // The visible width: the tab list's container scrolls sideways, so the
      // list itself may be wider than what shows.
      const box = (list.closest(".tabs__list-container") as HTMLElement | null) ?? list;
      const cs = getComputedStyle(list);
      const inner =
        box.clientWidth - parseFloat(cs.paddingLeft || "0") - parseFloat(cs.paddingRight || "0");
      const widest = Math.max(...tabs.map(naturalWidth));
      setColumns(columnsFor(tabs.length, widest, inner));
    };
    measure();
    const resize = new ResizeObserver(measure);
    resize.observe(list);
    const box = list.closest(".tabs__list-container");
    if (box) resize.observe(box);
    // Labels change with the language.
    const mutation = new MutationObserver(measure);
    mutation.observe(list, { subtree: true, childList: true, characterData: true });
    return () => {
      resize.disconnect();
      mutation.disconnect();
    };
  }, []);

  const setRef = React.useCallback(
    (node: HTMLElement | null) => {
      listRef.current = node;
      if (typeof ref === "function") ref(node as any);
      else if (ref) (ref as React.MutableRefObject<HTMLElement | null>).current = node;
    },
    [ref],
  );

  return (
    <Tabs.List
      {...props}
      ref={setRef as any}
      className={[className, "[&_[role=tab]]:whitespace-nowrap [&_[role=tab]]:min-w-0"]
        .filter(Boolean)
        .join(" ")}
      style={{
        ...(style as React.CSSProperties),
        ...(columns
          ? {
              display: "grid",
              width: "100%",
              gridTemplateColumns: `repeat(${columns}, minmax(0, 1fr))`,
              gap: GAP,
            }
          : null),
      }}
    />
  );
};
