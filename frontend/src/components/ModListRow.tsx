import { Button, Checkbox, Spinner, Switch, Tooltip } from "@heroui/react";
import { useTranslation } from "react-i18next";
import { LuDownload, LuFolderOpen } from "react-icons/lu";
import type { ReactNode } from "react";
import type { ResourceItem } from "@/utils/resourceItem";
import { ResourceIcon } from "@/components/resource/ResourceIcon";
import { cn } from "@/utils/cn";

type Props = {
  item: Pick<ResourceItem, "title" | "icons" | "kind" | "summary" | "author">;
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
}: Props) {
  const { t } = useTranslation();
  const current = (version || "").replace(/^v/i, "");
  const next = nextVersion?.replace(/^v/i, "");
  const name = item.title;
  const hint = [name, item.author?.name, groupDetails, item.summary]
    .filter(Boolean)
    .join("\n");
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
      <div
        onDoubleClick={onOpen}
        onKeyDown={
          onOpen
            ? (e) => {
                if (e.key === "Enter") onOpen();
              }
            : undefined
        }
        tabIndex={onOpen ? 0 : undefined}
        title={hint}
        className={cn(
          "flex min-w-0 flex-1 items-center gap-3 rounded-lg text-left select-none focus-visible:outline-focus",
          onOpen && "cursor-pointer",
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
          {(current || next || groupDetails) && (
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
              {groupDetails && <span className="ml-2">{groupDetails}</span>}
            </span>
          )}
        </span>
      </div>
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
