import React from "react";
import { Button, Checkbox, Spinner, Switch, Tooltip } from "@heroui/react";
import { useTranslation } from "react-i18next";
import { LuDownload, LuFolderOpen } from "react-icons/lu";
import type { ReactNode } from "react";
import type { ResourceItem } from "@/utils/resourceItem";
import { ResourceIcon } from "@/components/resource/ResourceIcon";
import {
  ResourceSourceChip,
  ResourceTags,
  marketStats,
} from "@/components/resource/ResourceItemCard";
import { displayPackageId } from "@/utils/modCatalog";
import { cn } from "@/utils/cn";

export type ModHoverDetails = {
  folders?: string[];
  entry?: string;
  type?: string;
  explicit?: boolean;
};

type Props = {
  item: ResourceItem;
  version: string;
  nextVersion?: string;
  ignored: boolean;
  selected: boolean;
  enabled: boolean;
  busy: boolean;
  active: boolean;
  onSelect: () => void;
  onOpen?: () => void;
  onFolder?: () => void;
  onToggle: (enabled: boolean) => void;
  onUpdate: () => void;
  menu: ReactNode;
  groupDetails?: string;
  hoverDetails?: ModHoverDetails;
};

export function ModListRow({
  item,
  version,
  nextVersion,
  ignored,
  selected,
  enabled,
  busy,
  active,
  onSelect,
  onOpen,
  onFolder,
  onToggle,
  onUpdate,
  menu,
  groupDetails,
  hoverDetails,
}: Props) {
  const { t } = useTranslation();
  const current = (version || "").replace(/^v/i, "");
  const next = nextVersion?.replace(/^v/i, "");
  const name = item.title;
  const detail = item.author?.name
    ? t("moddedcard.by_author", { author: item.author.name })
    : groupDetails;
  const stats = marketStats(t, item);

  const folders = (hoverDetails?.folders || []).filter(Boolean);
  const entry = String(hoverDetails?.entry || "").trim();
  const modType = String(hoverDetails?.type || "").trim();
  const summaryText =
    item.summary &&
    item.summary !== entry &&
    item.summary !== modType
      ? item.summary
      : "";

  const metaRows: Array<{ label: string; value: string }> = [];
  if (item.packageId) {
    metaRows.push({ label: "ID", value: displayPackageId(item.packageId) });
  }
  if (folders.length > 0) {
    metaRows.push({ label: t("file.types.folder"), value: folders.join(", ") });
  }
  if (entry) {
    metaRows.push({ label: t("mods.field_entry"), value: entry });
  }
  if (modType) {
    metaRows.push({ label: t("mods.field_type"), value: modType });
  }

  return (
    <div
      data-testid={groupDetails === undefined ? "mod-card" : "mod-package-card"}
      className={cn(
        "flex shrink-0 items-center gap-3 border-b border-border/60 px-2 py-2.5 last:border-b-0 hover:bg-surface-secondary/50",
        selected && "bg-brand-500/10",
      )}
    >
      <Checkbox
        aria-label={t("common.select_mode") + " " + name}
        isSelected={selected}
        onChange={onSelect}
        className="group"
      >
        <Checkbox.Content>
          <Checkbox.Control>
            <Checkbox.Indicator />
          </Checkbox.Control>
        </Checkbox.Content>
      </Checkbox>
      <Tooltip delay={420} closeDelay={80}>
        <Tooltip.Trigger
          role={onOpen ? "button" : undefined}
          onDoubleClick={onOpen}
          onKeyDown={
            onOpen
              ? (e) => {
                  if (e.key === "Enter") onOpen();
                }
              : undefined
          }
          className={cn(
            "!flex min-w-0 flex-1 items-center gap-3 rounded-lg text-left select-none focus-visible:outline-focus",
            onOpen ? "cursor-pointer" : "cursor-default",
          )}
        >
          <ResourceIcon
            srcs={item.icons}
            kind={item.kind}
            size="sm"
            className="size-9 rounded-lg shadow-none"
          />
          <span className="min-w-0">
            <span className="block truncate text-sm font-medium text-foreground">
              {name}
            </span>
            {(current || next || detail) && (
              <span className="block truncate text-xs leading-5 tabular-nums text-muted">
                {current}
                {next &&
                  (ignored ? (
                    <span className="ml-2">
                      {t("mods.ignored_version")} {next}
                    </span>
                  ) : (
                    <>
                      {current && <span className="mx-2">→</span>}
                      <span className="font-semibold text-foreground">
                        {next}
                      </span>
                    </>
                  ))}
                {detail && (current || next) ? " " : ""}
                {detail}
              </span>
            )}
          </span>
        </Tooltip.Trigger>
        <Tooltip.Content
          placement="bottom start"
          offset={6}
          className="pointer-events-none !animate-none !transition-none !w-[348px] !max-w-[calc(100vw-2rem)] !rounded-2xl border border-border/75 bg-overlay !p-3.5 text-left text-foreground !break-words shadow-xl"
        >
          <div className="flex items-start gap-3">
            <ResourceIcon
              srcs={item.icons}
              kind={item.kind}
              size="sm"
              className="size-10 rounded-xl shadow-sm"
            />
            <div className="min-w-0 flex-1">
              <div className="flex items-center gap-2">
                <span className="min-w-0 flex-1 truncate text-sm font-semibold text-foreground">
                  {name}
                </span>
                <div className="shrink-0">
                  <ResourceSourceChip item={item} />
                </div>
              </div>
              <div className="mt-0.5 flex flex-wrap items-center gap-x-1.5 gap-y-0.5 text-xs text-muted">
                {item.author?.name && (
                  <span className="max-w-36 truncate">{item.author.name}</span>
                )}
                {item.author?.name && (current || next) && (
                  <span className="opacity-40">·</span>
                )}
                {(current || next) && (
                  <span className="tabular-nums">
                    {current}
                    {next &&
                      (ignored ? (
                        <span className="ml-1.5">
                          ({t("mods.ignored_version")} {next})
                        </span>
                      ) : (
                        <>
                          {current && <span className="mx-1">→</span>}
                          <span className="font-semibold text-brand-600 dark:text-brand-400">
                            {next}
                          </span>
                        </>
                      ))}
                  </span>
                )}
                {(item.author?.name || current || next) && (
                  <span className="opacity-40">·</span>
                )}
                <span
                  className={cn(
                    "font-medium",
                    enabled
                      ? "text-brand-600 dark:text-brand-400"
                      : "text-muted",
                  )}
                >
                  {t(enabled ? "mods.toggle_on" : "mods.toggle_off")}
                </span>
                {hoverDetails?.explicit === false && (
                  <>
                    <span className="opacity-40">·</span>
                    <span className="font-medium text-amber-600 dark:text-amber-400">
                      {t("packagespage.dependency")}
                    </span>
                  </>
                )}
              </div>
            </div>
          </div>

          {summaryText && (
            <p className="mt-2.5 line-clamp-3 text-xs leading-relaxed text-muted">
              {summaryText}
            </p>
          )}

          {item.tags.length > 0 && (
            <ResourceTags item={item} max={4} className="mt-2.5" />
          )}

          {(stats.length > 0 || item.license) && (
            <div className="mt-2.5 flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted">
              {stats.map((stat) => (
                <span
                  key={stat.key}
                  className="inline-flex items-center gap-1 tabular-nums"
                >
                  {stat.icon}
                  <span>{stat.value}</span>
                </span>
              ))}
              {item.license && (
                <span className="inline-flex items-center rounded-md bg-surface-secondary px-1.5 py-0.5 font-mono text-[11px] text-muted">
                  {item.license}
                </span>
              )}
            </div>
          )}

          {metaRows.length > 0 && (
            <dl className="mt-2.5 grid grid-cols-[auto_1fr] gap-x-2.5 gap-y-1 border-t border-border/60 pt-2 text-xs">
              {metaRows.map((row) => (
                <React.Fragment key={row.label}>
                  <dt className="shrink-0 text-muted">{row.label}</dt>
                  <dd className="min-w-0 truncate font-mono text-foreground/90">
                    {row.value}
                  </dd>
                </React.Fragment>
              ))}
            </dl>
          )}
        </Tooltip.Content>
      </Tooltip>
      <div className="flex shrink-0 items-center gap-1 text-muted">
        {onFolder && (
          <Tooltip>
            <Button isIconOnly size="sm" variant="ghost" onPress={onFolder}
              aria-label={t("common.open_folder") + " " + name}>
              <LuFolderOpen size={16} />
            </Button>
            <Tooltip.Content>{t("common.open_folder")}</Tooltip.Content>
          </Tooltip>
        )}
        {active ? (
          <span
            role="status"
            className="grid size-8 place-items-center text-brand-foreground"
          >
            <Spinner size="sm" color="current" />
            <span className="sr-only">
              {t("common.updating")} {name}
            </span>
          </span>
        ) : next && !ignored && !busy ? (
          <Button
            isIconOnly
            size="sm"
            variant="ghost"
            aria-label={t("mods.action_update") + " " + name}
            className="text-muted hover:text-foreground"
            onPress={onUpdate}
          >
            <LuDownload size={16} />
          </Button>
        ) : null}
        <Switch
          size="sm"
          isDisabled={busy}
          isSelected={enabled}
          aria-label={t("mods.toggle_label") + " " + name}
          onChange={onToggle}
          className="group"
        >
          <Switch.Content>
            <Switch.Control className="group-data-[selected]:bg-brand-500">
              <Switch.Thumb />
            </Switch.Control>
          </Switch.Content>
        </Switch>
        {menu}
      </div>
    </div>
  );
}
