import { useCallback, useEffect, useRef, useState } from "react";
import { useLocation, useNavigate } from "react-router-dom";
import { Label, ListBox, Select } from "@heroui/react";
import { useTranslation } from "react-i18next";
import { Events } from "@wailsio/runtime";
import { ListVersionMetas } from "bindings/github.com/liteldev/LeviLauncher/internal/app/versionservice";
import { TakeFiles } from "bindings/github.com/liteldev/LeviLauncher/internal/app/fileopenservice";
import { ClassifyImportPaths } from "bindings/github.com/liteldev/LeviLauncher/internal/app/importservice";
import { UnifiedModal } from "@/components/UnifiedModal";
import { setNavLockReason } from "@/hooks/useAppNavigation";
import { ROUTES } from "@/constants/routes";
import { COMPONENT_STYLES } from "@/constants/componentStyles";
import { readCurrentVersionName } from "@/utils/currentVersion";
import { isModImportKind } from "@/hooks/useResourceImport";

import { AdaptiveSelectPopover } from "@/components/AdaptivePopover";
const guardedRoutes: string[] = [
  ROUTES.settings,
  ROUTES.instanceSettings,
  ROUTES.contentWorldEditor,
];

export function OpenedContentFiles({ blocked }: { blocked: boolean }) {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const location = useLocation();
  const [files, setFiles] = useState<string[]>([]);
  const [instances, setInstances] = useState<Awaited<ReturnType<typeof ListVersionMetas>>>([]);
  const [instance, setInstance] = useState("");
  const [instanceStatus, setInstanceStatus] = useState<"loading" | "loaded" | "error">("loading");
  const [revision, setRevision] = useState(0);
  // Mod-only batches open on the mods page, any other on the content page.
  const [modsOnly, setModsOnly] = useState(false);
  const taking = useRef(false);
  const events = useRef(0);
  const importing = Boolean(location.state?.openedContentFiles);
  // Let the user leave editors through their own save/discard controls.
  const deferred = blocked || guardedRoutes.includes(location.pathname);

  const close = useCallback(() => {
    setFiles([]);
    setModsOnly(false);
    setInstances([]);
    setInstance("");
    setInstanceStatus("loading");
  }, []);

  useEffect(() => Events.On("content-files.open", () => {
    events.current += 1;
    setRevision(events.current);
  }), []);

  useEffect(() => {
    if (deferred || importing || files.length || taking.current) return;
    taking.current = true;
    const requestedAt = events.current;
    void TakeFiles()
      .then((pending) => {
        if (Array.isArray(pending)) setFiles(pending);
      })
      .catch((err) => console.warn("Unable to retrieve opened content files", err))
      .finally(() => {
        taking.current = false;
        if (events.current !== requestedAt) {
          events.current += 1;
          setRevision(events.current);
        }
      });
  }, [deferred, importing, files.length, revision]);

  useEffect(() => {
    if (!files.length) return;
    let active = true;
    const current = readCurrentVersionName();
    void ListVersionMetas().then((metas) => {
      if (!active) return;
      const installed = Array.isArray(metas) ? metas.filter((meta) => meta.name) : [];
      setInstances(installed);
      setInstance(installed.find((meta) => meta.name === current)?.name
        ?? (installed.length === 1 ? installed[0].name : ""));
      setInstanceStatus("loaded");
    }).catch(() => {
      if (active) setInstanceStatus("error");
    });
    return () => { active = false; };
  }, [files]);

  useEffect(() => {
    if (!files.length) return;
    let active = true;
    void ClassifyImportPaths(files)
      .then((items) => {
        if (!active) return;
        const list = Array.isArray(items) ? items : [];
        setModsOnly(list.length > 0 && list.every((item) => isModImportKind(item.kind)));
      })
      .catch(() => {
        if (active) setModsOnly(false);
      });
    return () => { active = false; };
  }, [files]);

  const target = instances.find((meta) => meta.name === instance);
  return (
    <UnifiedModal
      isOpen={!deferred && files.length > 0}
      onOpenChange={(open) => { if (!open) close(); }}
      title={t("common.import_resources")}
      showCancelButton
      cancelText={t("common.cancel")}
      confirmText={t("common.confirm")}
      confirmButtonProps={{ isDisabled: !target }}
      onCancel={close}
      onConfirm={() => {
        if (!target || !files.length || deferred) return;
        navigate(modsOnly ? ROUTES.mods : ROUTES.content, {
          state: { openedContentFiles: files, openedContentInstance: target.name },
        });
        close();
      }}
    >
      {instances.length > 0 ? (
        <Select
          placeholder={t("contentpage.transfer_target_placeholder")}
          value={instance || null}
          onChange={(key) => setInstance(String(key ?? ""))}
        >
          <Label>{t("file_open.target")}</Label>
          <Select.Trigger className={COMPONENT_STYLES.select.trigger}>
            <Select.Value />
            <Select.Indicator />
          </Select.Trigger>
          <AdaptiveSelectPopover className={COMPONENT_STYLES.select.popoverContent}>
            <ListBox className={COMPONENT_STYLES.select.listbox}>
              {instances.map((meta) => (
                <ListBox.Item id={meta.name} key={meta.name} textValue={meta.name}>
                  {meta.name}{meta.gameVersion ? ` · ${meta.gameVersion}` : ""}
                  <ListBox.ItemIndicator />
                </ListBox.Item>
              ))}
            </ListBox>
          </AdaptiveSelectPopover>
        </Select>
      ) : (
        <p>
          {t(instanceStatus === "loading" ? "common.loading"
            : instanceStatus === "error" ? "common.load_failed"
            : "launcherpage.currentVersion_none")}
        </p>
      )}
      {!modsOnly && target && (
        <p className="text-sm text-muted">
          {t(target.enableIsolation ? "file_open.isolated" : "file_open.shared")}
        </p>
      )}
      <ul className="list-disc pl-5">
        {files.map((file, index) => (
          <li className="break-all" key={index}>{file.split(/[/\\]/).pop()}</li>
        ))}
      </ul>
    </UnifiedModal>
  );
}

export function useOpenedContentImport(
  importFiles: (files: string[], instance: string) => Promise<void>,
) {
  const location = useLocation();
  const navigate = useNavigate();
  const started = useRef("");
  const importRef = useRef(importFiles);
  importRef.current = importFiles;

  useEffect(() => {
    const files = location.state?.openedContentFiles;
    const instance = location.state?.openedContentInstance;
    if (!Array.isArray(files) || !files.length || typeof instance !== "string"
        || !instance || started.current === location.key) return;
    started.current = location.key;
    // Consume the route state immediately so browser history cannot replay it.
    navigate(location.pathname + location.search, { replace: true, state: null });
    setNavLockReason("opened-content-import", true);
    void importRef.current(files, instance).finally(() => {
      setNavLockReason("opened-content-import", false);
    });
  }, [location, navigate]);

  return Boolean(location.state?.openedContentFiles || started.current);
}
