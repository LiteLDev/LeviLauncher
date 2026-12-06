import React, { useEffect, useState } from "react";
import { FaBox, FaFolderOpen, FaGlobeAmericas, FaPuzzlePiece, FaTshirt } from "react-icons/fa";
import { LuDownload, LuPackage } from "react-icons/lu";
import { cn } from "@/utils/cn";
import type { ResourceKind } from "@/utils/resourceItem";

const SIZES = {
  // The icons of the mods page's compact rows and of chips.
  sm: { box: "w-7 h-7 rounded-lg", icon: 14 },
  // The icons of the market and management lists.
  md: { box: "w-20 h-20 sm:w-24 sm:h-24 rounded-2xl", icon: 24 },
  // The icon of a detail page.
  lg: { box: "w-32 h-32 rounded-2xl shadow-lg", icon: 36 },
} as const;

export type ResourceIconSize = keyof typeof SIZES;

/** The icon of a kind of resource, shown when it has no image. */
export const ResourceKindIcon: React.FC<{ kind?: ResourceKind | "download"; size: number }> = ({
  kind,
  size,
}) => {
  switch (kind) {
    case "mod":
      return <FaPuzzlePiece size={size} />;
    case "behavior":
      return <FaBox size={size} />;
    case "resource":
      return <FaFolderOpen size={size} />;
    case "skin":
      return <FaTshirt size={size} />;
    case "world":
      return <FaGlobeAmericas size={size} />;
    case "mixed":
      return <LuPackage size={size} />;
    default:
      return <LuDownload size={size} />;
  }
};

/**
 * ResourceIcon is a resource's image: the first of srcs that loads, else
 * the icon of its kind.
 */
export const ResourceIcon: React.FC<{
  srcs: readonly (string | undefined | null)[];
  kind?: ResourceKind | "download";
  size?: ResourceIconSize;
  alt?: string;
  className?: string;
}> = ({ srcs, kind, size = "md", alt = "", className }) => {
  const list = srcs.filter((s): s is string => Boolean(s));
  const listKey = list.join("\n");
  const [index, setIndex] = useState(0);
  useEffect(() => setIndex(0), [listKey]);
  const { box, icon } = SIZES[size];
  const src = list[index];
  if (src) {
    return (
      <img
        src={src}
        alt={alt}
        loading="lazy"
        className={cn(box, "shrink-0 object-cover bg-surface-tertiary shadow-sm", className)}
        onError={() => setIndex((i) => i + 1)}
      />
    );
  }
  return (
    <div
      className={cn(
        box,
        "shrink-0 bg-surface-tertiary shadow-sm flex items-center justify-center text-muted",
        className,
      )}
      aria-hidden={alt ? undefined : true}
      role={alt ? "img" : undefined}
      aria-label={alt || undefined}
    >
      <ResourceKindIcon kind={kind} size={icon} />
    </div>
  );
};
