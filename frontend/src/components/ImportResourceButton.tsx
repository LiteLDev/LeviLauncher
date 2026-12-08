import React from "react";
import { useTranslation } from "react-i18next";
import { Button, Dropdown, Label, toast } from "@heroui/react";
import { AdaptiveDropdownPopover } from "@/components/AdaptivePopover";
import { Dialogs } from "@wailsio/runtime";
import { FiChevronDown, FiUploadCloud } from "react-icons/fi";
import { IMPORT_FILE_PATTERN } from "@/hooks/useResourceImport";
import { COMPONENT_STYLES } from "@/constants/componentStyles";
import { cn } from "@/utils/cn";

const toPaths = (selection: unknown): string[] => {
  if (Array.isArray(selection)) return selection.map(String).filter(Boolean);
  if (typeof selection === "string" && selection) return [selection];
  return [];
};

export type ImportResourceButtonProps = {
  onImport: (paths: string[]) => void | Promise<void>;
  isDisabled?: boolean;
  className?: string;
};

/**
 * The one "Import" button: picks files of any importable kind, or, from its
 * menu, folders (a file dialog cannot pick both on Windows).
 */
export const ImportResourceButton: React.FC<ImportResourceButtonProps> = ({
  onImport,
  isDisabled,
  className,
}) => {
  const { t } = useTranslation();

  const pick = async (folders: boolean) => {
    try {
      const selection = await Dialogs.OpenFile({
        Title: t("common.import_resources"),
        AllowsMultipleSelection: true,
        ...(folders
          ? { CanChooseDirectories: true, CanChooseFiles: false }
          : {
              Filters: [
                { DisplayName: t("import.file_filter"), Pattern: IMPORT_FILE_PATTERN },
                { DisplayName: t("mods.file_filter_all"), Pattern: "*.*" },
              ],
            }),
      });
      const paths = toPaths(selection);
      if (paths.length > 0) await onImport(paths);
    } catch (error) {
      console.error(error);
      toast.danger(t("common.load_failed"));
    }
  };

  const base = cn(
    "bg-brand-500 hover:bg-brand-500 brand-primary-foreground font-medium shadow-sm",
  );

  return (
    <div className={cn("inline-flex items-stretch", className)}>
      <Button
        onPress={() => void pick(false)}
        isDisabled={isDisabled}
        variant="primary"
        className={cn(base, "rounded-l-full rounded-r-none pr-3")}
      >
        <FiUploadCloud />
        {t("common.import_resources")}
      </Button>
      <Dropdown>
        <Button
          isIconOnly
          isDisabled={isDisabled}
          variant="primary"
          aria-label={t("import.more_options")}
          className={cn(base, "rounded-l-none rounded-r-full border-l border-white/20 min-w-0 px-2")}
        >
          <FiChevronDown />
        </Button>
        <AdaptiveDropdownPopover className={COMPONENT_STYLES.dropdown.content}>
          <Dropdown.Menu
            aria-label={t("import.more_options")}
            onAction={(key) => void pick(key === "folders")}
          >
            <Dropdown.Item id="files" textValue={t("import.choose_files")}>
              <Label>{t("import.choose_files")}</Label>
            </Dropdown.Item>
            <Dropdown.Item id="folders" textValue={t("import.choose_folders")}>
              <Label>{t("import.choose_folders")}</Label>
            </Dropdown.Item>
          </Dropdown.Menu>
        </AdaptiveDropdownPopover>
      </Dropdown>
    </div>
  );
};
