import React from "react";
import { useTranslation } from "react-i18next";
import { Button, Input, Label, ListBox, Select, Spinner, TextField, toast } from "@heroui/react";
import { FiPlus, FiSliders, FiTrash2 } from "react-icons/fi";
import {
  GetContentRoots,
  GetPlayerOptions,
  SetPlayerOptions,
} from "bindings/github.com/liteldev/LeviLauncher/internal/app/contentservice";
import { UnifiedModal } from "@/components/UnifiedModal";
import { ModalDescription, ModalNotice } from "@/components/ModalPrimitives";
import { AdaptiveSelectPopover } from "@/components/AdaptivePopover";
import { COMPONENT_STYLES } from "@/constants/componentStyles";
import { cn } from "@/utils/cn";
import { getPlayerGamertagMap, listPlayers } from "@/utils/content";
import {
  changedOptions,
  filterOptions,
  isValidOptionKey,
  isValidOptionValue,
  type GameOption,
} from "@/utils/playerOptions";

export type PlayerOptionsModalProps = {
  isOpen: boolean;
  instanceName: string;
  isUWP: boolean;
  onClose: () => void;
};

/**
 * Edits the options.txt of a player of the instance (on UWP, the
 * instance's): a key/value list; saving writes the changed keys, and the
 * backend keeps the previous file as options.txt.backup.
 */
export const PlayerOptionsModal: React.FC<PlayerOptionsModalProps> = ({ isOpen, instanceName, isUWP, onClose }) => {
  const { t } = useTranslation();
  const [players, setPlayers] = React.useState<string[]>([]);
  const [names, setNames] = React.useState<Record<string, string>>({});
  const [player, setPlayer] = React.useState("");
  const [options, setOptions] = React.useState<GameOption[]>([]);
  const [edited, setEdited] = React.useState<Record<string, string>>({});
  const [added, setAdded] = React.useState<GameOption[]>([]);
  const [query, setQuery] = React.useState("");
  const [path, setPath] = React.useState("");
  const [loading, setLoading] = React.useState(false);
  const [saving, setSaving] = React.useState(false);
  const [error, setError] = React.useState("");

  const load = React.useCallback(
    async (forPlayer: string) => {
      setLoading(true);
      setError("");
      setEdited({});
      setAdded([]);
      try {
        const res = await GetPlayerOptions(instanceName, forPlayer);
        setPath(res?.path || "");
        setOptions((res?.options || []) as GameOption[]);
        if (res?.errorCode) setError(res.errorCode);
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
    setQuery("");
    setOptions([]);
    setPath("");
    void (async () => {
      if (isUWP) {
        setPlayers([]);
        setPlayer("");
        await load("");
        return;
      }
      try {
        const roots = await GetContentRoots(instanceName);
        const list = await listPlayers(roots?.usersRoot || "");
        setPlayers(list);
        setNames(await getPlayerGamertagMap(roots?.usersRoot || ""));
        const first = list[0] || "";
        setPlayer(first);
        if (first) await load(first);
        else setError("ERR_OPTIONS_NO_PLAYER");
      } catch (e) {
        setError(String(e));
      }
    })();
  }, [isOpen, instanceName, isUWP, load]);

  const changes = changedOptions(options, edited, added);
  const changeCount = Object.keys(changes).length;
  const invalidAdded = added.some((o) => o.key.trim() !== "" && (!isValidOptionKey(o.key.trim()) || !isValidOptionValue(o.value)));
  const visible = filterOptions(options, query);

  const save = async () => {
    if (!changeCount || saving) return;
    setSaving(true);
    setError("");
    try {
      const code = await SetPlayerOptions(instanceName, player, changes);
      if (code) {
        setError(code);
        return;
      }
      toast.success(t("playerOptions.saved", { count: changeCount }));
      await load(player);
    } catch (e) {
      setError(String(e));
    } finally {
      setSaving(false);
    }
  };

  const inputClass = cn(COMPONENT_STYLES.input.inputWrapper, COMPONENT_STYLES.input.input, "min-h-8 text-sm");
  const errorText = error ? String(t(`errors.${error}`, { defaultValue: t("playerOptions.failed", { code: error }) })) : "";

  return (
    <UnifiedModal
      size="wide"
      isOpen={isOpen}
      onOpenChange={(open) => {
        if (!open && !saving) onClose();
      }}
      title={t("playerOptions.title")}
      type="primary"
      icon={<FiSliders className="w-6 h-6" />}
      onConfirm={save}
      onCancel={onClose}
      showCancelButton
      confirmText={changeCount ? t("playerOptions.save_count", { count: changeCount }) : t("playerOptions.save")}
      cancelText={t("common.cancel")}
      confirmButtonProps={{ isDisabled: !changeCount || invalidAdded || loading, isPending: saving }}
      cancelButtonProps={{ isDisabled: saving }}
    >
      <div className="flex flex-col gap-4">
        <ModalDescription>{t("playerOptions.description")}</ModalDescription>

        {!isUWP && players.length > 0 ? (
          <Select
            className="flex flex-col gap-1"
            value={player}
            onChange={(key) => {
              if (key == null) return;
              setPlayer(String(key));
              void load(String(key));
            }}
          >
            <Label className={COMPONENT_STYLES.input.label}>{t("playerOptions.player")}</Label>
            <Select.Trigger className={cn(COMPONENT_STYLES.select.trigger, "min-h-8 text-sm")}>
              <Select.Value />
              <Select.Indicator />
            </Select.Trigger>
            <AdaptiveSelectPopover className={COMPONENT_STYLES.select.popoverContent}>
              <ListBox className={COMPONENT_STYLES.select.listbox}>
                {players.map((p) => (
                  <ListBox.Item key={p} id={p} textValue={names[p] || p}>
                    <Label>{names[p] ? `${names[p]} (${p})` : p}</Label>
                    <ListBox.ItemIndicator />
                  </ListBox.Item>
                ))}
              </ListBox>
            </AdaptiveSelectPopover>
          </Select>
        ) : null}

        {path ? <p className="truncate font-mono text-[11px] text-muted" title={path}>{path}</p> : null}

        <TextField aria-label={t("playerOptions.search")} value={query} onChange={setQuery}>
          <Input placeholder={t("playerOptions.search")} className={inputClass} />
        </TextField>

        <div className="max-h-[50vh] overflow-y-auto rounded-xl border border-border bg-surface-secondary p-2">
          {loading ? (
            <div className="flex justify-center py-6">
              <Spinner size="sm" />
            </div>
          ) : visible.length === 0 ? (
            <p className="py-4 text-center text-sm text-muted">{t("playerOptions.empty")}</p>
          ) : (
            <div className="grid grid-cols-[minmax(0,1fr)_minmax(0,1fr)] items-center gap-x-3 gap-y-1">
              {visible.map((o) => {
                const value = edited[o.key] ?? o.value;
                const changed = value !== o.value;
                return (
                  <React.Fragment key={o.key}>
                    <span className={cn("truncate font-mono text-xs", changed ? "text-brand-600 dark:text-brand-400" : "text-foreground dark:text-zinc-300")} title={o.key}>
                      {o.key}
                    </span>
                    <TextField
                      aria-label={o.key}
                      value={value}
                      isInvalid={!isValidOptionValue(value)}
                      isDisabled={saving}
                      onChange={(v) => setEdited((prev) => ({ ...prev, [o.key]: v }))}
                    >
                      <Input className={cn(inputClass, "font-mono")} />
                    </TextField>
                  </React.Fragment>
                );
              })}
            </div>
          )}
        </div>

        {!loading && (options.length > 0 || path) ? (
          <div className="flex flex-col gap-2">
            {added.map((o, i) => (
              <div key={i} className="flex items-center gap-2">
                <TextField
                  aria-label={t("playerOptions.key")}
                  className="flex-1"
                  value={o.key}
                  isInvalid={o.key.trim() !== "" && !isValidOptionKey(o.key.trim())}
                  onChange={(v) => setAdded((prev) => prev.map((p, j) => (j === i ? { ...p, key: v } : p)))}
                >
                  <Input placeholder={t("playerOptions.key")} className={cn(inputClass, "font-mono")} />
                </TextField>
                <TextField
                  aria-label={t("playerOptions.value")}
                  className="flex-1"
                  value={o.value}
                  isInvalid={!isValidOptionValue(o.value)}
                  onChange={(v) => setAdded((prev) => prev.map((p, j) => (j === i ? { ...p, value: v } : p)))}
                >
                  <Input placeholder={t("playerOptions.value")} className={cn(inputClass, "font-mono")} />
                </TextField>
                <Button
                  isIconOnly
                  size="sm"
                  variant="ghost"
                  aria-label={t("playerOptions.remove")}
                  onPress={() => setAdded((prev) => prev.filter((_, j) => j !== i))}
                >
                  <FiTrash2 />
                </Button>
              </div>
            ))}
            <Button
              size="sm"
              variant="secondary"
              className="self-start rounded-full"
              isDisabled={saving}
              onPress={() => setAdded((prev) => [...prev, { key: "", value: "" }])}
            >
              <FiPlus />
              {t("playerOptions.add")}
            </Button>
          </div>
        ) : null}

        <ModalNotice tone="info">{t("playerOptions.backup_hint")}</ModalNotice>
        {errorText ? <ModalNotice tone="danger">{errorText}</ModalNotice> : null}
      </div>
    </UnifiedModal>
  );
};

export default PlayerOptionsModal;
