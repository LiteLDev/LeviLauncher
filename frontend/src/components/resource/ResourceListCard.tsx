import React from "react";
import { Skeleton } from "@heroui/react";
import { motion } from "framer-motion";
import { Link } from "react-router-dom";
import { cn } from "@/utils/cn";

/** The frame of a list card of the resource markets and management pages. */
export const RESOURCE_CARD_CLASS =
  "w-full p-4 bg-surface/50 dark:bg-surface/5 hover:bg-surface-secondary/50 dark:hover:bg-surface/10 transition-all rounded-2xl flex gap-4 group shadow-sm hover:shadow-md border border-border dark:border-white/5 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus";

/** The muted tag chips of the list cards. */
export const RESOURCE_TAG_CHIP_CLASS =
  "h-5 text-[10px] bg-surface-secondary text-muted dark:text-zinc-400 group-hover:bg-surface-tertiary dark:group-hover:bg-surface-tertiary transition-colors";

export type ResourceStat = {
  key: string;
  icon: React.ReactNode;
  value: React.ReactNode;
  title: string;
};

/** The author of a card: plain text, or a link-like span that opens url. */
export type ResourceAuthor = {
  label: React.ReactNode;
  title?: string;
  onOpen?: () => void;
};

type Props = {
  /** The page it links to (the market lists): the card is a link. */
  to?: string;
  onLinkClick?: (e: React.MouseEvent) => void;
  /** Opens its details (the management lists): the card is clickable, its title a button. */
  onOpen?: () => void;
  ariaLabel?: string;
  icon: React.ReactNode;
  /** Shown left of the icon, e.g. a selection check box. */
  leading?: React.ReactNode;
  title: React.ReactNode;
  subtitle?: React.ReactNode;
  author?: ResourceAuthor;
  description?: React.ReactNode;
  stats?: ResourceStat[];
  tags?: React.ReactNode;
  /** Chips next to the title. */
  badges?: React.ReactNode;
  /** Controls on the right; clicks there do not open the card. */
  actions?: React.ReactNode;
  /** Shown under the card's body, e.g. the members of a package. */
  footer?: React.ReactNode;
  selected?: boolean;
  className?: string;
  testId?: string;
};

const stop = (e: React.SyntheticEvent) => e.stopPropagation();

/**
 * ResourceListCard is a resource of a list, as the resource markets show
 * them: its icon, title and author, a two-line description, statistics and
 * tags; the management pages add their selection, badges and actions.
 */
export const ResourceListCard: React.FC<Props> = ({
  to,
  onLinkClick,
  onOpen,
  ariaLabel,
  icon,
  leading,
  title,
  subtitle,
  author,
  description,
  stats,
  tags,
  badges,
  actions,
  footer,
  selected,
  className,
  testId,
}) => {
  const body = (
    <>
      {leading ? (
        <div className="shrink-0 self-center" onClick={stop}>
          {leading}
        </div>
      ) : null}
      <div className="shrink-0">{icon}</div>
      <div className="flex flex-col flex-1 min-w-0 gap-1">
        <div className="flex items-baseline gap-2 min-w-0">
          <h3 className="text-base sm:text-lg font-bold text-foreground truncate">
            {onOpen && !to ? (
              // The card opens on a click anywhere; its title is the
              // control keyboards and assistive technology reach.
              <button
                type="button"
                className="max-w-full truncate text-left hover:underline rounded focus-visible:outline-2 focus-visible:outline-focus"
                onClick={(e) => {
                  e.stopPropagation();
                  onOpen();
                }}
              >
                {title}
              </button>
            ) : (
              title
            )}
          </h3>
          {author ? (
            <span className="text-xs sm:text-sm text-muted dark:text-zinc-400 truncate">
              <span aria-hidden="true">|</span>{" "}
              {author.onOpen ? (
                // A span: the card is a link or clickable already.
                <span
                  role="link"
                  tabIndex={-1}
                  className="hover:text-brand-600 dark:hover:text-brand-500 hover:underline"
                  title={author.title}
                  onClick={(e) => {
                    e.preventDefault();
                    e.stopPropagation();
                    author.onOpen?.();
                  }}
                >
                  {author.label}
                </span>
              ) : (
                author.label
              )}
            </span>
          ) : null}
          {badges ? <div className="flex shrink-0 items-center gap-1 self-center">{badges}</div> : null}
        </div>
        {subtitle ? (
          <div className="text-xs text-muted dark:text-zinc-400 truncate -mt-0.5">{subtitle}</div>
        ) : null}
        <div className="text-xs sm:text-sm text-muted dark:text-zinc-400 line-clamp-2 w-full">
          {description}
        </div>
        {stats && stats.length > 0 ? (
          <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-muted mt-1">
            {stats.map((s) => (
              <div key={s.key} className="flex items-center gap-1" title={s.title}>
                {s.icon}
                <span>{s.value}</span>
              </div>
            ))}
          </div>
        ) : null}
        {tags}
        {footer ? (
          <div onClick={stop} className="mt-2">
            {footer}
          </div>
        ) : null}
      </div>
      {actions ? (
        <div className="shrink-0 flex items-start gap-1" onClick={stop}>
          {actions}
        </div>
      ) : null}
    </>
  );

  const classes = cn(
    RESOURCE_CARD_CLASS,
    (to || onOpen) && "cursor-pointer",
    selected && "ring-2 ring-accent bg-accent/5",
    className,
  );
  return (
    <motion.div
      initial={{ opacity: 0 }}
      animate={{ opacity: 1 }}
      transition={{ duration: 0.2 }}
      data-testid={testId}
    >
      {to ? (
        <Link className={classes} to={to} aria-label={ariaLabel} onClick={onLinkClick}>
          {body}
        </Link>
      ) : (
        <div className={classes} onClick={onOpen}>
          {body}
        </div>
      )}
    </motion.div>
  );
};

/** ResourceListSkeleton is a list of cards while they load. */
export const ResourceListSkeleton: React.FC<{ count?: number }> = ({ count = 5 }) => (
  <>
    {Array.from({ length: count }, (_, index) => (
      <div key={index} className="w-full flex items-center gap-3 p-3">
        <div>
          <Skeleton className="flex rounded-lg w-20 h-20 sm:w-24 sm:h-24" />
        </div>
        <div className="w-full flex flex-col gap-2">
          <Skeleton className="h-3 w-3/5 rounded-lg" />
          <Skeleton className="h-3 w-4/5 rounded-lg" />
          <div className="flex gap-2 pt-2">
            <Skeleton className="h-2 w-1/4 rounded-lg" />
            <Skeleton className="h-2 w-1/4 rounded-lg" />
          </div>
        </div>
      </div>
    ))}
  </>
);
