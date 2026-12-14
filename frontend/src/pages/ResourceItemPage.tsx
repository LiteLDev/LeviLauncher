import React, { useEffect, useMemo, useRef, useState } from "react";
import { Button, Chip, Spinner } from "@heroui/react";
import { Browser } from "@wailsio/runtime";
import { useTranslation } from "react-i18next";
import { useNavigate, useSearchParams } from "react-router-dom";
import { FaEdit, FaFolderOpen } from "react-icons/fa";
import { LuClock, LuGlobe, LuHardDrive, LuTag, LuUser } from "react-icons/lu";
import {
  GetPackageReadme,
  GetPathModTime,
  GetPathSize,
  GetWorldIconDataUrl,
  GetWorldLevelName,
} from "bindings/github.com/liteldev/LeviLauncher/internal/app/minecraft";
import { GetPackInfo } from "bindings/github.com/liteldev/LeviLauncher/internal/app/contentservice";
import { GetMods } from "bindings/github.com/liteldev/LeviLauncher/internal/app/modsservice";
import DefaultWorldPreview from "@/assets/images/world-preview-default.jpg";
import { PageContainer } from "@/components/PageContainer";
import { InstalledPackagePanel } from "@/components/resource/InstalledPackagePanel";
import {
  MarkdownReadme,
  README_PROSE_CLASS,
  githubRepoRefOf,
} from "@/components/resource/MarkdownReadme";
import { ResourceDetailHero, ResourceDetailTabs } from "@/components/resource/ResourceDetail";
import { ResourceIcon } from "@/components/resource/ResourceIcon";
import { ResourceSourceChip, ResourceTags } from "@/components/resource/ResourceItemCard";
import { routeTo } from "@/constants/routes";
import { openDirectory } from "@/utils/explorer";
import { formatBytes, formatDate } from "@/utils/formatting";
import { renderMcText, stripMcText } from "@/utils/mcformat";
import {
  type LocalContent,
  type ResourceContentKind,
  type ResourceItem,
  resourceFromContent,
  resourceFromMod,
  resourceFromPackage,
} from "@/utils/resourceItem";
import { useFreshResourcePackages } from "@/utils/resourcePackages";

const CONTENT_KINDS = new Set<string>(["behavior", "resource", "skin", "world"]);

/** What a pack, world or mod's own files say of it, read from disk. */
type LocalFacts = {
  content?: LocalContent;
  mod?: { folder: string; name: string; author?: string; version?: string; entry?: string; type?: string };
  version?: string;
  minEngineVersion?: string;
  size?: number;
  modTime?: number;
};

const useLocalFacts = (kind: string, path: string, instanceName: string) => {
  const [facts, setFacts] = useState<LocalFacts | null>(null);
  const [loading, setLoading] = useState(false);
  useEffect(() => {
    let cancelled = false;
    setFacts(null);
    if (!kind || !path) return;
    setLoading(true);
    const load = async (): Promise<LocalFacts> => {
      if (kind === "mod") {
        const mods = instanceName ? await GetMods(instanceName) : [];
        const mod = (mods || []).find(
          (m: any) => String(m?.folder || "").toLowerCase() === path.toLowerCase(),
        );
        return {
          mod: {
            folder: path,
            name: String(mod?.name || path),
            author: mod?.author || undefined,
            version: mod?.version || undefined,
            entry: mod?.entry || undefined,
            type: mod?.type || undefined,
          },
          version: mod?.version || undefined,
        };
      }
      const [size, modTime] = await Promise.all([
        GetPathSize(path).catch(() => 0),
        GetPathModTime(path).catch(() => 0),
      ]);
      if (kind === "world") {
        const [name, icon] = await Promise.all([
          GetWorldLevelName(path).catch(() => ""),
          GetWorldIconDataUrl(path).catch(() => ""),
        ]);
        return {
          content: { kind: "world", path, name: String(name || ""), icon: icon || DefaultWorldPreview },
          size,
          modTime,
        };
      }
      const info: any = await GetPackInfo(path).catch(() => null);
      return {
        content: {
          kind: kind as ResourceContentKind,
          path,
          name: String(info?.name || ""),
          description: String(info?.description || ""),
          icon: String(info?.iconDataUrl || ""),
        },
        version: info?.version || undefined,
        minEngineVersion: info?.minEngineVersion || undefined,
        size,
        modTime,
      };
    };
    load()
      .then((f) => {
        if (!cancelled) setFacts(f);
      })
      .catch((e) => {
        console.warn("Failed to read the resource", e);
        if (!cancelled) setFacts({});
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [kind, path, instanceName]);
  return { facts, loading };
};

/**
 * ResourceItemPage is the details page of a resource no market has: a
 * package installed from its own package file (?package=<id>), or a pack,
 * world or mod of the current instance (?kind=<kind>&path=<path or mod
 * folder>). It shows it as the market detail pages do: its head, then its
 * description and what it installed.
 */
const ResourceItemPage: React.FC = () => {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const [params] = useSearchParams();
  const packageId = params.get("package") || "";
  const kind = params.get("kind") || "";
  const path = params.get("path") || "";
  const { instanceName, loading: packagesLoading, packageFor, packageForPath, metaFor } =
    useFreshResourcePackages();
  const { facts, loading: factsLoading } = useLocalFacts(
    packageId ? "" : kind,
    packageId ? "" : path,
    instanceName,
  );
  const tabsRef = useRef<HTMLDivElement>(null);
  const [tab, setTab] = useState("description");

  const pkg = packageId
    ? packageFor(packageId)
    : kind === "mod"
      ? undefined
      : packageForPath(path);
  const meta = pkg ? metaFor(pkg.identifier) : undefined;

  const item: ResourceItem | null = useMemo(() => {
    if (packageId) return pkg ? resourceFromPackage(pkg, meta) : null;
    if (!facts) return null;
    if (facts.mod) return resourceFromMod(facts.mod);
    if (facts.content) return resourceFromContent(facts.content, pkg, meta);
    return null;
  }, [packageId, pkg, meta, facts]);

  // The README of the project's GitHub repository, when it has one.
  const repoRef = githubRepoRefOf(item?.links.source || item?.links.project);
  const readmeUrl = repoRef ? `https://github.com/${repoRef.owner}/${repoRef.repo}` : "";
  const [readme, setReadme] = useState("");
  const [readmeLoading, setReadmeLoading] = useState(false);
  useEffect(() => {
    setReadme("");
    if (!readmeUrl) return;
    let cancelled = false;
    setReadmeLoading(true);
    GetPackageReadme(readmeUrl)
      .then((text) => {
        if (!cancelled) setReadme(String(text || ""));
      })
      .catch((e) => console.warn("Failed to fetch README", e))
      .finally(() => {
        if (!cancelled) setReadmeLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [readmeUrl]);

  const loading = packageId ? packagesLoading && !pkg : factsLoading || !facts;
  const invalid = packageId ? false : !path || !(kind === "mod" || CONTENT_KINDS.has(kind));

  if (invalid || (!loading && !item)) {
    return (
      <PageContainer>
        <div className="flex flex-col items-center justify-center gap-4 py-24 text-muted">
          <p className="text-xl font-bold">{t("resource.not_found")}</p>
          <Button variant="secondary" onPress={() => navigate(-1)}>
            {t("common.back")}
          </Button>
        </div>
      </PageContainer>
    );
  }
  if (loading || !item) {
    return (
      <PageContainer>
        <div className="flex items-center justify-center gap-3 py-24 text-muted">
          <Spinner size="lg" />
          {t("common.loading")}
        </div>
      </PageContainer>
    );
  }

  const meta_: React.ReactNode[] = [];
  if (item.author) {
    meta_.push(
      <span className="flex items-center gap-1">
        <LuUser size={14} aria-hidden="true" />
        {item.author.url ? (
          <button
            type="button"
            className="font-medium text-foreground dark:text-zinc-200 hover:text-brand-600 hover:underline"
            onClick={() => void Browser.OpenURL(item.author!.url!)}
          >
            {t("catalog.by_author_inline", { author: item.author.name })}
          </button>
        ) : (
          <span className="font-medium text-foreground dark:text-zinc-200">
            {t("catalog.by_author_inline", { author: item.author.name })}
          </span>
        )}
      </span>,
    );
  }
  if (facts?.version || pkg?.version) {
    meta_.push(
      <span className="flex items-center gap-1">
        <LuTag size={14} aria-hidden="true" />
        {String(facts?.version || pkg?.version).replace(/^v/i, "")}
      </span>,
    );
  }
  if (facts?.size) {
    meta_.push(
      <span className="flex items-center gap-1" title={t("resource.size")}>
        <LuHardDrive size={14} aria-hidden="true" />
        {formatBytes(facts.size)}
      </span>,
    );
  }
  if (facts?.modTime) {
    meta_.push(
      <span className="flex items-center gap-1" title={t("resource.modified")}>
        <LuClock size={14} aria-hidden="true" />
        {formatDate(facts.modTime)}
      </span>,
    );
  }

  const description = item.summary || "";
  const members = pkg
    ? [
        ...pkg.folders.map((f) => ({ kind: "mods", name: f })),
        ...pkg.content.map((c) => ({ kind: c.kind, name: c.path })),
      ]
    : [];
  const localFacts: { label: string; value: string }[] = [];
  if (!packageId) {
    if (item.subtitle || facts?.content?.name) {
      localFacts.push({ label: t("resource.own_name"), value: stripMcText(facts?.content?.name || item.title) });
    }
    if (facts?.minEngineVersion) {
      localFacts.push({ label: t("resource.min_engine_version"), value: facts.minEngineVersion });
    }
    if (facts?.mod?.entry) localFacts.push({ label: t("resource.entry"), value: facts.mod.entry });
    if (facts?.mod?.type) localFacts.push({ label: t("resource.mod_type"), value: facts.mod.type });
    localFacts.push({ label: t("resource.path"), value: path });
  }

  const tabs = [
    {
      id: "description",
      label: t("common.details"),
      content: (
        <div className={README_PROSE_CLASS}>
          {readmeLoading ? (
            <div className="flex items-center justify-center py-12 gap-3 text-muted">
              <Spinner />
              {t("common.loading")}
            </div>
          ) : readme ? (
            <MarkdownReadme content={readme} repoRef={repoRef} scrollContainerRef={tabsRef} />
          ) : description ? (
            <p>{renderMcText(description)}</p>
          ) : (
            <p className="text-muted">{t("catalog.no_description")}</p>
          )}
        </div>
      ),
    },
    ...(localFacts.length > 0
      ? [
          {
            id: "local",
            label: t("resource.local_info"),
            content: (
              <dl className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-6 gap-y-2 text-sm">
                {localFacts.map((f) => (
                  <React.Fragment key={f.label}>
                    <dt className="text-muted">{f.label}</dt>
                    <dd className="font-mono break-all select-text">{f.value}</dd>
                  </React.Fragment>
                ))}
              </dl>
            ),
          },
        ]
      : []),
    ...(members.length > 0
      ? [
          {
            id: "members",
            label: t("resource.members"),
            content: (
              <ul className="flex flex-col gap-2 text-sm">
                {members.map((m) => (
                  <li key={`${m.kind}:${m.name}`} className="flex items-center gap-2 min-w-0">
                    <Chip size="sm" variant="soft">
                      <Chip.Label>{t(`packagespage.kind.${m.kind}`)}</Chip.Label>
                    </Chip>
                    <span className="truncate font-mono text-xs">{m.name}</span>
                  </li>
                ))}
              </ul>
            ),
          },
        ]
      : []),
  ];

  return (
    <PageContainer animate={false}>
      <div className="max-w-7xl mx-auto w-full flex flex-col gap-6" data-testid="resource-item-page">
        <ResourceDetailHero
          icon={<ResourceIcon srcs={item.icons} kind={item.kind} alt={stripMcText(item.title)} size="lg" />}
          title={renderMcText(item.title)}
          meta={meta_}
          chips={
            <>
              <ResourceSourceChip item={item} />
              <Chip size="sm" variant="secondary">
                <Chip.Label>{t(`resource.kind.${item.kind}`)}</Chip.Label>
              </Chip>
              <ResourceTags item={item} className="" max={8} />
            </>
          }
          description={item.subtitle ? renderMcText(item.subtitle) : undefined}
          aside={
            <>
              {!packageId && kind !== "mod" ? (
                <Button variant="secondary" onPress={() => openDirectory(path)}>
                  <FaFolderOpen />
                  {t("common.open_folder")}
                </Button>
              ) : null}
              {kind === "world" ? (
                <Button variant="secondary" onPress={() => navigate(routeTo.contentWorldEditor(path))}>
                  <FaEdit />
                  {t("common.edit")}
                </Button>
              ) : null}
              {item.links.project ? (
                <Button variant="secondary" onPress={() => void Browser.OpenURL(item.links.project!)}>
                  <LuGlobe />
                  {t("audit.mods.project_page")}
                </Button>
              ) : null}
              {pkg ? <InstalledPackagePanel identifier={pkg.identifier} /> : null}
            </>
          }
        />
        <ResourceDetailTabs
          ariaLabel={t("resource.details_aria_label")}
          selectedKey={tab}
          onSelectionChange={setTab}
          containerRef={tabsRef}
          tabs={tabs}
        />
      </div>
    </PageContainer>
  );
};

export default ResourceItemPage;
