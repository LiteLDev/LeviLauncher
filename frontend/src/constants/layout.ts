// [@media(max-height:560px)] is a short window (a 640x480 screen, whose
// work area is about 440 tall): there, pages whose header stays fixed while
// only their list scrolls scroll as a whole instead, so the list keeps a
// usable height. (Written out in full: Tailwind only finds whole classes.)
export const LAYOUT = {
  PAGE: {
    CONTAINER:
      "w-full max-w-full mx-auto px-4 pb-4 pt-[var(--content-pt)] h-full flex flex-col gap-4 overflow-y-auto overflow-x-hidden",
    ANIMATION: {
      initial: { opacity: 0, y: 8 },
      animate: { opacity: 1, y: 0 },
      transition: { duration: 0.25 },
    },
  },
  GLASS_CARD: {
    BASE: "launcher-glass border border-black/5 dark:border-white/10 shadow-sm bg-surface/85 rounded-4xl",
    HEADER: "p-6 block border-b border-border dark:border-white/10",
    BODY: "flex flex-col gap-4 p-4",
  },
  CATALOG: {
    PAGE: "min-h-0 !overflow-hidden gap-3 [@media(max-height:560px)]:!overflow-y-auto [@media(max-height:560px)]:[&>*]:shrink-0",
    // RESULTS_CARD is the card around the results.
    RESULTS_CARD: "flex-1 min-h-0 overflow-hidden [@media(max-height:560px)]:flex-none [@media(max-height:560px)]:overflow-visible",
    HEADER_BODY: "p-4 min-[1200px]:p-6 flex flex-col gap-3",
    HEADER_ROW: "flex min-w-0 flex-wrap items-center gap-3",
    SEARCH_ROW: "flex min-w-0 flex-[1_1_30rem] flex-wrap items-center gap-2 [&>.button]:shrink-0",
    FILTERS: "grid grid-cols-2 min-[900px]:grid-cols-4 gap-3 [&>*]:min-w-0",
    RESULTS_BODY: "p-0 min-h-0 flex-1 overflow-hidden flex flex-col [@media(max-height:560px)]:flex-none [@media(max-height:560px)]:overflow-visible",
    RESULTS_SCROLL: "min-h-0 flex-1 overflow-y-auto overflow-x-hidden p-3 min-[1200px]:p-4 relative [@media(max-height:560px)]:flex-none [@media(max-height:560px)]:overflow-visible",
    FOOTER: "flex shrink-0 justify-center px-4 py-2 border-t border-border dark:border-white/5 bg-surface/50 launcher-material-panel",
  },
  // HOME_CARD_HEADER is the header of a card of the home page: one height
  // for all, with or without a button, so the cards line up; its content
  // starts 24px in, as in the launch card above (and as the rows below:
  // HOME_CARD_LIST's 16px plus the rows' 8px).
  HOME_CARD_HEADER:
    "h-14 shrink-0 px-6 py-0 border-b border-border dark:border-white/5 flex justify-between items-center",
  // HOME_CARD_LIST is the list of a card of the home page: it fills the
  // card; side by side it scrolls (without a scroll bar) when its rows need
  // more room, stacked it shows its first three rows and does not scroll.
  HOME_CARD_LIST:
    "absolute inset-0 px-4 py-3 flex flex-col gap-2 overflow-hidden home-row:overflow-y-auto [scrollbar-width:none] [&::-webkit-scrollbar]:hidden",
  /** List pages whose header card stays fixed while only the list scrolls. */
  LIST_PAGE: {
    PAGE: "min-h-0 !overflow-hidden [@media(max-height:560px)]:!overflow-y-auto [@media(max-height:560px)]:[&>*]:shrink-0",
    HEADER: "shrink-0",
    SCROLL: "min-h-0 flex-1 overflow-y-auto overflow-x-hidden custom-scrollbar flex flex-col gap-4 p-1 [@media(max-height:560px)]:flex-none [@media(max-height:560px)]:overflow-visible",
    FOOTER: "flex shrink-0 justify-center",
    // A list page whose filters above the list are tall or can grow (a
    // warning banner) uses OPEN_PAGE in place of PAGE, and wraps its list in
    // BODY: the list then keeps at least 15rem, and the page scrolls when the
    // window is too short for that, instead of squeezing the list to nothing.
    OPEN_PAGE: "min-h-0 [@media(max-height:560px)]:[&>*]:shrink-0",
    BODY: "flex-1 min-h-60 overflow-hidden flex flex-col [@media(max-height:560px)]:flex-none [@media(max-height:560px)]:min-h-0 [@media(max-height:560px)]:overflow-visible",
  },
  NAVBAR_BG: "launcher-chrome bg-surface/85 backdrop-blur-sm",
};
