import React, { useCallback, useEffect, useRef, useState } from "react";
import {
  Button,
  Chip,
  Dropdown,
  Input,
  Label,
  Spinner,
  Switch,
  TextField,
  toast,
} from "@heroui/react";
import { useTranslation } from "react-i18next";
import {
  FaChevronDown,
  FaChevronRight,
  FaFloppyDisk,
  FaPlus,
  FaTrash,
} from "react-icons/fa6";
import {
  CheckModConfig,
  ReadModConfig,
  SaveModConfig,
} from "bindings/github.com/liteldev/LeviLauncher/internal/app/modsservice";
import { AdaptiveDropdownPopover } from "@/components/AdaptivePopover";
import { UnifiedModal } from "@/components/UnifiedModal";
import { ModalAction, ModalNotice } from "@/components/ModalPrimitives";
import { COMPONENT_STYLES } from "@/constants/componentStyles";
import { cn } from "@/utils/cn";
import {
  addTo,
  childrenOf,
  emptyNode,
  emptyReport,
  errorsAt,
  errorsAtOrBelow,
  isContainer,
  locationOfChange,
  pointerOf,
  removeAt,
  replaceAt,
  scalarFromText,
  type ConfigNode,
  type ConfigReport,
  type NodePath,
  type NodeType,
} from "@/utils/modConfigTree";

interface FileState {
  status: "loading" | "ready" | "error";
  error?: string;
  format?: string;
  root?: ConfigNode;
  saved?: string;
  report: ConfigReport;
  schemaRef?: string;
  schemaMember?: boolean;
  schemaError?: string;
}

interface Props {
  isOpen: boolean;
  onOpenChange: (open: boolean) => void;
  instance: string;
  folder: string;
  modName: string;
  files: string[];
}

// The generated binding type asks for every field; the backend takes the
// absent ones as empty.
type WireNode = Parameters<typeof SaveModConfig>[3];
const wire = (n: ConfigNode): WireNode => n as unknown as WireNode;

const fileKey = (n: ConfigNode | undefined) => JSON.stringify(n ?? null);

const MAX_AUTO_OPEN_DEPTH = 1;

export function ModConfigModal({
  isOpen,
  onOpenChange,
  instance,
  folder,
  modName,
  files,
}: Props) {
  const { t } = useTranslation();
  const [active, setActive] = useState<string>("");
  const [states, setStates] = useState<Record<string, FileState>>({});
  const [saving, setSaving] = useState(false);
  const [confirmDiscard, setConfirmDiscard] = useState(false);
  const statesRef = useRef(states);
  statesRef.current = states;

  const patch = useCallback((file: string, next: Partial<FileState>) => {
    setStates((prev) => ({
      ...prev,
      [file]: { ...(prev[file] ?? { status: "loading", report: emptyReport() }), ...next },
    }));
  }, []);

  const errorText = useCallback(
    (code: string) => {
      const key = `errors.${code}`;
      const text = t(key);
      return text !== key ? text : t("common.error");
    },
    [t],
  );

  const load = useCallback(
    async (file: string) => {
      patch(file, { status: "loading" });
      const res = await ReadModConfig(instance, folder, file);
      if (res.code || !res.result) {
        patch(file, {
          status: "error",
          error: errorText(res.code || "ERR_MODCFG_READ"),
        });
        return;
      }
      const r = res.result;
      patch(file, {
        status: "ready",
        format: r.format,
        root: r.value as ConfigNode,
        saved: fileKey(r.value as ConfigNode),
        report: (r.report as ConfigReport) ?? emptyReport(),
        schemaRef: r.schemaRef,
        schemaMember: r.schemaMember,
        schemaError: r.schemaError,
      });
    },
    [instance, folder, patch, errorText],
  );

  // Open on the first file, and read each file when it is first shown.
  useEffect(() => {
    if (!isOpen) {
      setStates({});
      setActive("");
      setConfirmDiscard(false);
      return;
    }
    setActive((cur) => (cur && files.includes(cur) ? cur : files[0] || ""));
  }, [isOpen, files]);

  useEffect(() => {
    if (!isOpen || !active) return;
    if (!statesRef.current[active]) void load(active);
  }, [isOpen, active, load]);

  const current: FileState | undefined = active ? states[active] : undefined;
  const dirtyFiles = Object.entries(states).filter(
    ([, s]) => s.status === "ready" && fileKey(s.root) !== s.saved,
  );
  const dirty = !!current && current.status === "ready" && fileKey(current.root) !== current.saved;

  // A change is taken unless it adds an error of the schema at its place.
  const apply = useCallback(
    async (
      kind: "set" | "add" | "remove",
      path: NodePath,
      next: ConfigNode,
    ): Promise<boolean> => {
      const state = statesRef.current[active];
      if (!state?.root) return false;
      const res = await CheckModConfig(
        instance,
        folder,
        active,
        wire(state.root),
        wire(next),
        locationOfChange(kind, path),
      );
      if (res.code || !res.result) {
        toast(t("common.error"), {
          variant: "danger",
          description: errorText(res.code || "ERR_MODCFG_VALUE"),
          timeout: 3000,
        });
        return false;
      }
      if (res.result.reason) {
        toast(t("mods.config_rejected"), {
          variant: "warning",
          description: res.result.null
            ? t("mods.config_no_null")
            : res.result.reason,
          timeout: 5000,
        });
        return false;
      }
      patch(active, {
        root: next,
        report: (res.result.report as ConfigReport) ?? emptyReport(),
      });
      return true;
    },
    [active, instance, folder, patch, errorText, t],
  );

  const save = async () => {
    const state = statesRef.current[active];
    if (!state?.root) return;
    setSaving(true);
    try {
      const code = await SaveModConfig(instance, folder, active, wire(state.root));
      if (code) {
        toast(t("common.error"), {
          variant: "danger",
          description: `${t("common.save")}: ${errorText(code)}`,
          timeout: 4000,
        });
        return;
      }
      patch(active, { saved: fileKey(state.root) });
      toast(t("common.success"), {
        variant: "success",
        description: `${t("common.save")}: ${active}`,
        timeout: 2000,
      });
    } finally {
      setSaving(false);
    }
  };

  const close = () => {
    if (dirtyFiles.length > 0 && !confirmDiscard) {
      setConfirmDiscard(true);
      return;
    }
    onOpenChange(false);
  };

  const readOnlyAt = (path: NodePath): boolean =>
    !!current?.schemaMember && path.length === 1 && path[0] === "$schema";

  return (
    <UnifiedModal
      size="wide"
      isOpen={isOpen}
      onOpenChange={(open) => (open ? onOpenChange(true) : close())}
      title={`${t("mods.action_configure")}: ${modName}`}
      type="primary"
      icon={<FaFloppyDisk className="w-5 h-5" />}
      showCancelButton
      cancelText={confirmDiscard ? t("mods.config_discard") : t("common.close")}
      onCancel={close}
      showConfirmButton
      confirmText={t("common.save")}
      onConfirm={() => void save()}
      confirmButtonProps={{ isPending: saving, isDisabled: !dirty }}
      cancelButtonProps={{ isDisabled: saving }}
    >
      <div className="flex min-w-0 flex-col gap-3">
        {confirmDiscard ? (
          <ModalNotice tone="warning">
            {t("mods.config_unsaved", { n: dirtyFiles.length })}
          </ModalNotice>
        ) : null}
        {files.length > 1 ? (
          <div className="flex flex-wrap gap-2">
            {files.map((file) => {
              const s = states[file];
              const isDirty = !!s && s.status === "ready" && fileKey(s.root) !== s.saved;
              return (
                <ModalAction
                  key={file}
                  size="sm"
                  variant={file === active ? "primary" : "secondary"}
                  onPress={() => {
                    setActive(file);
                    setConfirmDiscard(false);
                  }}
                >
                  {file.replace(/^config\//, "")}
                  {isDirty ? " •" : ""}
                </ModalAction>
              );
            })}
          </div>
        ) : files.length === 1 ? (
          <div className="text-xs text-muted font-mono">{files[0]}</div>
        ) : (
          <div className="text-sm text-muted">{t("mods.config_none")}</div>
        )}

        {current?.status === "loading" ? (
          <div className="flex justify-center py-8">
            <Spinner />
          </div>
        ) : null}
        {current?.status === "error" ? (
          <ModalNotice tone="danger">{current.error}</ModalNotice>
        ) : null}
        {current?.status === "ready" && current.root ? (
          <>
            {current.schemaRef && !current.schemaError ? (
              <div className="text-xs text-muted">
                {t("mods.config_schema_used", { ref: current.schemaRef })}
              </div>
            ) : null}
            {current.schemaError ? (
              <ModalNotice tone="warning">
                {t("mods.config_schema_unused", { reason: current.schemaError })}
              </ModalNotice>
            ) : null}
            {current.format === "toml" ? null : (
              <div className="text-xs text-muted">{t("mods.config_json_note")}</div>
            )}
            <div className="min-w-0 rounded-xl border border-border/70 bg-surface-secondary/40 p-2">
              <NodeEditor
                node={current.root}
                path={[]}
                label=""
                depth={0}
                root={current.root}
                report={current.report}
                format={current.format || "json"}
                readOnlyAt={readOnlyAt}
                apply={apply}
              />
            </div>
          </>
        ) : null}
      </div>
    </UnifiedModal>
  );
}

interface EditorProps {
  node: ConfigNode;
  path: NodePath;
  label: string;
  depth: number;
  root: ConfigNode;
  report: ConfigReport;
  format: string;
  readOnlyAt: (path: NodePath) => boolean;
  apply: (
    kind: "set" | "add" | "remove",
    path: NodePath,
    next: ConfigNode,
  ) => Promise<boolean>;
  removable?: boolean;
}

function NodeEditor(props: EditorProps) {
  const { node, path, label, depth, root, report, format, readOnlyAt, apply } = props;
  const { t } = useTranslation();
  const [open, setOpen] = useState(depth <= MAX_AUTO_OPEN_DEPTH);
  const pointer = pointerOf(path);
  const title = report.titles?.[pointer];
  const description = report.descriptions?.[pointer];
  const own = errorsAt(report, pointer);
  const below = errorsAtOrBelow(report, pointer).length > own.length;
  const readOnly = readOnlyAt(path);

  const remove = () => void apply("remove", path, removeAt(root, path));

  const header = (
    <div className="flex min-w-0 items-start gap-2">
      <div className="min-w-0 flex-1">
        <div className="flex min-w-0 items-center gap-2">
          {isContainer(node) ? (
            <button
              type="button"
              className="text-muted"
              aria-label={open ? t("common.collapse") : t("common.expand")}
              onClick={() => setOpen((v) => !v)}
            >
              {open ? <FaChevronDown /> : <FaChevronRight />}
            </button>
          ) : null}
          {path.length > 0 ? (
            <span className="truncate text-sm font-medium">{title || label}</span>
          ) : title ? (
            <span className="truncate text-sm font-semibold">{title}</span>
          ) : null}
          {title && path.length > 0 && title !== label ? (
            <span className="truncate font-mono text-xs text-muted">{label}</span>
          ) : null}
          {isContainer(node) ? (
            <Chip size="sm" variant="soft">
              <Chip.Label>
                {node.type === "object" ? "{ }" : "[ ]"} {childrenOf(node).length}
              </Chip.Label>
            </Chip>
          ) : null}
          {below && !open ? (
            <Chip size="sm" variant="soft" color="danger">
              <Chip.Label>{t("mods.config_invalid")}</Chip.Label>
            </Chip>
          ) : null}
        </div>
        {description ? (
          <div className="text-xs text-muted [overflow-wrap:anywhere]">{description}</div>
        ) : null}
        {own.map((m, i) => (
          <div key={i} className="text-xs font-medium text-rose-500 [overflow-wrap:anywhere]">
            {m}
          </div>
        ))}
      </div>
      {!isContainer(node) ? (
        <ScalarEditor
          node={node}
          readOnly={readOnly}
          invalid={own.length > 0}
          ariaLabel={title || label}
          onChange={(next) => apply("set", path, replaceAt(root, path, next))}
          format={format}
        />
      ) : null}
      {props.removable && !readOnly ? (
        <Button
          isIconOnly
          size="sm"
          variant="ghost"
          className="text-muted"
          aria-label={t("mods.config_remove", { name: label })}
          onPress={remove}
        >
          <FaTrash />
        </Button>
      ) : null}
    </div>
  );

  return (
    <div className={cn("min-w-0", depth > 0 && "pl-3")}>
      <div className="py-1.5">{header}</div>
      {isContainer(node) && open ? (
        <div className="border-l border-border/60">
          {childrenOf(node).map((child, i) => {
            const key = node.type === "object" ? (node.keys ?? [])[i] : String(i);
            return (
              <NodeEditor
                key={`${key}:${i}`}
                {...props}
                node={child}
                path={[...path, key]}
                label={node.type === "object" ? key : `#${i + 1}`}
                depth={depth + 1}
                removable={!readOnlyAt([...path, key])}
              />
            );
          })}
          <AddRow
            container={node}
            format={format}
            onAdd={(value, key) => {
              const added = addTo(root, path, value, key);
              if (!added) return Promise.resolve(false);
              return apply("add", path, added.root);
            }}
          />
        </div>
      ) : null}
    </div>
  );
}

function ScalarEditor({
  node,
  readOnly,
  invalid,
  ariaLabel,
  onChange,
  format,
}: {
  node: ConfigNode;
  readOnly: boolean;
  invalid: boolean;
  ariaLabel: string;
  onChange: (next: ConfigNode) => Promise<boolean>;
  format: string;
}) {
  const { t } = useTranslation();
  const [draft, setDraft] = useState(node.text ?? "");
  useEffect(() => setDraft(node.text ?? ""), [node.text]);

  if (node.type === "boolean") {
    return (
      <Switch
        isSelected={!!node.bool}
        isDisabled={readOnly}
        aria-label={ariaLabel}
        onChange={(v: boolean) => void onChange({ type: "boolean", bool: v })}
        className="group"
      >
        <Switch.Content>
          <Switch.Control className="group-data-[selected]:bg-brand-500">
            <Switch.Thumb />
          </Switch.Control>
        </Switch.Content>
      </Switch>
    );
  }
  if (node.type === "null") {
    return (
      <div className="flex items-center gap-2">
        <Chip size="sm" variant="soft">
          <Chip.Label>null</Chip.Label>
        </Chip>
        {readOnly || format === "toml" ? null : (
          <ChangeType onPick={(next) => void onChange(next)} />
        )}
      </div>
    );
  }

  const parsed = scalarFromText(node, draft);
  const bad = parsed === null;
  const commit = async () => {
    if (readOnly) return;
    if (draft === (node.text ?? "")) return;
    if (!parsed) return;
    const ok = await onChange(parsed);
    if (!ok) setDraft(node.text ?? "");
  };
  return (
    <TextField
      isReadOnly={readOnly}
      isInvalid={bad || invalid}
      aria-label={ariaLabel}
      className={cn("group w-56 max-w-[50%] shrink-0", COMPONENT_STYLES.input.mainWrapper)}
      value={draft}
      onChange={setDraft}
    >
      <Label className="sr-only">{ariaLabel}</Label>
      <Input
        className={cn(
          COMPONENT_STYLES.input.inputWrapper,
          COMPONENT_STYLES.input.input,
          "min-h-8 text-sm",
          node.type === "number" && "font-mono",
        )}
        placeholder={node.type === "number" ? t("mods.config_number") : ""}
        onBlur={() => void commit()}
        onKeyDown={(e: React.KeyboardEvent) => {
          if (e.key === "Enter") void commit();
          if (e.key === "Escape") setDraft(node.text ?? "");
        }}
      />
    </TextField>
  );
}

const TYPES: NodeType[] = ["string", "number", "boolean", "object", "array"];

function typeLabel(t: (k: string) => string, type: NodeType): string {
  return t(`mods.config_type_${type}`);
}

function ChangeType({ onPick }: { onPick: (next: ConfigNode) => void }) {
  const { t } = useTranslation();
  return (
    <Dropdown>
      <Button size="sm" variant="ghost" className="text-muted">
        {t("mods.config_set_value")}
      </Button>
      <AdaptiveDropdownPopover className={COMPONENT_STYLES.dropdown.content}>
        <Dropdown.Menu
          aria-label={t("mods.config_set_value")}
          onAction={(key) => onPick(emptyNode(String(key) as NodeType))}
        >
          {TYPES.map((type) => (
            <Dropdown.Item key={type} id={type} textValue={typeLabel(t, type)}>
              <Label>{typeLabel(t, type)}</Label>
            </Dropdown.Item>
          ))}
        </Dropdown.Menu>
      </AdaptiveDropdownPopover>
    </Dropdown>
  );
}

function AddRow({
  container,
  format,
  onAdd,
}: {
  container: ConfigNode;
  format: string;
  onAdd: (value: ConfigNode, key?: string) => Promise<boolean>;
}) {
  const { t } = useTranslation();
  const [key, setKey] = useState("");
  const isObject = container.type === "object";
  const exists = isObject && (container.keys ?? []).includes(key);
  const disabled = isObject && (key.length === 0 || exists);
  const types: NodeType[] = format === "toml" ? TYPES : [...TYPES, "null"];
  return (
    <div className="flex items-center gap-2 py-1.5 pl-3">
      {isObject ? (
        <TextField
          aria-label={t("mods.config_new_key")}
          isInvalid={exists}
          className={cn("group w-48", COMPONENT_STYLES.input.mainWrapper)}
          value={key}
          onChange={setKey}
        >
          <Label className="sr-only">{t("mods.config_new_key")}</Label>
          <Input
            placeholder={t("mods.config_new_key")}
            className={cn(
              COMPONENT_STYLES.input.inputWrapper,
              COMPONENT_STYLES.input.input,
              "min-h-8 text-sm",
            )}
          />
        </TextField>
      ) : null}
      <Dropdown>
        <Button size="sm" variant="secondary" isDisabled={disabled}>
          <FaPlus />
          {t("mods.config_add")}
        </Button>
        <AdaptiveDropdownPopover className={COMPONENT_STYLES.dropdown.content}>
          <Dropdown.Menu
            aria-label={t("mods.config_add")}
            onAction={async (type) => {
              const ok = await onAdd(
                emptyNode(String(type) as NodeType),
                isObject ? key : undefined,
              );
              if (ok) setKey("");
            }}
          >
            {types.map((type) => (
              <Dropdown.Item key={type} id={type} textValue={typeLabel(t, type)}>
                <Label>{typeLabel(t, type)}</Label>
              </Dropdown.Item>
            ))}
          </Dropdown.Menu>
        </AdaptiveDropdownPopover>
      </Dropdown>
    </div>
  );
}
