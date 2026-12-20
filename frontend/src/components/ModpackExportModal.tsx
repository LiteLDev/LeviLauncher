import React from "react";
import { useTranslation } from "react-i18next";
import {
  Checkbox,
  Chip,
  FieldError,
  Input,
  Label,
  ListBox,
  Select,
  Spinner,
  TextArea,
  TextField,
  toast,
} from "@heroui/react";
import { Dialogs, Events } from "@wailsio/runtime";
import { FaBoxOpen } from "react-icons/fa6";
import {
  ExportModpack,
  PlanModpackExport,
} from "bindings/github.com/liteldev/LeviLauncher/internal/app/versionservice";
import * as types from "bindings/github.com/liteldev/LeviLauncher/internal/types/models";
import { UnifiedModal } from "@/components/UnifiedModal";
import { ModalDescription, ModalNotice } from "@/components/ModalPrimitives";
import { AdaptiveSelectPopover } from "@/components/AdaptivePopover";
import { COMPONENT_STYLES } from "@/constants/componentStyles";
import { cn } from "@/utils/cn";
import { renderMcText } from "@/utils/mcformat";
import { formatBytes } from "@/utils/formatting";
import {
  defaultModpackId,
  groupModpackItems,
  isModpackItemIncluded,
  isValidModpackId,
  isValidModpackVersion,
  modpackExportSize,
  modpackFileName,
  type ModpackItem,
} from "@/utils/modpackExport";

const EVENT_MODPACK_EXPORT_PROGRESS = "modpack.export.progress";

export type ModpackExportModalProps = {
  isOpen: boolean;
  instanceName: string;
  onClose: () => void;
};

/**
 * "Share as modpack": previews what exporting the instance shares, with the
 * package metadata, and writes the .mcmodpack file where the user saves it.
 */
export const ModpackExportModal: React.FC<ModpackExportModalProps> = ({
  isOpen,
  instanceName,
  onClose,
}) => {
  const { t } = useTranslation();
  const [plan, setPlan] = React.useState<types.ModpackExportPlan | null>(null);
  const [loading, setLoading] = React.useState(false);
  const [player, setPlayer] = React.useState("");
  const [excluded, setExcluded] = React.useState<Set<string>>(new Set());
  const [name, setName] = React.useState("");
  const [id, setId] = React.useState("");
  const [version, setVersion] = React.useState("1.0.0");
  const [description, setDescription] = React.useState("");
  const [exporting, setExporting] = React.useState(false);
  const [progress, setProgress] = React.useState<{ done: number; total: number } | null>(null);
  const [error, setError] = React.useState("");

  const load = React.useCallback(
    async (forPlayer: string) => {
      setLoading(true);
      setError("");
      try {
        const next = await PlanModpackExport(instanceName, forPlayer);
        setPlan(next);
        if (next?.errorCode) setError(next.errorCode);
        else setPlayer(next?.player || "");
      } catch (e) {
        setError(String(e));
      } finally {
        setLoading(false);
      }
    },
    [instanceName],
  );

  React.useEffect(() => {
    if (!isOpen || !instanceName) return;
    setExcluded(new Set());
    setName(instanceName);
    setId(defaultModpackId(instanceName));
    setVersion("1.0.0");
    setDescription("");
    setProgress(null);
    void load("");
  }, [isOpen, instanceName, load]);

  React.useEffect(() => {
    if (!isOpen) return;
    const off = Events.On(EVENT_MODPACK_EXPORT_PROGRESS, (event: any) => {
      const data = event?.data ?? event;
      if (data?.name !== instanceName) return;
      setProgress({ done: Number(data.done) || 0, total: Number(data.total) || 0 });
    });
    return () => off();
  }, [isOpen, instanceName]);

  const items = (plan?.items || []) as ModpackItem[];
  const groups = groupModpackItems(items);
  const size = modpackExportSize(items, excluded);
  const idError = isValidModpackId(id) ? "" : "modpack.export.id_invalid";
  const versionError = isValidModpackVersion(version) ? "" : "modpack.export.version_invalid";
  const nameError = name.trim() ? "" : "modpack.export.name_required";
  const blocked = Boolean(idError || versionError || nameError || !plan || plan.errorCode || loading);

  const toggle = (item: ModpackItem, selected: boolean) =>
    setExcluded((prev) => {
      const next = new Set(prev);
      if (selected) next.delete(item.id);
      else next.add(item.id);
      return next;
    });

  const doExport = async () => {
    if (blocked || exporting) return;
    let output = "";
    try {
      output = String(
        (await Dialogs.SaveFile({
          Title: t("modpack.export.save_title"),
          Filename: modpackFileName(name, version),
          CanCreateDirectories: true,
          Filters: [{ DisplayName: t("modpack.export.file_filter"), Pattern: "*.mcmodpack" }],
        })) || "",
      );
    } catch {
      return;
    }
    if (!output) return;
    setExporting(true);
    setError("");
    setProgress(null);
    try {
      const result = await ExportModpack(
        instanceName,
        new types.ModpackExportRequest({
          meta: { id: id.trim(), version: version.trim(), name: name.trim(), description: description.trim() },
          player,
          exclude: [...excluded],
          output,
        }),
      );
      if (result?.errorCode) {
        setError(result.errorCode);
        return;
      }
      toast.success(t("modpack.export.done", { path: result?.path || output }));
      onClose();
    } catch (e) {
      setError(String(e));
    } finally {
      setExporting(false);
    }
  };

  const inputClass = cn(COMPONENT_STYLES.input.inputWrapper, COMPONENT_STYLES.input.input, "min-h-8 text-sm");
  const field = (
    label: string,
    value: string,
    onChange: (v: string) => void,
    err = "",
    placeholder?: string,
  ) => (
    <TextField
      isRequired
      isInvalid={Boolean(err)}
      className={cn("group", COMPONENT_STYLES.input.mainWrapper)}
      value={value}
      onChange={onChange}
    >
      <Label className={COMPONENT_STYLES.input.label}>{t(label)}</Label>
      <Input placeholder={placeholder} className={inputClass} />
      <FieldError>{err ? t(err) : null}</FieldError>
    </TextField>
  );

  const errorText = error
    ? String(t(`errors.${error}`, { defaultValue: t("modpack.export.failed", { code: error }) }))
    : "";

  return (
    <UnifiedModal
      size="wide"
      isOpen={isOpen}
      onOpenChange={(open) => {
        if (!open && !exporting) onClose();
      }}
      title={t("modpack.export.title")}
      type="primary"
      icon={<FaBoxOpen className="w-6 h-6" />}
      onConfirm={doExport}
      onCancel={onClose}
      showCancelButton
      confirmText={t("modpack.export.confirm")}
      cancelText={t("common.cancel")}
      confirmButtonProps={{ isDisabled: blocked, isPending: exporting }}
      cancelButtonProps={{ isDisabled: exporting }}
    >
      <div className="flex flex-col gap-4">
        <ModalDescription>{t("modpack.export.description")}</ModalDescription>
        <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
          {field("modpack.export.name", name, setName, nameError)}
          {field("modpack.export.version", version, setVersion, versionError, "1.0.0")}
          <div className="md:col-span-2">
            {field("modpack.export.id", id, setId, idError, "modpack.local/my-pack")}
          </div>
          <TextField
            className={cn("group md:col-span-2", COMPONENT_STYLES.input.mainWrapper)}
            value={description}
            onChange={setDescription}
          >
            <Label className={COMPONENT_STYLES.input.label}>{t("modpack.export.description_label")}</Label>
            <TextArea rows={2} className={cn(inputClass, "py-2")} />
          </TextField>
        </div>

        {plan && !plan.errorCode ? (
          <ModalNotice tone="info">
            {plan.leviLamina
              ? t("modpack.export.kind_modpack", { leviLamina: plan.leviLamina, game: plan.gameVersion })
              : t("modpack.export.kind_modpack_no_loader", { game: plan.gameVersion })}
          </ModalNotice>
        ) : null}
        {plan?.leviLamina && plan.setupGameVersion && plan.setupGameVersion !== plan.gameVersion ? (
          <ModalNotice tone="warning">
            {t("modpack.export.game_differs", { game: plan.gameVersion, setup: plan.setupGameVersion })}
          </ModalNotice>
        ) : null}

        {(plan?.players?.length || 0) > 1 ? (
          <Select
            className="flex flex-col gap-1"
            value={player}
            onChange={(key) => {
              if (key == null) return;
              setPlayer(String(key));
              void load(String(key));
            }}
          >
            <Label className={COMPONENT_STYLES.input.label}>{t("modpack.export.player")}</Label>
            <Select.Trigger className={cn(COMPONENT_STYLES.select.trigger, "min-h-8 text-sm")}>
              <Select.Value />
              <Select.Indicator />
            </Select.Trigger>
            <AdaptiveSelectPopover className={COMPONENT_STYLES.select.popoverContent}>
              <ListBox className={COMPONENT_STYLES.select.listbox}>
                {(plan?.players || []).map((p) => (
                  <ListBox.Item key={p} id={p} textValue={p}>
                    <Label className="font-mono">{p}</Label>
                    <ListBox.ItemIndicator />
                  </ListBox.Item>
                ))}
              </ListBox>
            </AdaptiveSelectPopover>
          </Select>
        ) : null}

        <div className="flex items-center justify-between">
          <span className={COMPONENT_STYLES.input.label}>{t("modpack.export.contents")}</span>
          <span className="text-xs text-muted">{t("modpack.export.size", { size: formatBytes(size) })}</span>
        </div>
        <div className="rounded-xl border border-border bg-surface-secondary p-3">
          {loading ? (
            <div className="flex justify-center py-6">
              <Spinner size="sm" />
            </div>
          ) : groups.length === 0 ? (
            <p className="py-4 text-center text-sm text-muted">{t("modpack.export.empty")}</p>
          ) : (
            <div className="flex flex-col gap-4">
              {groups.map((group) => (
                <section key={group.kind} className="flex flex-col gap-1">
                  <p className="text-xs font-semibold uppercase tracking-wide text-muted">
                    {t(`modpack.export.group.${group.kind}`)}
                  </p>
                  <p className="text-xs text-muted">{t(`modpack.export.group_hint.${group.kind}`)}</p>
                  {group.items.map((item) => {
                    const included = isModpackItemIncluded(item, excluded);
                    return (
                      <div key={item.id} className="flex flex-col gap-0.5 py-1">
                        <Checkbox
                          isSelected={included}
                          isDisabled={item.required || exporting || Boolean(item.owner && excluded.has(item.owner))}
                          onChange={(selected) => toggle(item, selected)}
                          className="group"
                        >
                          <Checkbox.Content>
                            <Checkbox.Control>
                              <Checkbox.Indicator />
                            </Checkbox.Control>
                            <span className="min-w-0 truncate text-sm text-foreground dark:text-zinc-200">
                              {renderMcText(item.name)}
                            </span>
                            {item.detail ? (
                              <span className="font-mono text-xs text-muted">{item.detail}</span>
                            ) : null}
                            {item.size > 0 ? (
                              <span className="text-xs text-muted">{formatBytes(item.size)}</span>
                            ) : null}
                            {item.required ? (
                              <Chip size="sm" variant="soft">
                                <Chip.Label>{t("modpack.export.required")}</Chip.Label>
                              </Chip>
                            ) : null}
                          </Checkbox.Content>
                        </Checkbox>
                        {item.files?.length ? (
                          <ul className="ml-7 font-mono text-[11px] leading-5 text-muted">
                            {item.files.map((f) => (
                              <li key={f} className="truncate">
                                {f}
                              </li>
                            ))}
                          </ul>
                        ) : null}
                      </div>
                    );
                  })}
                </section>
              ))}
            </div>
          )}
        </div>

        {exporting && progress && progress.total > 0 ? (
          <p className="text-xs text-muted">
            {t("modpack.export.progress", {
              done: formatBytes(progress.done),
              total: formatBytes(progress.total),
            })}
          </p>
        ) : null}
        {errorText ? <ModalNotice tone="danger">{errorText}</ModalNotice> : null}
      </div>
    </UnifiedModal>
  );
};

export default ModpackExportModal;
