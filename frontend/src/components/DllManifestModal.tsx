import React from "react";
import { useTranslation } from "react-i18next";
import {
  FieldError,
  Input,
  Label,
  ListBox,
  Select,
  TextField,
} from "@heroui/react";
import { FaPuzzlePiece } from "react-icons/fa6";
import * as types from "bindings/github.com/liteldev/LeviLauncher/internal/types/models";
import { UnifiedModal } from "@/components/UnifiedModal";
import { ModalDescription } from "@/components/ModalPrimitives";
import { AdaptiveSelectPopover } from "@/components/AdaptivePopover";
import { COMPONENT_STYLES } from "@/constants/componentStyles";
import { cn } from "@/utils/cn";

/** The mod types a .dll can be: loaded early by the launcher, or by LeviLamina. */
export const DLL_MOD_TYPES = ["preload-native", "native"] as const;

const VERSION_PATTERN = /^\d+\.\d+\.\d+(?:[-+][0-9A-Za-z.-]+)?$/;

/** The name is one folder under mods, as the backend requires. */
export const dllNameError = (name: string): string => {
  const trimmed = name.trim();
  if (!trimmed) return "import.dll.name_required";
  if (trimmed === "." || trimmed === ".." || /[\\/:<>"|?*]/.test(trimmed)) {
    return "import.dll.name_invalid";
  }
  return "";
};

export const dllVersionError = (version: string): string =>
  VERSION_PATTERN.test(version.trim()) ? "" : "import.dll.version_invalid";

const baseName = (fileName: string) => fileName.replace(/\.[^./\\]+$/, "");

export type DllManifestModalProps = {
  /** The .dll being imported; null when the modal is closed. */
  fileName: string | null;
  onSubmit: (manifest: types.ModManifestJson) => void;
  onCancel: () => void;
};

/**
 * Fills in the manifest.json of a .dll mod field by field, with a live
 * preview of the file that will be written.
 */
export const DllManifestModal: React.FC<DllManifestModalProps> = ({
  fileName,
  onSubmit,
  onCancel,
}) => {
  const { t } = useTranslation();
  const [name, setName] = React.useState("");
  const [version, setVersion] = React.useState("0.0.0");
  const [type, setType] = React.useState<string>(DLL_MOD_TYPES[0]);
  const [author, setAuthor] = React.useState("");

  React.useEffect(() => {
    if (fileName === null) return;
    setName(baseName(fileName));
    setVersion("0.0.0");
    setType(DLL_MOD_TYPES[0]);
    setAuthor("");
  }, [fileName]);

  const nameError = dllNameError(name);
  const versionError = dllVersionError(version);
  const manifest = React.useMemo(() => {
    const m: Record<string, string> = {
      name: name.trim(),
      entry: fileName ?? "",
      version: version.trim(),
      type,
    };
    if (author.trim()) m.author = author.trim();
    return m;
  }, [name, fileName, version, type, author]);

  const inputClass = cn(
    COMPONENT_STYLES.input.inputWrapper,
    COMPONENT_STYLES.input.input,
    "min-h-8 text-sm",
  );

  return (
    <UnifiedModal
      size="wide"
      isOpen={fileName !== null}
      onOpenChange={(open) => {
        if (!open) onCancel();
      }}
      title={t("import.dll.title")}
      type="primary"
      icon={<FaPuzzlePiece className="w-6 h-6" />}
      onConfirm={() => {
        if (nameError || versionError) return;
        onSubmit(
          new types.ModManifestJson({
            name: manifest.name,
            entry: manifest.entry,
            version: manifest.version,
            type: manifest.type,
            author: author.trim(),
          }),
        );
      }}
      onCancel={onCancel}
      showCancelButton
      confirmText={t("common.confirm")}
      cancelText={t("common.cancel")}
      confirmButtonProps={{ isDisabled: Boolean(nameError || versionError) }}
    >
      <div className="flex flex-col gap-4">
        <ModalDescription>{t("import.dll.description")}</ModalDescription>
        <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
          <div className="flex flex-col gap-3">
            <TextField
              isRequired
              isInvalid={Boolean(nameError)}
              className={cn("group", COMPONENT_STYLES.input.mainWrapper)}
              value={name}
              onChange={setName}
            >
              <Label className={COMPONENT_STYLES.input.label}>
                {t("import.dll.name")}
              </Label>
              <Input autoFocus className={inputClass} />
              <FieldError>{nameError ? t(nameError) : null}</FieldError>
            </TextField>
            <TextField
              isRequired
              isInvalid={Boolean(versionError)}
              className={cn("group", COMPONENT_STYLES.input.mainWrapper)}
              value={version}
              onChange={setVersion}
            >
              <Label className={COMPONENT_STYLES.input.label}>
                {t("import.dll.version")}
              </Label>
              <Input placeholder="1.0.0" className={inputClass} />
              <FieldError>{versionError ? t(versionError) : null}</FieldError>
            </TextField>
            <Select
              className="flex flex-col gap-1"
              value={type}
              onChange={(key) => {
                if (key) setType(String(key));
              }}
            >
              <Label className={COMPONENT_STYLES.input.label}>
                {t("import.dll.type")}
              </Label>
              <Select.Trigger className={cn(COMPONENT_STYLES.select.trigger, "min-h-8 text-sm")}>
                <Select.Value />
                <Select.Indicator />
              </Select.Trigger>
              <AdaptiveSelectPopover className={COMPONENT_STYLES.select.popoverContent}>
                <ListBox className={COMPONENT_STYLES.select.listbox}>
                  {DLL_MOD_TYPES.map((value) => (
                    <ListBox.Item key={value} id={value} textValue={value}>
                      <div className="flex flex-col">
                        <Label className="font-mono">{value}</Label>
                        <span className="text-xs text-muted">
                          {t(`import.dll.type_${value.replace("-", "_")}`)}
                        </span>
                      </div>
                      <ListBox.ItemIndicator />
                    </ListBox.Item>
                  ))}
                </ListBox>
              </AdaptiveSelectPopover>
            </Select>
            <TextField
              className={cn("group", COMPONENT_STYLES.input.mainWrapper)}
              value={author}
              onChange={setAuthor}
            >
              <Label className={COMPONENT_STYLES.input.label}>
                {t("import.dll.author")}
              </Label>
              <Input placeholder={t("import.dll.author_placeholder")} className={inputClass} />
            </TextField>
            <TextField
              isReadOnly
              className={cn("group", COMPONENT_STYLES.input.mainWrapper)}
              value={fileName ?? ""}
            >
              <Label className={COMPONENT_STYLES.input.label}>
                {t("import.dll.entry")}
              </Label>
              <Input className={cn(inputClass, "font-mono text-muted")} />
            </TextField>
          </div>
          <div className="flex min-w-0 flex-col gap-1">
            <span className={COMPONENT_STYLES.input.label}>
              {t("import.dll.preview")}
            </span>
            <pre
              aria-live="polite"
              className="flex-1 overflow-auto rounded-xl border border-border bg-surface-secondary p-3 font-mono text-xs leading-relaxed text-foreground"
            >
              {JSON.stringify(manifest, null, 2)}
            </pre>
          </div>
        </div>
      </div>
    </UnifiedModal>
  );
};
