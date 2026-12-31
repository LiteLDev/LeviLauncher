import React from "react";
import {
  Button,
  Card,
  Chip,
  Dropdown,
  InputGroup,
  Label,
  TextField,
  Tooltip,
} from "@heroui/react";
import { useTranslation } from "react-i18next";
import {
  FaCheckSquare,
  FaInfoCircle,
  FaSearch,
  FaSortAmountDown,
  FaSortAmountUp,
  FaSync,
  FaTimes,
} from "react-icons/fa";
import { AdaptiveDropdownPopover } from "@/components/AdaptivePopover";
import { COMPONENT_STYLES } from "@/constants/componentStyles";
import { LAYOUT } from "@/constants/layout";
import { cn } from "@/utils/cn";

export const RESOURCE_ACTION_BUTTON_CLASS =
  "h-9 rounded-full bg-surface-secondary text-foreground dark:text-zinc-200 font-medium";

export const RESOURCE_ICON_BUTTON_CLASS =
  "size-9 rounded-full bg-surface-secondary text-foreground dark:text-zinc-200";

export const ResourcePageHeader: React.FC<{
  title: React.ReactNode;
  count?: number;
  hint?: React.ReactNode;
  actions?: React.ReactNode;
}> = ({ title, count, hint, actions }) => (
  <Card className={cn(LAYOUT.LIST_PAGE.HEADER, LAYOUT.GLASS_CARD.BASE)}>
    <Card.Content className="px-5 py-4">
      <div className="flex flex-wrap items-center justify-between gap-x-3 gap-y-2">
        <div className="flex min-w-0 items-center gap-2.5">
          <h1 className="truncate text-2xl font-black tracking-tight text-brand-600 dark:text-brand-500">
            {title}
          </h1>
          {typeof count === "number" && (
            <Chip
              size="sm"
              variant="soft"
              className="h-5 shrink-0 bg-surface-secondary text-xs tabular-nums"
            >
              <Chip.Label>{count}</Chip.Label>
            </Chip>
          )}
          {hint && (
            <Tooltip delay={0}>
              <span
                className="inline-flex shrink-0 items-center text-muted hover:text-foreground transition-colors"
                aria-label={typeof hint === "string" ? hint : undefined}
              >
                <FaInfoCircle size={13} />
              </span>
              <Tooltip.Content>
                {hint}
              </Tooltip.Content>
            </Tooltip>
          )}
        </div>
        {actions && (
          <div className="flex flex-wrap items-center justify-end gap-2">
            {actions}
          </div>
        )}
      </div>
    </Card.Content>
  </Card>
);

export const ResourceSearchInput: React.FC<{
  value: string;
  onChange: (value: string) => void;
  className?: string;
}> = ({ value, onChange, className }) => {
  const { t } = useTranslation();
  return (
    <TextField
      aria-label={t("common.search_placeholder")}
      className={cn(
        "group",
        COMPONENT_STYLES.input.mainWrapper,
        className || "w-36 min-w-0 lg:w-48",
      )}
      value={value}
      onChange={onChange}
    >
      <InputGroup
        className={cn(
          COMPONENT_STYLES.input.inputWrapper,
          COMPONENT_STYLES.input.innerWrapper,
          "h-9 rounded-full",
        )}
      >
        <InputGroup.Prefix>
          <FaSearch size={13} className="text-muted" />
        </InputGroup.Prefix>
        <InputGroup.Input
          placeholder={t("common.search_placeholder")}
          className={cn(COMPONENT_STYLES.input.input, "min-w-0 text-sm")}
        />
        <InputGroup.Suffix>
          {value && (
            <button
              type="button"
              aria-label={t("audit.mods.clear_search")}
              title={t("audit.mods.clear_search")}
              onClick={() => onChange("")}
            >
              <FaTimes />
            </button>
          )}
        </InputGroup.Suffix>
      </InputGroup>
    </TextField>
  );
};

export const ResourceSortDropdown: React.FC<{
  sortKey: "name" | "time";
  sortAsc: boolean;
  onSortKeyChange: (key: "name" | "time") => void;
  onSortAscChange: (asc: boolean) => void;
}> = ({ sortKey, sortAsc, onSortKeyChange, onSortAscChange }) => {
  const { t } = useTranslation();
  return (
    <Dropdown>
      <Button variant="secondary" className={RESOURCE_ACTION_BUTTON_CLASS}>
        {sortAsc ? <FaSortAmountDown /> : <FaSortAmountUp />}
        {sortKey === "name"
          ? (t("filemanager.sort.name") as string)
          : (t("contentpage.sort_time") as string)}
        {" / "}
        {sortAsc ? t("contentpage.sort_asc") : t("contentpage.sort_desc")}
      </Button>
      <AdaptiveDropdownPopover className={COMPONENT_STYLES.dropdown.content}>
        <Dropdown.Menu
          selectionMode="single"
          selectedKeys={new Set([`${sortKey}-${sortAsc ? "asc" : "desc"}`])}
          onSelectionChange={(keys) => {
            const val = Array.from(keys)[0] as string;
            if (!val) return;
            const [k, order] = val.split("-");
            onSortKeyChange(k as "name" | "time");
            onSortAscChange(order === "asc");
          }}
        >
          <Dropdown.Item key="name-asc" id="name-asc" textValue="name-asc">
            <FaSortAmountDown />
            <Label>{t("filemanager.sort.name")}(A-Z)</Label>
            <Dropdown.ItemIndicator />
          </Dropdown.Item>
          <Dropdown.Item key="name-desc" id="name-desc" textValue="name-desc">
            <FaSortAmountUp />
            <Label>{t("filemanager.sort.name")}(Z-A)</Label>
            <Dropdown.ItemIndicator />
          </Dropdown.Item>
          <Dropdown.Item key="time-asc" id="time-asc" textValue="time-asc">
            <FaSortAmountDown />
            <Label>{t("contentpage.sort_old_new")}</Label>
            <Dropdown.ItemIndicator />
          </Dropdown.Item>
          <Dropdown.Item key="time-desc" id="time-desc" textValue="time-desc">
            <FaSortAmountUp />
            <Label>{t("contentpage.sort_new_old")}</Label>
            <Dropdown.ItemIndicator />
          </Dropdown.Item>
        </Dropdown.Menu>
      </AdaptiveDropdownPopover>
    </Dropdown>
  );
};

export const ResourceSelectModeButton: React.FC<{
  active: boolean;
  onPress: () => void;
}> = ({ active, onPress }) => {
  const { t } = useTranslation();
  return (
    <Tooltip>
      <Button
        isIconOnly
        aria-label={t("common.select_mode")}
        aria-pressed={active}
        onPress={onPress}
        variant="secondary"
        className={cn(
          RESOURCE_ICON_BUTTON_CLASS,
          active && "bg-brand-500/15 text-brand-600 dark:text-brand-400",
        )}
      >
        <FaCheckSquare />
      </Button>
      <Tooltip.Content>{t("common.select_mode")}</Tooltip.Content>
    </Tooltip>
  );
};

export const ResourceRefreshButton: React.FC<{
  spinning: boolean;
  isDisabled?: boolean;
  onPress: () => void;
}> = ({ spinning, isDisabled, onPress }) => {
  const { t } = useTranslation();
  return (
    <Tooltip>
      <Button
        isIconOnly
        aria-label={t("common.refresh")}
        onPress={onPress}
        isDisabled={isDisabled}
        variant="secondary"
        className={RESOURCE_ICON_BUTTON_CLASS}
      >
        <FaSync className={spinning ? "animate-spin" : ""} size={16} />
      </Button>
      <Tooltip.Content>{t("common.refresh") as string}</Tooltip.Content>
    </Tooltip>
  );
};
