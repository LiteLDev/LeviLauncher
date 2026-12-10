import React from "react";
import { toast } from "@heroui/react";
import {
  ClassifyImportPaths,
  ImportDllMod,
  ImportResource,
} from "bindings/github.com/liteldev/LeviLauncher/internal/app/importservice";
import { GetContentRoots } from "bindings/github.com/liteldev/LeviLauncher/internal/app/contentservice";
import { GetVersionMeta } from "bindings/github.com/liteldev/LeviLauncher/internal/app/versionservice";
import * as types from "bindings/github.com/liteldev/LeviLauncher/internal/types/models";
import { setNavLockReason } from "@/hooks/useAppNavigation";
import { useModIntelligence } from "@/utils/ModIntelligenceContext";
import { getPlayerGamertagMap, listPlayers } from "@/utils/content";
import { normalizeDroppedFiles } from "@/utils/fs";
import { compareVersions } from "@/utils/version";

type TFunc = (key: string, opts?: Record<string, unknown>) => string;

/** Every extension an import accepts; directories are accepted too. */
export const IMPORT_EXTENSIONS = [
  "mcworld",
  "mctemplate",
  "mcpack",
  "mcaddon",
  "mcmod",
  "mcmodpack",
  "zip",
  "toml",
  "dll",
];

export const IMPORT_FILE_PATTERN = IMPORT_EXTENSIONS.map((e) => `*.${e}`).join(";");

const MOD_KINDS = new Set<string>(["levimc", "mod", "dll"]);

export const isModImportKind = (kind: string) => MOD_KINDS.has(kind);

const isDuplicate = (err: string) =>
  err === "ERR_DUPLICATE_FOLDER" || err === "ERR_DUPLICATE_UUID";

export type ImportDoneInfo = {
  instance: string;
  /** The player chosen for this import, "" when none was asked for. */
  player: string;
  content: boolean;
  mods: boolean;
};

export type DllRequest = {
  fileName: string;
  resolve: (manifest: types.ModManifestJson | null) => void;
};

export type ImportPlayerRequest = {
  names: string[];
  gamertags: Record<string, string>;
  resolve: (player: string) => void;
};

export type ModpackRequest = {
  item: types.ImportItem;
  /** Whether the modpack can also go into the current instance. */
  canInstallHere: boolean;
  /** "here" installs it into the current instance; "done" leaves it. */
  resolve: (choice: "here" | "done") => void;
};

export type DuplicateRequest = {
  name: string;
  resolve: (overwrite: boolean) => void;
};

export type ResourceImportOptions = {
  /** The instance an import goes to when none is given. */
  currentInstance: () => string;
  /** Called after an import that changed something, to refresh the page. */
  onImported?: (info: ImportDoneInfo) => void | Promise<void>;
};

/**
 * The one import flow for every kind of resource (worlds, packs, add-ons,
 * mods, .dll files and LeviMC packages, from files or folders). Render its
 * prompts with <ResourceImportModals importer={...} />.
 */
export const useResourceImport = (t: TFunc, options: ResourceImportOptions) => {
  const { refreshInstance } = useModIntelligence();
  const optionsRef = React.useRef(options);
  optionsRef.current = options;

  const [importing, setImporting] = React.useState(false);
  const [currentFile, setCurrentFile] = React.useState("");
  const [progress, setProgress] = React.useState({ done: 0, total: 0 });
  const [results, setResults] = React.useState<{
    success: string[];
    failed: Array<{ name: string; err: string }>;
  } | null>(null);
  const [playerRequest, setPlayerRequest] = React.useState<ImportPlayerRequest | null>(null);
  const [dllRequest, setDllRequest] = React.useState<DllRequest | null>(null);
  const [duplicateRequest, setDuplicateRequest] = React.useState<DuplicateRequest | null>(null);
  const [modpackRequest, setModpackRequest] = React.useState<ModpackRequest | null>(null);
  const inProgressRef = React.useRef(false);

  React.useEffect(() => {
    if (!importing) return;
    setNavLockReason("resource-import", true);
    return () => setNavLockReason("resource-import", false);
  }, [importing]);

  const ask = <T,>(
    set: (req: any) => void,
    req: Record<string, unknown>,
    fallback: T,
  ) =>
    new Promise<T>((resolve) => {
      let settled = false;
      set({
        ...req,
        resolve: (value: T) => {
          if (settled) return;
          settled = true;
          set(null);
          resolve(value ?? fallback);
        },
      });
    });

  const askPlayer = (names: string[], gamertags: Record<string, string>) =>
    ask<string>(setPlayerRequest, { names, gamertags }, "");
  const askDll = (fileName: string) =>
    ask<types.ModManifestJson | null>(setDllRequest, { fileName }, null);
  const askOverwrite = (name: string) =>
    ask<boolean>(setDuplicateRequest, { name }, false);
  const askModpack = (item: types.ImportItem, canInstallHere: boolean) =>
    ask<"here" | "done">(setModpackRequest, { item, canInstallHere }, "done");

  const importFromPaths = async (paths: string[], targetInstance?: string) => {
    // Drop events can arrive again while a prompt is open; keep the batch.
    if (inProgressRef.current) return;
    const normalized = normalizeDroppedFiles(paths);
    if (!normalized.length) return;
    const name = targetInstance ?? optionsRef.current.currentInstance();
    inProgressRef.current = true;
    try {
      // A modpack sets up a new instance of its own (it may also go into the
      // current one): ask for each before anything else.
      const classified = await ClassifyImportPaths(normalized);
      const items: types.ImportItem[] = [];
      for (const item of classified) {
        if (!item.err && item.kind === "levimc" && item.modpack) {
          if ((await askModpack(item, Boolean(name))) !== "here") continue;
        }
        items.push(item);
      }
      if (!items.length) return;
      if (!name) {
        toast.danger(t("launcherpage.currentVersion_none"));
        return;
      }
      const [meta, roots] = await Promise.all([
        GetVersionMeta(name),
        GetContentRoots(name),
      ]);
      if (!meta?.name) {
        toast.danger(t("file_open.target_missing"));
        return;
      }
      const isUWP = roots?.packageType === "uwp";
      const shared = isUWP
        || Boolean(meta.gameVersion && compareVersions(meta.gameVersion, "1.26.0") > 0);
      const perPlayerSkin = (item: types.ImportItem) =>
        item.skin && !shared && (item.kind === "pack" || item.kind === "addon");
      const needsPlayer = !isUWP && items.some(
        (item) => !item.err && (item.kind === "world" || perPlayerSkin(item)),
      );

      let player = "";
      if (needsPlayer) {
        const [names, gamertags] = await Promise.all([
          listPlayers(roots.usersRoot),
          getPlayerGamertagMap(roots.usersRoot),
        ]);
        player = await askPlayer(names, gamertags);
        if (!player) return;
      }

      setImporting(true);
      const total = items.length;
      let done = 0;
      setProgress({ done, total });
      const success: string[] = [];
      const failed: Array<{ name: string; err: string }> = [];
      let content = false;
      let mods = false;

      for (const item of items) {
        const label = item.name || item.path;
        setCurrentFile(label);
        try {
          let err = item.err || "";
          if (!err) {
            let run: (overwrite: boolean) => Promise<string>;
            if (item.kind === "dll") {
              const manifest = await askDll(label);
              if (!manifest) {
                done += 1;
                setProgress({ done, total });
                continue;
              }
              run = (overwrite) => ImportDllMod(name, item.path, manifest, overwrite);
            } else {
              const itemPlayer = isUWP
                ? ""
                : item.kind === "world" || perPlayerSkin(item)
                  ? player
                  : "";
              run = (overwrite) => ImportResource(name, itemPlayer, item.path, overwrite);
            }
            err = String((await run(false)) || "");
            if (isDuplicate(err)) {
              if (!(await askOverwrite(label))) {
                done += 1;
                setProgress({ done, total });
                continue;
              }
              err = String((await run(true)) || "");
            }
          }
          if (err) {
            failed.push({ name: label, err });
          } else {
            success.push(label);
            if (isModImportKind(item.kind)) mods = true;
            else content = true;
          }
        } catch (e: any) {
          failed.push({ name: label, err: String(e?.message || e || "IMPORT_ERROR") });
        }
        done += 1;
        setProgress({ done, total });
      }

      if (mods) {
        await refreshInstance(name, "mods-import-complete");
      }
      if (content || mods || player) {
        await optionsRef.current.onImported?.({ instance: name, player, content, mods });
      }
      if (success.length > 0 || failed.length > 0) {
        setResults({ success, failed });
      }
    } catch (e: any) {
      toast.danger(String(e?.message || e || "IMPORT_ERROR"));
    } finally {
      inProgressRef.current = false;
      setImporting(false);
      setCurrentFile("");
      setProgress({ done: 0, total: 0 });
    }
  };

  return {
    importing,
    currentFile,
    progress,
    results,
    clearResults: () => setResults(null),
    playerRequest,
    dllRequest,
    duplicateRequest,
    modpackRequest,
    importFromPaths,
  };
};

export type ResourceImporter = ReturnType<typeof useResourceImport>;
