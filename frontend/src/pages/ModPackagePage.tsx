import DefaultAppIcon from "@/assets/images/appicon.png";
import {
  ModalDescription,
  ModalDetails,
  ModalNotice,
  ModalProgress,
} from "@/components/ModalPrimitives";
import {
  Button,
  Card,
  Chip,
  Label,
  ListBox,
  Select,
  Skeleton,
  Spinner,
  Tabs,
  Tooltip,
  toast,
} from "@heroui/react";

import React, {
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import { useLocation, useNavigate, useParams } from "react-router-dom";
import { useTranslation } from "react-i18next";
import { useRouteTitle } from "@/hooks/useRouteTitle";
import { ProjectShareButton } from "@/components/ProjectShareButton";

import { Browser } from "@wailsio/runtime";
import { motion } from "framer-motion";
import ReactMarkdown, { type Components } from "react-markdown";
import remarkGfm from "remark-gfm";
import rehypeRaw from "rehype-raw";
import rehypeSanitize from "rehype-sanitize";
import rehypeSlug from "rehype-slug";
import {
  ModVersionList,
  type FileGameVersionState,
} from "@/components/ModVersionList";
import { shouldDisableAnimations } from "@/hooks/useAnimations";
import {
  LuClock,
  LuDownload,
  LuGamepad2,
  LuGlobe,
  LuScale,
  LuStar,
  LuUser,
} from "react-icons/lu";
import { ModTagChips } from "@/components/ModTagChips";
import {
  GetVersionLogoDataUrl,
  ListVersionMetas,
} from "bindings/github.com/liteldev/LeviLauncher/internal/app/versionservice";
import {
  FetchHistoricalVersions,
  GetPackageReadme,
  InstallPackage,
  IsMirrorEnabled,
} from "bindings/github.com/liteldev/LeviLauncher/internal/app/minecraft";
import { pickSetupTarget } from "@/utils/modIntelligenceResolver";
import { PageContainer } from "@/components/PageContainer";
import { UnifiedModal } from "@/components/UnifiedModal";
import { COMPONENT_STYLES } from "@/constants/componentStyles";
import { LAYOUT } from "@/constants/layout";
import { cn } from "@/utils/cn";
import { readCurrentVersionName } from "@/utils/currentVersion";
import { useCurrentVersion } from "@/utils/CurrentVersionContext";
import { useLeviLamina } from "@/utils/LeviLaminaContext";
import { useModIntelligence } from "@/utils/ModIntelligenceContext";
import { formatDateStr } from "@/utils/formatting";
import {
  PackageTaskProgress,
  usePackageTaskProgress,
  usePackageTaskConsole,
} from "@/utils/PackageTaskConsoleContext";
import { compareVersions } from "@/utils/version";
import { ROUTES } from "@/constants/routes";
import {
  normalizeIdentifierLookupKey,
  type PackageInstallState,
} from "@/utils/modIntelligenceResolver";
import {
  fetchPackageDetail,
  isLeviLaminaVersionCompatible,
  resolveSupportedGameVersionsByLLRanges,
  type PackageDetail,
  type PackageFileInfo,
  type PackageVariantDetail,
} from "@/utils/content";
import {
  LAUNCHER_PLATFORM,
  licenseFamily,
  licenseOf,
  ownerUrl,
} from "@/utils/modCatalog";

import { AdaptiveSelectPopover } from "@/components/AdaptivePopover";
import { BalancedTabList } from "@/components/BalancedTabList";
type GithubRepoRef = {
  owner: string;
  repo: string;
};

const LEVIMC_MODS_PAGE_BASE = "https://levimc.org/mods/";

/**
 * The mod's page on levimc.org, friendlier for players than its GitHub
 * repository (#165): the catalogue's own `url` when it is a levimc.org page,
 * else `https://levimc.org/mods/<id>/` (the id's path segments as-is, as the
 * site builds it), else the source repository.
 */
const modSiteUrlOf = (pkg: PackageDetail): string => {
  try {
    const parsed = new URL(String(pkg.url || "").trim());
    if (
      parsed.protocol === "https:" &&
      (parsed.hostname === "levimc.org" ||
        parsed.hostname.endsWith(".levimc.org"))
    ) {
      return parsed.toString();
    }
  } catch {
    // Not a URL: build one from the id below.
  }
  const segments = String(pkg.identifier || "")
    .trim()
    .replace(/^https?:\/\//i, "")
    .split("/")
    .filter(Boolean);
  if (segments.length >= 2) {
    try {
      return new URL(
        `${segments.map(encodeURIComponent).join("/")}/`,
        LEVIMC_MODS_PAGE_BASE,
      ).toString();
    } catch {
      // Fall through to the repository.
    }
  }
  return pkg.projectUrl || "";
};

type InstanceLLState = {
  installed: boolean;
  explicitInstalled: boolean;
  installedVersion: string;
  error: string;
  loading: boolean;
};

type InstancePackageState = InstanceLLState;
type InstallDialogActionKind =
  | "install"
  | "upgrade"
  | "downgrade"
  | "reinstall";

const EMPTY_INSTANCE_LL_STATE: InstanceLLState = {
  installed: false,
  explicitInstalled: false,
  installedVersion: "",
  error: "",
  loading: false,
};

const INSTALL_DIALOG_ACTION_LABEL_KEYS: Record<
  InstallDialogActionKind,
  string
> = {
  install: "catalog.files.install",
  upgrade: "catalog.files.upgrade",
  downgrade: "catalog.files.downgrade",
  reinstall: "catalog.files.reinstall",
};

const INSTALL_DIALOG_ACTION_SUCCESS_KEYS: Record<
  InstallDialogActionKind,
  string
> = {
  install: "catalog.files.install_success",
  upgrade: "catalog.files.upgrade_success",
  downgrade: "catalog.files.downgrade_success",
  reinstall: "catalog.files.reinstall_success",
};

/** A variant's name; the default variant `""` is shown as `defaultLabel`. */
const getVariantDisplayLabel = (
  variant: Pick<PackageVariantDetail, "key"> | null | undefined,
  defaultLabel: string,
): string => {
  const variantKey = String(variant?.key || "").trim();
  return variantKey || defaultLabel;
};

const hasUrlScheme = (value: string): boolean =>
  /^[a-zA-Z][a-zA-Z\d+.-]*:/.test(value);

const resolveMarkdownUrl = (
  rawUrl: string | undefined,
  repoRef: GithubRepoRef | null,
  target: "link" | "image",
): string => {
  const raw = String(rawUrl || "").trim();
  if (!raw) return "";
  if (raw.startsWith("#")) return raw;
  if (raw.startsWith("//")) return `https:${raw}`;
  if (hasUrlScheme(raw)) return raw;
  if (!repoRef) return raw;

  const root = target === "image" ? "raw.githubusercontent.com" : "github.com";
  const type = target === "image" ? "HEAD" : "blob/HEAD";
  const base = `https://${root}/${repoRef.owner}/${repoRef.repo}/${type}/`;
  const normalized = raw.startsWith("/") ? raw.slice(1) : raw;

  try {
    return new URL(normalized, base).toString();
  } catch {
    return raw;
  }
};

const isBadgeImage = (src: string): boolean =>
  /(?:^|\/\/)img\.shields\.io\//i.test(src);

const slugifyHeading = (value: string): string => {
  const slug = value
    .trim()
    .toLowerCase()
    .replace(/[^\p{L}\p{N}\s-]/gu, "")
    .replace(/\s+/g, "-")
    .replace(/-+/g, "-")
    .replace(/^-|-$/g, "");
  return slug || "section";
};

const decodeHash = (href: string): string => {
  const raw = href.startsWith("#") ? href.slice(1) : href;
  try {
    return decodeURIComponent(raw).trim();
  } catch {
    return raw.trim();
  }
};

const isOpenableExternalUrl = (href: string): boolean => {
  try {
    const parsed = new URL(href);
    return (
      parsed.protocol === "http:" ||
      parsed.protocol === "https:" ||
      parsed.protocol === "mailto:"
    );
  } catch {
    return false;
  }
};

const getErrorCode = (value: unknown): string => {
  const source =
    typeof value === "string"
      ? value
      : value instanceof Error
        ? value.message
        : String(value || "");
  const raw = source.trim();
  if (!raw) return "";
  const match = raw.match(/ERR_[A-Z0-9_]+/);
  return match ? match[0] : raw;
};

const ModPackagePage: React.FC = () => {
  const { id } = useParams<{ id: string }>();
  const location = useLocation();
  const navigate = useNavigate();
  const { t } = useTranslation();
  const { runWithPackageTask } = usePackageTaskConsole();
  const pkgProgress = usePackageTaskProgress();
  const { currentVersionName } = useCurrentVersion();
  const {
    gameToLLVersions,
    mappingAvailable,
    mappingInitialized,
    loading: llMappingLoading,
    normalizeGameVersion,
  } = useLeviLamina();
  const {
    ensureInstanceHydrated,
    getInstanceSnapshot,
    ensurePackageInstallState,
    refreshInstance,
    snapshotRevision,
  } = useModIntelligence();

  const [pkg, setPkg] = useState<PackageDetail | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [selectedTab, setSelectedTab] = useState<string>("description");
  const [readmeContent, setReadmeContent] = useState<string>("");
  const [readmeLoading, setReadmeLoading] = useState<boolean>(false);
  const [instanceOptions, setInstanceOptions] = useState<string[]>([]);
  const [selectedInstance, setSelectedInstance] = useState<string>("");
  const [instanceGameVersions, setInstanceGameVersions] = useState<
    Record<string, string>
  >({});
  const [instanceLogos, setInstanceLogos] = useState<Record<string, string>>(
    {},
  );
  const [instanceLLStates, setInstanceLLStates] = useState<
    Record<string, InstanceLLState>
  >({});
  const [instancePackageStates, setInstancePackageStates] = useState<
    Record<string, InstancePackageState>
  >({});
  const [installDialogSelectedInstance, setInstallDialogSelectedInstance] =
    useState<string>("");
  const [installDialogOpen, setInstallDialogOpen] = useState<boolean>(false);
  const [installDialogTriggerVersion, setInstallDialogTriggerVersion] =
    useState<string>("");
  const [selectedVariantIdentifier, setSelectedVariantIdentifier] =
    useState<string>("");
  const [actionRunning, setActionRunning] = useState<boolean>(false);
  const [instancesLoaded, setInstancesLoaded] = useState<boolean>(false);
  // The install dialog was opened by a levilauncher:// link.
  const [linkDialog, setLinkDialog] = useState<boolean>(false);
  // Why a levilauncher:// link could not open the install dialog.
  const [linkProblem, setLinkProblem] = useState<string>("");
  const handledLinkKeyRef = useRef<string>("");

  const tabsRef = useRef<HTMLDivElement>(null);
  const mappingUnavailable = mappingInitialized && !mappingAvailable;
  const mappingReady = mappingInitialized && !llMappingLoading;

  const identifier = useMemo(() => {
    const raw = String(id || "");
    try {
      return decodeURIComponent(raw);
    } catch {
      return raw;
    }
  }, [id]);
  useRouteTitle(
    !loading &&
      !error &&
      Boolean(pkg?.identifier) &&
      normalizeIdentifierLookupKey(pkg?.identifier || "") ===
        normalizeIdentifierLookupKey(identifier)
      ? pkg?.name
      : undefined,
  );

  const githubRepoRef = useMemo<GithubRepoRef | null>(() => {
    if (!pkg?.projectUrl) return null;
    try {
      const url = new URL(pkg.projectUrl);
      if (url.hostname !== "github.com") return null;
      const [owner, repo] = url.pathname.split("/").filter(Boolean);
      if (!owner || !repo) return null;
      return { owner, repo };
    } catch {
      return null;
    }
  }, [pkg?.projectUrl]);

  const siteUrl = useMemo(() => (pkg ? modSiteUrlOf(pkg) : ""), [pkg]);

  const markdownComponents = useMemo<Components>(() => {
    return {
      img: ({ src, alt, className, node: _node, ...props }) => {
        const resolvedSrc = resolveMarkdownUrl(src, githubRepoRef, "image");
        const badge = isBadgeImage(resolvedSrc);
        return (
          <img
            {...props}
            src={resolvedSrc}
            alt={alt || ""}
            loading="lazy"
            className={cn(
              className,
              "max-w-full h-auto",
              badge
                ? "!inline-block !align-middle !my-0 !mx-0 !rounded-none"
                : "inline-block align-middle rounded-lg",
            )}
          />
        );
      },
      a: ({ href, children, className, node: _node, ...props }) => {
        const resolvedHref = resolveMarkdownUrl(href, githubRepoRef, "link");
        const isHashAnchor = resolvedHref.startsWith("#");
        return (
          <a
            {...props}
            href={resolvedHref || href}
            target={isHashAnchor ? undefined : "_blank"}
            rel={isHashAnchor ? undefined : "noreferrer"}
            className={cn(className, "text-brand-600 dark:text-brand-500")}
            onClick={(event) => {
              if (!resolvedHref) return;
              if (isHashAnchor) {
                event.preventDefault();
                const anchor = decodeHash(resolvedHref);
                if (!anchor) return;

                const candidates = [
                  anchor,
                  anchor.toLowerCase(),
                  slugifyHeading(anchor),
                ];
                for (const candidate of candidates) {
                  const target = tabsRef.current?.querySelector(
                    `[id="${CSS.escape(candidate)}"], [id="${CSS.escape(`user-content-${candidate}`)}"]`,
                  );
                  if (!(target instanceof HTMLElement)) continue;
                  target.scrollIntoView({
                    behavior: shouldDisableAnimations() ? "auto" : "smooth",
                    block: "start",
                  });
                  break;
                }
                return;
              }

              if (!isOpenableExternalUrl(resolvedHref)) return;
              event.preventDefault();
              Browser.OpenURL(resolvedHref);
            }}
          >
            {children}
          </a>
        );
      },
    };
  }, [githubRepoRef]);

  const resolveErrorText = useCallback(
    (value: unknown) => {
      const code = getErrorCode(value);
      if (!code) return t("common.error");

      const translatedByErrorCode = t(`errors.${code}`);
      if (translatedByErrorCode !== `errors.${code}`) {
        return translatedByErrorCode;
      }

      const translatedByKey = t(code);
      if (translatedByKey !== code) {
        return translatedByKey;
      }

      return code;
    },
    [t],
  );

  const toInstanceState = useCallback(
    (
      value: PackageInstallState | null | undefined,
      loading = false,
    ): InstanceLLState => ({
      installed: Boolean(value?.installed),
      explicitInstalled: Boolean(value?.explicitInstalled),
      installedVersion: String(value?.installedVersion || "").trim(),
      error: String(value?.error || "").trim(),
      loading,
    }),
    [],
  );

  const queryInstanceLLState = useCallback(
    async (instanceName: string): Promise<InstanceLLState> => {
      const normalizedName = String(instanceName || "").trim();
      if (!normalizedName) {
        return {
          ...EMPTY_INSTANCE_LL_STATE,
          error: "ERR_TARGET_NOT_FOUND",
        };
      }

      try {
        await ensureInstanceHydrated(normalizedName, {
          background: true,
          reason: "pkg-package-query-ll",
        });
        const snapshot = getInstanceSnapshot(normalizedName);
        if (snapshot?.llState) {
          return toInstanceState(snapshot.llState);
        }
        return {
          ...EMPTY_INSTANCE_LL_STATE,
          error: "ERR_PKG_QUERY_FAILED",
        };
      } catch (queryError) {
        return {
          ...EMPTY_INSTANCE_LL_STATE,
          error: getErrorCode(queryError) || "ERR_PKG_QUERY_FAILED",
        };
      }
    },
    [ensureInstanceHydrated, getInstanceSnapshot, toInstanceState],
  );

  const queryInstancePackageState = useCallback(
    async (
      instanceName: string,
      packageIdentifier: string,
    ): Promise<InstancePackageState> => {
      const normalizedName = String(instanceName || "").trim();
      const normalizedIdentifier = String(packageIdentifier || "").trim();
      if (!normalizedName) {
        return {
          ...EMPTY_INSTANCE_LL_STATE,
          error: "ERR_TARGET_NOT_FOUND",
        };
      }
      if (!normalizedIdentifier) {
        return {
          ...EMPTY_INSTANCE_LL_STATE,
          error: "ERR_PKG_INVALID_IDENTIFIER",
        };
      }

      try {
        const state = await ensurePackageInstallState(
          normalizedName,
          normalizedIdentifier,
        );
        return toInstanceState(state);
      } catch (queryError) {
        return {
          ...EMPTY_INSTANCE_LL_STATE,
          error: getErrorCode(queryError) || "ERR_PKG_QUERY_FAILED",
        };
      }
    },
    [ensurePackageInstallState, toInstanceState],
  );

  const loadPackage = useCallback(
    async (targetIdentifier: string, forceRefresh = false) => {
      setLoading(true);
      setError("");

      try {
        const detail = await fetchPackageDetail(targetIdentifier, {
          forceRefresh,
        });
        setPkg(detail);
      } catch (err) {
        console.error(err);
        setPkg(null);
        setError(t("common.load_failed"));
      } finally {
        setLoading(false);
      }
    },
    [t],
  );

  useEffect(() => {
    if (!identifier) {
      setPkg(null);
      setLoading(false);
      return;
    }
    void loadPackage(identifier);
  }, [identifier, loadPackage]);

  useEffect(() => {
    if (!pkg?.projectUrl) {
      setReadmeContent("");
      setReadmeLoading(false);
      return;
    }

    let cancelled = false;
    setReadmeContent("");
    setReadmeLoading(true);

    const fetchReadme = async () => {
      try {
        const text = await GetPackageReadme(pkg.projectUrl);
        if (cancelled) return;
        setReadmeContent(String(text || ""));
        return;
      } catch (readmeError) {
        console.warn("Failed to fetch README", readmeError);
      }

      if (!cancelled) {
        setReadmeContent("");
      }
    };

    void fetchReadme().finally(() => {
      if (!cancelled) {
        setReadmeLoading(false);
      }
    });

    return () => {
      cancelled = true;
    };
  }, [pkg?.projectUrl]);

  useEffect(() => {
    let cancelled = false;

    const loadInstances = async () => {
      try {
        const metas = await ListVersionMetas();
        const names: string[] = [];
        const gameVersionMap: Record<string, string> = {};
        if (Array.isArray(metas)) {
          for (const meta of metas as any[]) {
            const name = String(meta?.name || "").trim();
            if (!name) continue;
            names.push(name);
            gameVersionMap[name] = String(meta?.gameVersion || "").trim();
          }
        }

        if (cancelled) return;
        setInstanceOptions(names);
        setInstanceGameVersions(gameVersionMap);
        setInstancesLoaded(true);
        const logoMap: Record<string, string> = {};
        await Promise.all(
          names.map(async (name) => {
            try {
              const logoUrl = await GetVersionLogoDataUrl(name);
              if (logoUrl) {
                logoMap[name] = logoUrl;
              }
            } catch (logoError) {
              console.warn("Failed to fetch logo for", name, logoError);
            }
          }),
        );
        if (!cancelled) {
          setInstanceLogos(logoMap);
        }
        setSelectedInstance((prev) => {
          if (prev && names.includes(prev)) {
            return prev;
          }
          const current = (
            String(currentVersionName || "").trim() ||
            readCurrentVersionName().trim()
          ).trim();
          if (current && names.includes(current)) {
            return current;
          }
          return names[0] || "";
        });

        if (names.length === 0) {
          setInstanceLLStates({});
          return;
        }

        setInstanceLLStates((prev) => {
          const next = { ...prev };
          for (const name of names) {
            next[name] = {
              ...(next[name] || EMPTY_INSTANCE_LL_STATE),
              loading: true,
              error: "",
            };
          }
          return next;
        });

        const llEntries = await Promise.all(
          names.map(
            async (name) => [name, await queryInstanceLLState(name)] as const,
          ),
        );
        if (cancelled) return;
        setInstanceLLStates((prev) => {
          const next = { ...prev };
          for (const [name, llState] of llEntries) {
            next[name] = llState;
          }
          return next;
        });
      } catch {
        if (cancelled) return;
        setInstanceOptions([]);
        setInstanceGameVersions({});
        setInstanceLogos({});
        setInstanceLLStates({});
        setSelectedInstance("");
        setInstancesLoaded(true);
      }
    };

    void loadInstances();
    return () => {
      cancelled = true;
    };
  }, [currentVersionName, queryInstanceLLState]);

  useEffect(() => {
    if (instanceOptions.length === 0) return;

    setInstanceLLStates((prev) => {
      let changed = false;
      const next = { ...prev };
      for (const name of instanceOptions) {
        const snapshot = getInstanceSnapshot(name);
        if (!snapshot?.llState) continue;
        const incoming = toInstanceState(snapshot.llState);
        const existing = next[name];
        if (
          existing &&
          existing.installed === incoming.installed &&
          existing.explicitInstalled === incoming.explicitInstalled &&
          existing.installedVersion === incoming.installedVersion &&
          existing.error === incoming.error &&
          existing.loading === incoming.loading
        ) {
          continue;
        }
        next[name] = incoming;
        changed = true;
      }
      return changed ? next : prev;
    });
  }, [getInstanceSnapshot, instanceOptions, snapshotRevision, toInstanceState]);

  const routeVariantIdentifier = useMemo<string>(() => {
    const raw = String(identifier || "").trim();
    return raw.includes("#") ? raw : "";
  }, [identifier]);

  const packageVariants = useMemo<PackageVariantDetail[]>(
    () => pkg?.variantDetails || [],
    [pkg?.variantDetails],
  );

  // Only variants with an entry for the launcher's side and platform are
  // listed (content.ts), so every one can be installed.
  const visiblePackageVariants = packageVariants;

  const activeVariant = useMemo<PackageVariantDetail | null>(() => {
    if (visiblePackageVariants.length === 0) return null;

    const candidates = [selectedVariantIdentifier, routeVariantIdentifier]
      .map((value) =>
        String(value || "")
          .trim()
          .toLowerCase(),
      )
      .filter(Boolean);
    for (const candidate of candidates) {
      const matched = visiblePackageVariants.find(
        (variant) =>
          String(variant.packageIdentifier || "")
            .trim()
            .toLowerCase() === candidate,
      );
      if (matched) return matched;
    }

    // Rule A2's choice (client, then the default "", then by name).
    const preferredVariant = visiblePackageVariants.find(
      (variant) => variant.key === pkg?.preferredVariantKey,
    );
    if (preferredVariant) return preferredVariant;

    return visiblePackageVariants[0] || null;
  }, [
    visiblePackageVariants,
    pkg?.preferredVariantKey,
    routeVariantIdentifier,
    selectedVariantIdentifier,
  ]);

  const activePackageIdentifier = useMemo<string>(
    () =>
      String(activeVariant?.packageIdentifier || pkg?.identifier || "").trim(),
    [activeVariant?.packageIdentifier, pkg?.identifier],
  );

  const activeVariantDisplayLabel = useMemo<string>(
    () => getVariantDisplayLabel(activeVariant, t("catalog.variant_default")),
    [activeVariant, t],
  );

  /** A dependency key's mod name (`<id>#<variant>` → `Name#variant`), from the detail's dependencies. */
  const dependencyName = useCallback(
    (key: string): string => {
      const hash = key.indexOf("#");
      const id = hash < 0 ? key : key.slice(0, hash);
      const variant = hash < 0 ? "" : key.slice(hash);
      const ref = pkg?.detail?.dependencies[id.toLowerCase()];
      return ref?.name ? `${ref.name}${variant}` : key;
    },
    [pkg?.detail],
  );

  const activeVariantFiles = useMemo<PackageFileInfo[]>(
    () => activeVariant?.files || pkg?.files || [],
    [activeVariant?.files, pkg?.files],
  );

  const filesWithGameVersionState = useMemo<FileGameVersionState[]>(
    () =>
      activeVariantFiles.map((file) => {
        const hasLLRequirement = file.llDependencyRanges.length > 0;
        const supportedGameVersions = hasLLRequirement
          ? resolveSupportedGameVersionsByLLRanges(
              file.llDependencyRanges,
              gameToLLVersions,
            )
          : [];

        return {
          file,
          supportedGameVersions,
          hasLLRequirement,
        };
      }),
    [activeVariantFiles, gameToLLVersions],
  );

  const installDialogFileState = useMemo<FileGameVersionState | null>(() => {
    if (!installDialogTriggerVersion) return null;
    return (
      filesWithGameVersionState.find(
        (state) => state.file.version === installDialogTriggerVersion,
      ) || null
    );
  }, [filesWithGameVersionState, installDialogTriggerVersion]);

  const installDialogInstanceGameVersion = useMemo<string>(() => {
    const raw = instanceGameVersions[installDialogSelectedInstance] || "";
    return normalizeGameVersion(raw);
  }, [instanceGameVersions, installDialogSelectedInstance]);

  const dialogRequiresLL = Boolean(installDialogFileState?.hasLLRequirement);

  // The release GDK builds that can be downloaded, read once a version that
  // needs another game is chosen: a new instance of such a build can run it.
  const [gdkReleaseVersions, setGdkReleaseVersions] = useState<
    string[] | null
  >(null);
  const gdkReleaseVersionsRequested = useRef(false);

  const dialogInstancePackageState =
    useMemo<InstancePackageState | null>(() => {
      const instanceName = String(installDialogSelectedInstance || "").trim();
      if (!instanceName) return null;
      return instancePackageStates[instanceName] || null;
    }, [installDialogSelectedInstance, instancePackageStates]);

  const dialogInstalledPackageVersion = useMemo<string>(() => {
    const installedVersion = String(
      dialogInstancePackageState?.installedVersion || "",
    ).trim();
    if (!dialogInstancePackageState?.installed || !installedVersion) return "";
    return installedVersion;
  }, [dialogInstancePackageState]);

  const dialogPackageStateLoading = Boolean(
    dialogInstancePackageState?.loading,
  );

  const installDialogActionKind = useMemo<InstallDialogActionKind>(() => {
    if (!installDialogTriggerVersion || dialogPackageStateLoading) {
      return "install";
    }
    if (!dialogInstancePackageState?.installed) {
      return "install";
    }
    if (!dialogInstalledPackageVersion) {
      return "reinstall";
    }

    const versionCompare = compareVersions(
      installDialogTriggerVersion,
      dialogInstalledPackageVersion,
    );
    if (versionCompare > 0) return "upgrade";
    if (versionCompare < 0) return "downgrade";
    return "reinstall";
  }, [
    dialogInstalledPackageVersion,
    dialogInstancePackageState?.installed,
    dialogPackageStateLoading,
    installDialogTriggerVersion,
  ]);

  const installDialogActionLabelKey =
    INSTALL_DIALOG_ACTION_LABEL_KEYS[installDialogActionKind];
  const installDialogSuccessKey =
    INSTALL_DIALOG_ACTION_SUCCESS_KEYS[installDialogActionKind];

  const dialogInstanceLLState = useMemo<InstanceLLState | null>(() => {
    const instanceName = String(installDialogSelectedInstance || "").trim();
    if (!instanceName) return null;
    return instanceLLStates[instanceName] || null;
  }, [instanceLLStates, installDialogSelectedInstance]);

  const dialogLLStateLoading =
    dialogRequiresLL &&
    (!dialogInstanceLLState || dialogInstanceLLState.loading);
  const dialogLLInstalled = Boolean(dialogInstanceLLState?.installed);
  const dialogLLVersion = String(
    dialogInstanceLLState?.installedVersion || "",
  ).trim();

  const installDialogGameVersionCompatible = useMemo<boolean>(() => {
    if (!installDialogFileState) return false;
    if (!installDialogFileState.hasLLRequirement) return true;
    if (!mappingAvailable) return false;
    if (!installDialogInstanceGameVersion) return false;

    const supported = new Set(installDialogFileState.supportedGameVersions);
    return supported.has(installDialogInstanceGameVersion);
  }, [
    installDialogFileState,
    installDialogInstanceGameVersion,
    mappingAvailable,
  ]);

  // A version the instance's game cannot run needs another game, not
  // LeviLamina: the loader hints and the loader page do not apply then.
  const dialogGameIncompatible =
    dialogRequiresLL &&
    mappingReady &&
    mappingAvailable &&
    Boolean(installDialogInstanceGameVersion) &&
    !installDialogGameVersionCompatible;

  const installDialogPrimaryActionLabelKey = useMemo<string>(() => {
    if (
      dialogRequiresLL &&
      !dialogGameIncompatible &&
      !dialogLLStateLoading &&
      !dialogLLInstalled
    ) {
      return "catalog.files.redirect";
    }
    return installDialogActionLabelKey;
  }, [
    dialogGameIncompatible,
    dialogLLInstalled,
    dialogLLStateLoading,
    dialogRequiresLL,
    installDialogActionLabelKey,
  ]);

  const dialogInstalledLLCompatible = useMemo<boolean>(() => {
    if (!dialogRequiresLL) return true;
    if (!dialogLLInstalled || !dialogLLVersion || !installDialogFileState) {
      return false;
    }
    return isLeviLaminaVersionCompatible(
      dialogLLVersion,
      installDialogFileState.file.llDependencyRanges,
    );
  }, [
    dialogRequiresLL,
    dialogLLInstalled,
    dialogLLVersion,
    installDialogFileState,
  ]);

  useEffect(() => {
    const instanceName = String(installDialogSelectedInstance || "").trim();
    if (!instanceName) return;
    const existingState = instanceLLStates[instanceName];
    if (existingState && !existingState.loading) return;

    let cancelled = false;
    setInstanceLLStates((prev) => ({
      ...prev,
      [instanceName]: {
        ...EMPTY_INSTANCE_LL_STATE,
        loading: true,
      },
    }));

    const run = async () => {
      const llState = await queryInstanceLLState(instanceName);
      if (cancelled) return;
      setInstanceLLStates((prev) => ({
        ...prev,
        [instanceName]: llState,
      }));
    };
    void run();

    return () => {
      cancelled = true;
    };
  }, [installDialogSelectedInstance, queryInstanceLLState]);

  useEffect(() => {
    setSelectedVariantIdentifier("");
  }, [pkg?.identifier]);

  useEffect(() => {
    setInstancePackageStates({});
  }, [activePackageIdentifier]);

  useEffect(() => {
    const instanceName = String(installDialogSelectedInstance || "").trim();
    const packageIdentifier = activePackageIdentifier;
    if (!installDialogOpen || !instanceName || !packageIdentifier) return;
    const existingState = instancePackageStates[instanceName];
    if (existingState && !existingState.loading) return;

    let cancelled = false;
    setInstancePackageStates((prev) => ({
      ...prev,
      [instanceName]: {
        ...EMPTY_INSTANCE_LL_STATE,
        loading: true,
      },
    }));

    const run = async () => {
      const state = await queryInstancePackageState(
        instanceName,
        packageIdentifier,
      );
      if (cancelled) return;
      setInstancePackageStates((prev) => ({
        ...prev,
        [instanceName]: state,
      }));
    };
    void run();

    return () => {
      cancelled = true;
    };
  }, [
    activePackageIdentifier,
    installDialogOpen,
    installDialogSelectedInstance,
    queryInstancePackageState,
  ]);

  const dialogNeedsOtherGame =
    installDialogOpen &&
    Boolean(installDialogFileState?.hasLLRequirement) &&
    mappingReady &&
    mappingAvailable &&
    !installDialogGameVersionCompatible;

  useEffect(() => {
    if (!dialogNeedsOtherGame || gdkReleaseVersionsRequested.current) return;
    gdkReleaseVersionsRequested.current = true;
    void (async () => {
      try {
        const preferCN = await IsMirrorEnabled();
        const data: any = await FetchHistoricalVersions(preferCN);
        if (!data?._source) throw new Error("version catalog unavailable");
        setGdkReleaseVersions(
          (data.releaseVersions || [])
            .map((v: any) =>
              String(v?.version || "").replace(/^Release\s*/, "").trim(),
            )
            .filter(Boolean),
        );
      } catch (e) {
        console.error("FetchHistoricalVersions failed", e);
        gdkReleaseVersionsRequested.current = false;
      }
    })();
  }, [dialogNeedsOtherGame]);

  // The game and LeviLamina of a new instance on which the chosen version
  // runs, as the package manager sets up the game of a pack.
  const dialogSetupTarget = useMemo(() => {
    if (!dialogNeedsOtherGame || !gdkReleaseVersions) return null;
    return pickSetupTarget({
      llRanges: installDialogFileState?.file.llDependencyRanges || [],
      gameToLLVersions,
      availableGames: gdkReleaseVersions,
    });
  }, [
    dialogNeedsOtherGame,
    gameToLLVersions,
    gdkReleaseVersions,
    installDialogFileState,
  ]);

  const handleCreateInstanceForVersion = useCallback(() => {
    if (!dialogSetupTarget || !installDialogTriggerVersion) return;
    setInstallDialogOpen(false);
    navigate(ROUTES.install, {
      state: {
        mirrorVersion: dialogSetupTarget.gameVersion,
        mirrorType: "Release",
        packageType: "gdk",
        isLeviLaminaSupported: true,
        llVersion: dialogSetupTarget.llVersion,
        pendingPackage: {
          identifier: activePackageIdentifier,
          name: pkg?.name || activePackageIdentifier,
          version: installDialogTriggerVersion,
        },
        returnTo: `${location.pathname}${location.search}`,
      },
    });
  }, [
    activePackageIdentifier,
    dialogSetupTarget,
    installDialogTriggerVersion,
    location.pathname,
    location.search,
    navigate,
    pkg?.name,
  ]);

  const installDialogVersionInstallable = useMemo<boolean>(() => {
    if (!installDialogFileState) return false;
    if (dialogRequiresLL && !mappingAvailable) return false;
    if (!installDialogGameVersionCompatible) return false;
    if (!dialogRequiresLL) return true;
    if (dialogLLStateLoading) return false;

    if (dialogLLInstalled) {
      return dialogInstalledLLCompatible;
    }

    return true;
  }, [
    installDialogFileState,
    installDialogGameVersionCompatible,
    dialogRequiresLL,
    dialogLLStateLoading,
    dialogLLInstalled,
    dialogInstalledLLCompatible,
    mappingAvailable,
  ]);

  const redirectToInstanceLoaderSettings = useCallback(
    (instanceName: string) => {
      const normalizedName = String(instanceName || "").trim();
      if (!normalizedName) return;

      setInstallDialogOpen(false);
      setInstallDialogTriggerVersion("");
      toast(t("common.tip"), {
        variant: "warning",
        description: t("catalog.files.ll_missing_redirect_to_loader"),
        timeout: 2000,
      });
      navigate(ROUTES.instanceSettings, {
        state: {
          name: normalizedName,
          returnTo: `${location.pathname}${location.search}`,
          tab: "loader",
        },
      });
    },
    [location.pathname, location.search, navigate, t],
  );

  const openInstallDialog = useCallback(
    (version: string) => {
      const normalized = String(version || "").trim();
      if (!normalized) return;

      setInstallDialogTriggerVersion(normalized);
      setInstallDialogSelectedInstance((prev) => {
        if (prev && instanceOptions.includes(prev)) {
          return prev;
        }
        if (selectedInstance && instanceOptions.includes(selectedInstance)) {
          return selectedInstance;
        }
        return instanceOptions[0] || "";
      });
      setInstallDialogOpen(true);
    },
    [instanceOptions, selectedInstance],
  );

  const closeInstallDialog = useCallback(() => {
    if (actionRunning) return;
    setInstallDialogOpen(false);
    setInstallDialogTriggerVersion("");
  }, [actionRunning]);

  useEffect(() => {
    if (!installDialogOpen) setLinkDialog(false);
  }, [installDialogOpen]);

  // A levilauncher:// link (useDeepLinks) opens this page with `link=1`, the
  // version in `version` and the variant after `#` in the id. It only opens
  // the install dialog; the user picks the instance and confirms.
  const linkRequest = useMemo<{ version: string; variant: string } | null>(() => {
    const params = new URLSearchParams(location.search);
    if (params.get("link") !== "1") return null;
    const hash = identifier.indexOf("#");
    return {
      version: String(params.get("version") || "").trim(),
      variant: hash < 0 ? "" : identifier.slice(hash + 1).trim(),
    };
  }, [identifier, location.search]);

  useEffect(() => {
    setLinkProblem("");
  }, [location.key]);

  useEffect(() => {
    if (!linkRequest || loading || !instancesLoaded) return;
    if (handledLinkKeyRef.current === location.key) return;
    // A link for a mod that is not in the catalogue, or a catalogue that
    // could not be loaded, is reported by the page itself.
    if (!pkg || error) return;
    if (
      normalizeIdentifierLookupKey(pkg.identifier || "") !==
      normalizeIdentifierLookupKey(identifier.split("#")[0])
    ) {
      return;
    }
    handledLinkKeyRef.current = location.key;

    const name = pkg.name || pkg.identifier;
    if (
      linkRequest.variant &&
      !visiblePackageVariants.some((variant) => variant.key === linkRequest.variant)
    ) {
      setLinkProblem(
        t("deeplink.variant_unavailable", {
          variant: linkRequest.variant,
          name,
          platform: LAUNCHER_PLATFORM,
        }),
      );
      return;
    }
    let version = linkRequest.version;
    if (version) {
      if (!activeVariantFiles.some((file) => file.version === version)) {
        setLinkProblem(
          t("deeplink.version_unavailable", {
            version,
            name,
            platform: LAUNCHER_PLATFORM,
          }),
        );
        return;
      }
    } else {
      const newest = (files: PackageFileInfo[]) =>
        files
          .map((file) => file.version)
          .sort((a, b) => compareVersions(b, a))[0] || "";
      version =
        newest(activeVariantFiles.filter((file) => !file.prerelease)) ||
        newest(activeVariantFiles);
      if (!version) {
        setLinkProblem(
          t("deeplink.no_installable_version", {
            name,
            platform: LAUNCHER_PLATFORM,
          }),
        );
        return;
      }
    }
    if (instanceOptions.length === 0) {
      setLinkProblem(t("deeplink.no_instances"));
      return;
    }
    setLinkDialog(true);
    openInstallDialog(version);
  }, [
    activeVariantFiles,
    error,
    identifier,
    instanceOptions.length,
    instancesLoaded,
    linkRequest,
    loading,
    location.key,
    openInstallDialog,
    pkg,
    t,
    visiblePackageVariants,
  ]);

  /**
   * Whether an instance runs a game version the dialog's version supports:
   * from LeviLamina's game-version mapping when the version needs
   * LeviLamina, else from the catalogue's `gameVersions` (any when empty).
   */
  const isInstanceCompatible = useCallback(
    (instanceName: string): boolean => {
      const gameVersion = normalizeGameVersion(
        instanceGameVersions[instanceName] || "",
      );
      if (installDialogFileState?.hasLLRequirement) {
        return (
          mappingAvailable &&
          Boolean(gameVersion) &&
          installDialogFileState.supportedGameVersions.includes(gameVersion)
        );
      }
      const supported = (pkg?.gameVersions || [])
        .map((value) => normalizeGameVersion(value))
        .filter(Boolean);
      if (supported.length === 0) return true;
      if (!gameVersion) return false;
      return supported.some(
        (value) => gameVersion === value || gameVersion.startsWith(value + "."),
      );
    },
    [
      installDialogFileState,
      instanceGameVersions,
      mappingAvailable,
      normalizeGameVersion,
      pkg?.gameVersions,
    ],
  );

  // A dialog opened by a link lists only the compatible instances, or all of
  // them, with a notice, when there is none.
  const linkCompatibleInstances = useMemo<string[]>(
    () =>
      linkDialog ? instanceOptions.filter((name) => isInstanceCompatible(name)) : [],
    [instanceOptions, isInstanceCompatible, linkDialog],
  );
  const dialogInstanceOptions = useMemo<string[]>(
    () =>
      linkDialog && linkCompatibleInstances.length > 0
        ? linkCompatibleInstances
        : instanceOptions,
    [instanceOptions, linkCompatibleInstances, linkDialog],
  );

  useEffect(() => {
    if (!installDialogOpen || !linkDialog) return;
    if (dialogInstanceOptions.includes(installDialogSelectedInstance)) return;
    setInstallDialogSelectedInstance(dialogInstanceOptions[0] || "");
  }, [
    dialogInstanceOptions,
    installDialogOpen,
    installDialogSelectedInstance,
    linkDialog,
  ]);

  const handleConfirmInstall = useCallback(async () => {
    if (
      !pkg ||
      !installDialogSelectedInstance ||
      !installDialogTriggerVersion ||
      dialogPackageStateLoading
    ) {
      return;
    }

    if (dialogRequiresLL && !dialogLLStateLoading && !dialogLLInstalled) {
      redirectToInstanceLoaderSettings(installDialogSelectedInstance);
      return;
    }

    // An installed package is changed in place, whatever its variant: unless
    // a variant was picked here (or named by the link), ask by bare id so the
    // backend reuses the installed identity rather than adding the variant
    // rule A2 prefers next to it.
    const requestIdentifier =
      dialogInstancePackageState?.installed &&
      !selectedVariantIdentifier &&
      !routeVariantIdentifier
        ? String(pkg.identifier || "").trim() || activePackageIdentifier
        : activePackageIdentifier;

    setActionRunning(true);
    try {
      await runWithPackageTask(
        {
          action: installDialogActionKind,
          target: installDialogSelectedInstance,
          methods: ["Install", "Update"],
          feedbackMode: "inline",
        },
        async ({ addLog }) => {
          addLog(
            "info",
            `${t(installDialogActionLabelKey)} ${requestIdentifier}@${installDialogTriggerVersion}`,
          );

          const err = await InstallPackage(
            installDialogSelectedInstance,
            requestIdentifier,
            installDialogTriggerVersion,
          );
          if (String(err || "").trim()) {
            throw new Error(String(err));
          }
        },
      );

      toast(t("common.success"), {
        variant: "success",
        description: t(installDialogSuccessKey),
        timeout: 2000,
      });
      await refreshInstance(
        installDialogSelectedInstance,
        "pkg-package-install",
      );
      const latestSnapshot = getInstanceSnapshot(installDialogSelectedInstance);
      if (latestSnapshot?.llState) {
        setInstanceLLStates((prev) => ({
          ...prev,
          [installDialogSelectedInstance]: toInstanceState(
            latestSnapshot.llState,
          ),
        }));
      }
      const packageState = await ensurePackageInstallState(
        installDialogSelectedInstance,
        activePackageIdentifier,
      );
      setInstancePackageStates((prev) => ({
        ...prev,
        [installDialogSelectedInstance]: toInstanceState(packageState),
      }));
      setInstallDialogOpen(false);
      setInstallDialogTriggerVersion("");
    } catch (actionError) {
      toast(t("common.error"), {
        variant: "danger",
        description: t("catalog.files.action_failed", {
          error: resolveErrorText(actionError),
        }),
        timeout: 2000,
      });
    } finally {
      setActionRunning(false);
    }
  }, [
    activePackageIdentifier,
    dialogInstancePackageState?.installed,
    dialogLLInstalled,
    dialogLLStateLoading,
    dialogPackageStateLoading,
    dialogRequiresLL,
    installDialogActionKind,
    installDialogActionLabelKey,
    installDialogSelectedInstance,
    pkg,
    redirectToInstanceLoaderSettings,
    resolveErrorText,
    routeVariantIdentifier,
    runWithPackageTask,
    selectedVariantIdentifier,
    ensurePackageInstallState,
    getInstanceSnapshot,
    installDialogSuccessKey,
    installDialogTriggerVersion,
    refreshInstance,
    t,
    toInstanceState,
  ]);

  if (loading) {
    return (
      <PageContainer animate={false} className="min-h-0">
        <Card className={LAYOUT.GLASS_CARD.BASE}>
          <Card.Content className="p-6">
            <div className="flex flex-col md:flex-row gap-6">
              <div className="flex items-start gap-4 flex-1">
                <Skeleton className="w-24 h-24 rounded-2xl shrink-0" />
                <div className="flex flex-col gap-3 w-full max-w-lg">
                  <Skeleton className="h-8 w-3/4 rounded-lg" />
                  <div className="flex gap-2">
                    <Skeleton className="h-4 w-20 rounded-md" />
                    <Skeleton className="h-4 w-20 rounded-md" />
                  </div>
                  <div className="flex gap-2">
                    <Skeleton className="h-6 w-16 rounded-full" />
                    <Skeleton className="h-6 w-16 rounded-full" />
                  </div>
                </div>
              </div>
              <div className="flex flex-col gap-3 min-w-[200px] justify-center">
                <Skeleton className="h-12 w-full rounded-xl" />
                <div className="flex gap-2 justify-center">
                  <Skeleton className="h-10 w-10 rounded-lg" />
                  <Skeleton className="h-10 w-10 rounded-lg" />
                  <Skeleton className="h-10 w-10 rounded-lg" />
                </div>
              </div>
            </div>
          </Card.Content>
        </Card>

        <Card className={cn(LAYOUT.GLASS_CARD.BASE, "mt-6 min-h-[300px]")}>
          <Card.Content className="p-6">
            <div className="flex gap-6 mb-6">
              <Skeleton className="h-8 w-24 rounded-lg" />
              <Skeleton className="h-8 w-24 rounded-lg" />
            </div>
            <div className="space-y-4">
              <Skeleton className="h-4 w-full rounded-md" />
              <Skeleton className="h-4 w-full rounded-md" />
              <Skeleton className="h-4 w-3/4 rounded-md" />
            </div>
          </Card.Content>
        </Card>
      </PageContainer>
    );
  }

  if (error) {
    return (
      <div className="w-full h-full min-h-0 flex flex-col p-4 sm:p-6 gap-4 items-center justify-center">
        <Card className="bg-surface/50 dark:bg-surface/40 launcher-material-blur rounded-4xl p-8">
          <Card.Content className="flex flex-col items-center gap-4">
            <p className="text-xl font-bold text-rose-500">{error}</p>
            {linkRequest ? (
              <p className="text-sm text-muted dark:text-zinc-400 text-center max-w-md" role="status">
                {t("deeplink.load_failed", { id: identifier.split("#")[0] })}
              </p>
            ) : null}
            <Button
              onPress={() => void loadPackage(identifier, true)}
              variant={"primary"}
              className={
                "bg-brand-500 hover:bg-brand-500 brand-primary-foreground font-bold shadow-lg shadow-brand-900/20"
              }
            >
              {t("common.retry")}
            </Button>
            <Button onPress={() => navigate(-1)} variant={"ghost"}>
              {t("common.back")}
            </Button>
          </Card.Content>
        </Card>
      </div>
    );
  }

  if (!pkg) {
    return (
      <div className="w-full h-full min-h-0 flex flex-col p-4 sm:p-6 gap-4 items-center justify-center">
        <Card className="bg-surface/50 dark:bg-surface/40 launcher-material-blur rounded-4xl p-8">
          <Card.Content className="flex flex-col items-center gap-4">
            {linkRequest ? (
              <p className="text-base font-bold text-amber-600 dark:text-amber-400 text-center max-w-md" role="alert">
                {t("deeplink.not_in_catalog", { id: identifier.split("#")[0] })}
              </p>
            ) : (
              <p className="text-xl font-bold">{t("common.empty")}</p>
            )}
            <Button
              onPress={() => navigate(-1)}
              variant={"primary"}
              className={
                "bg-brand-500 hover:bg-brand-500 brand-primary-foreground font-bold shadow-lg shadow-brand-900/20"
              }
            >
              {t("common.back")}
            </Button>
          </Card.Content>
        </Card>
      </div>
    );
  }

  return (
    <PageContainer animate={false} className="min-h-0">
      <div className="max-w-7xl mx-auto w-full">
        {linkProblem ? (
          <ModalNotice tone="warning" role="alert" className="mb-4">
            {linkProblem}
          </ModalNotice>
        ) : null}
        <motion.div
          data-material-motion
          initial={{ opacity: 0, y: -20 }}
          animate={{ opacity: 1, y: 0 }}
          transition={{ duration: 0.4 }}
        >
          <Card className={cn(LAYOUT.GLASS_CARD.BASE, "mb-6")}>
            <Card.Content className="p-6">
              <div className="flex flex-col md:flex-row gap-6">
                <div className="shrink-0">
                  {pkg.avatarUrl ? (
                    <img
                      src={pkg.avatarUrl}
                      alt={pkg.name}
                      className={
                        "w-32 h-32 object-cover rounded-2xl shadow-lg bg-surface-secondary"
                      }
                    />
                  ) : (
                    <div className="w-32 h-32 rounded-2xl bg-surface-secondary shadow-lg flex items-center justify-center text-muted">
                      <LuDownload size={36} />
                    </div>
                  )}
                </div>

                <div className="flex min-w-0 flex-col grow gap-3">
                  <h1 className="text-3xl sm:text-4xl font-black tracking-tight text-foreground dark:text-zinc-100 pb-1 break-words">
                    {pkg.name}
                  </h1>

                  <div className="flex items-center gap-3 text-muted dark:text-zinc-400 text-sm flex-wrap">
                    <div className="flex items-center gap-1">
                      <LuUser size={14} aria-hidden="true" />
                      {pkg.owner ? (
                        <button
                          type="button"
                          className="font-medium text-foreground dark:text-zinc-200 hover:text-brand-600 dark:hover:text-brand-500 hover:underline rounded focus-visible:outline-2 focus-visible:outline-focus"
                          title={ownerUrl(pkg.owner)}
                          onClick={() => Browser.OpenURL(ownerUrl(pkg.owner))}
                        >
                          {t("catalog.by_author_inline", { author: pkg.owner })}
                        </button>
                      ) : (
                        <span className="font-medium text-foreground dark:text-zinc-200">
                          {t("common.unknown")}
                        </span>
                      )}
                      {pkg.owner ? (
                        <button
                          type="button"
                          className="ml-1 text-xs text-brand-600 dark:text-brand-500 hover:underline rounded focus-visible:outline-2 focus-visible:outline-focus"
                          onClick={() =>
                            navigate(
                              `${ROUTES.modCatalog}?author=${encodeURIComponent(pkg.owner)}`,
                            )
                          }
                        >
                          {t("catalog.filters.more_by_owner", { owner: pkg.owner })}
                        </button>
                      ) : null}
                    </div>
                    <span className="w-1 h-1 rounded-full bg-surface-quaternary"></span>
                    <div className="flex items-center gap-1">
                      <LuClock size={14} aria-hidden="true" />
                      <span>{formatDateStr(pkg.updated)}</span>
                    </div>
                    <span className="w-1 h-1 rounded-full bg-surface-quaternary"></span>
                    <div
                      className="flex items-center gap-1"
                      title={t("catalog.sort_options.stars")}
                    >
                      <LuStar size={14} className="text-amber-500" aria-hidden="true" />
                      <span>{pkg.stars}</span>
                    </div>
                  </div>

                  <div className="flex flex-wrap gap-2 mt-1">
                    <ModTagChips tags={pkg.tags} className="gap-2" />
                    <Chip size="sm" variant="secondary">
                      {<LuScale size={12} aria-hidden="true" />}
                      <Chip.Label>
                        {t("catalog.filters.license")}:{" "}
                        {t(`catalog.license.${licenseFamily(licenseOf(pkg))}`)}
                        {licenseOf(pkg) ? (
                          <span className="ml-1 font-mono text-[0.85em] text-muted dark:text-zinc-500">
                            {licenseOf(pkg)}
                          </span>
                        ) : null}
                      </Chip.Label>
                    </Chip>
                    <Chip size="sm" variant="secondary">
                      {<LuGamepad2 size={12} aria-hidden="true" />}
                      <Chip.Label className="select-text">
                        {t("catalog.mod_id")}:{" "}
                        {pkg.projectUrl ? (
                          <button
                            type="button"
                            className="select-text text-brand-600 dark:text-brand-500 hover:underline cursor-pointer rounded focus-visible:outline-2 focus-visible:outline-focus"
                            title={pkg.projectUrl}
                            onClick={() => Browser.OpenURL(pkg.projectUrl)}
                          >
                            {pkg.identifier}
                          </button>
                        ) : (
                          pkg.identifier
                        )}
                      </Chip.Label>
                    </Chip>
                  </div>

                  <p className="text-muted dark:text-zinc-400 mt-4 text-sm leading-relaxed max-w-4xl">
                    {pkg.description || t("catalog.no_description")}
                  </p>
                </div>

                <div className="flex flex-col gap-3 min-w-[240px] md:border-l md:border-border md:pl-8 justify-center">
                  <Button
                    size="lg"
                    onPress={() => {
                      setSelectedTab("files");
                      setTimeout(() => {
                        tabsRef.current?.scrollIntoView({
                          behavior: shouldDisableAnimations()
                            ? "auto"
                            : "smooth",
                          block: "start",
                        });
                      }, 100);
                    }}
                    variant={"secondary"}
                    className={
                      "w-full font-semibold shadow-md shadow-brand-900/20 brand-primary-foreground bg-brand-500 hover:bg-brand-500"
                    }
                  >
                    {<LuDownload size={20} />}
                    {t("catalog.files.install")}
                  </Button>
                  <div className="flex gap-2 justify-center">
                    {siteUrl && (
                      <Tooltip>
                        <Button
                          onPress={() => Browser.OpenURL(siteUrl)}
                          isIconOnly
                          aria-label={t("audit.mods.project_page")}
                          variant={"secondary"}
                        >
                          <LuGlobe size={20} />
                        </Button>
                        <Tooltip.Content>
                          {t("audit.mods.project_page")}
                        </Tooltip.Content>
                      </Tooltip>
                    )}
                    <ProjectShareButton url={siteUrl} />
                  </div>
                </div>
              </div>
            </Card.Content>
          </Card>
        </motion.div>

        <motion.div
          data-material-motion
          initial={{ opacity: 0, y: 20 }}
          animate={{ opacity: 1, y: 0 }}
          transition={{ duration: 0.4, delay: 0.1 }}
        >
          <Card className={LAYOUT.GLASS_CARD.BASE}>
            <Card.Content className="p-6 overflow-hidden">
              <div ref={tabsRef} className="flex w-full flex-col scroll-mt-24">
                <Tabs
                  selectedKey={selectedTab}
                  onSelectionChange={(key) => setSelectedTab(key as string)}
                  variant="secondary"
                >
                  <Tabs.ListContainer>
                    <BalancedTabList
                      aria-label={t("catalog.package_details_aria_label")}
                      className={
                        "gap-6 w-full relative rounded-none p-0 border-b border-border mb-6"
                      }
                    >
                      <Tabs.Tab
                        key="description"
                        id={"description"}
                        className={
                          "group-data-[selected]:text-brand-600 dark:group-data-[selected]:text-brand-500 font-bold"
                        }
                      >
                        {t("common.details")}
                        <Tabs.Indicator
                          className={
                            "w-full bg-accent h-[3px]"
                          }
                        />
                      </Tabs.Tab>
                      <Tabs.Tab
                        key="files"
                        id={"files"}
                        className={
                          "group-data-[selected]:text-brand-600 dark:group-data-[selected]:text-brand-500 font-bold"
                        }
                      >
                        {t("catalog.files.tab_label")}
                        <Tabs.Indicator
                          className={
                            "w-full bg-accent h-[3px]"
                          }
                        />
                      </Tabs.Tab>
                    </BalancedTabList>
                  </Tabs.ListContainer>

                  <Tabs.Panel id="description">
                    <div className="prose dark:prose-invert max-w-none min-w-0 break-words prose-pre:max-w-full prose-pre:overflow-x-auto [&_table]:block [&_table]:max-w-full [&_table]:overflow-x-auto">
                      {readmeLoading ? (
                        <div className="flex flex-col items-center justify-center py-12 gap-3 text-muted dark:text-zinc-500">
                          <Spinner size="lg" color={"accent"} />
                          <p>{t("common.loading")}</p>
                        </div>
                      ) : readmeContent || pkg.description ? (
                        <ReactMarkdown
                          remarkPlugins={[remarkGfm]}
                          rehypePlugins={[rehypeRaw, rehypeSlug, rehypeSanitize]}
                          components={markdownComponents}
                        >
                          {readmeContent || pkg.description}
                        </ReactMarkdown>
                      ) : (
                        <div className="flex flex-col items-center justify-center py-12 text-muted gap-3">
                          <p>{t("catalog.no_description")}</p>
                        </div>
                      )}
                    </div>
                  </Tabs.Panel>

                  <Tabs.Panel id="files">
                    <div className="flex flex-col gap-4">
                      {visiblePackageVariants.length > 1 ? (
                        <div className="max-w-sm">
                          <Select
                            placeholder={t("catalog.files.variant_placeholder")}
                            isDisabled={actionRunning}
                            value={
                              Array.from(
                                activePackageIdentifier
                                  ? [activePackageIdentifier]
                                  : [],
                              )[0] ?? null
                            }
                            onChange={(e) =>
                              setSelectedVariantIdentifier(
                                String(e || "").trim(),
                              )
                            }
                          >
                            <Label>
                              {
                                <div className="flex items-center gap-2">
                                  <span>{t("catalog.files.variant_label")}</span>
                                  <span className="text-xs font-normal text-muted dark:text-zinc-500">
                                    {t("catalog.files.variant_hint_keep_default")}
                                  </span>
                                </div>
                              }
                            </Label>
                            <Select.Trigger
                              className={cn(
                                COMPONENT_STYLES.select.trigger,
                                "min-h-8 text-sm",
                              )}
                            >
                              <Select.Value />
                              <Select.Indicator />
                            </Select.Trigger>
                            <AdaptiveSelectPopover
                              className={COMPONENT_STYLES.select.popoverContent}
                            >
                              <ListBox
                                className={COMPONENT_STYLES.select.listbox}
                              >
                                {visiblePackageVariants.map((variant) => {
                                  const label = getVariantDisplayLabel(
                                    variant,
                                    t("catalog.variant_default"),
                                  );
                                  return (
                                    <ListBox.Item
                                      key={variant.packageIdentifier}
                                      id={variant.packageIdentifier}
                                      textValue={label}
                                    >
                                      <Label>
                                        <div className="flex flex-col">
                                          <span className="text-sm">
                                            {label}
                                          </span>
                                          <span className="text-xs text-muted font-mono">
                                            {variant.key
                                              ? variant.packageIdentifier
                                              : String(
                                                  pkg?.identifier || "",
                                                ).trim()}
                                          </span>
                                        </div>
                                      </Label>
                                      <ListBox.ItemIndicator />
                                    </ListBox.Item>
                                  );
                                })}
                              </ListBox>
                            </AdaptiveSelectPopover>
                          </Select>
                        </div>
                      ) : null}
                      {visiblePackageVariants.length === 0 ? (
                        <div className="text-sm text-amber-600 dark:text-amber-400" role="status">
                          {t("catalog.files.no_client_variant", {
                            platform: LAUNCHER_PLATFORM,
                          })}
                        </div>
                      ) : null}
                      <ModVersionList
                        key={activePackageIdentifier}
                        files={filesWithGameVersionState}
                        packageName={pkg.name}
                        mappingReady={mappingReady}
                        mappingAvailable={mappingAvailable}
                        installDisabled={instanceOptions.length === 0 || actionRunning}
                        onInstall={openInstallDialog}
                        dependencyName={dependencyName}
                      />
                    </div>
                  </Tabs.Panel>
                </Tabs>
              </div>
            </Card.Content>
          </Card>
        </motion.div>
      </div>

      <UnifiedModal
        size="wide"
        isOpen={installDialogOpen}
        onOpenChange={(open) => {
          if (open) {
            setInstallDialogOpen(true);
            return;
          }
          closeInstallDialog();
        }}
        type="primary"
        icon={<LuGamepad2 size={24} />}
        title={t("catalog.files.select_instance_title")}
        isDismissable={!actionRunning}
        // Not isPending: the dialog body shows the task progress, so the
        // confirm button only needs to be disabled, not spin as well.
        isKeyboardDismissDisabled={actionRunning}
        showCancelButton
        cancelButtonProps={{ isDisabled: actionRunning }}
        onCancel={closeInstallDialog}
        onConfirm={() => void handleConfirmInstall()}
        confirmText={t(installDialogPrimaryActionLabelKey)}
        confirmButtonProps={{
          isDisabled:
            actionRunning ||
            !installDialogSelectedInstance ||
            !installDialogTriggerVersion ||
            dialogPackageStateLoading ||
            !installDialogVersionInstallable,
        }}
      >
        <div className="space-y-4">
          {linkDialog ? (
            <ModalNotice tone="info" role="status">
              {t("deeplink.dialog_notice")}
            </ModalNotice>
          ) : null}
          <ModalDescription>
            {t("curseforge.install.select_version_body")}
          </ModalDescription>
          {linkDialog ? (
            <div
              className={cn(
                "text-xs",
                linkCompatibleInstances.length > 0
                  ? "text-muted dark:text-zinc-400"
                  : "text-amber-600 dark:text-amber-400",
              )}
            >
              {linkCompatibleInstances.length > 0
                ? t("deeplink.compatible_only")
                : t("deeplink.no_compatible_instance")}
            </div>
          ) : null}
          <Select
            placeholder={t("curseforge.install.select_version_placeholder")}
            isDisabled={actionRunning || instanceOptions.length === 0}
            value={
              Array.from(
                installDialogSelectedInstance
                  ? [installDialogSelectedInstance]
                  : [],
              )[0] ?? null
            }
            onChange={(e) => setInstallDialogSelectedInstance(String(e ?? ""))}
          >
            <Label>{t("curseforge.install.local_installation")}</Label>
            <Select.Trigger
              className={cn(COMPONENT_STYLES.select.trigger, "min-h-8 text-sm")}
            >
              <Select.Value />
              <Select.Indicator />
            </Select.Trigger>
            <AdaptiveSelectPopover className={COMPONENT_STYLES.select.popoverContent}>
              <ListBox className={COMPONENT_STYLES.select.listbox}>
                {dialogInstanceOptions.map((instanceName) => (
                  <ListBox.Item
                    key={instanceName}
                    id={instanceName}
                    textValue={instanceName}
                  >
                    <Label>
                      <div className="flex gap-2 items-center">
                        <div className="w-8 h-8 rounded bg-surface-tertiary flex items-center justify-center overflow-hidden">
                          <img
                            src={
                              instanceLogos[instanceName] ||
                              DefaultAppIcon
                            }
                            alt="icon"
                            className="w-full h-full object-cover"
                            onError={(e) =>
                              (e.currentTarget.style.display = "none")
                            }
                          />
                        </div>
                        <div className="flex flex-col">
                          <span className="text-sm">{instanceName}</span>
                          <span className="text-xs text-muted">
                            {normalizeGameVersion(
                              instanceGameVersions[instanceName],
                            ) || t("contentpage.none")}
                          </span>
                        </div>
                      </div>
                    </Label>
                    <ListBox.ItemIndicator />
                  </ListBox.Item>
                ))}
              </ListBox>
            </AdaptiveSelectPopover>
          </Select>
          <ModalDetails items={[
            ...(linkDialog
              ? [{ label: t("deeplink.mod_label"), value: pkg.identifier, mono: true, fullWidth: true }]
              : []),
            { label: t("catalog.files.variant_label"), value: activeVariantDisplayLabel || t("contentpage.none") },
            { label: t("catalog.files.installing_version_label"), value: installDialogTriggerVersion || t("contentpage.none"), mono: true },
            { label: t("catalog.files.current_installed_version_label"), value: dialogInstancePackageState?.loading ? t("catalog.files.checking_current_installed_version") : dialogInstalledPackageVersion || t("contentpage.none") },
            { label: t("catalog.files.instance_game_version_label"), value: installDialogInstanceGameVersion || t("contentpage.none"), mono: true },
          ]} />
          {dialogRequiresLL && dialogLLStateLoading ? (
            <div className="text-xs text-muted dark:text-zinc-400">
              {t("catalog.files.checking_ll_state")}
            </div>
          ) : null}
          {dialogRequiresLL && mappingUnavailable ? (
            <div className="text-xs text-amber-600 dark:text-amber-400">
              {t("catalog.files.mapping_unavailable_blocked_hint")}
            </div>
          ) : null}
          {dialogRequiresLL &&
          !dialogGameIncompatible &&
          !dialogLLStateLoading && !dialogLLInstalled ? (
            <div className="text-xs text-amber-600 dark:text-amber-400">
              {t("catalog.files.ll_missing_redirect_hint")}
            </div>
          ) : null}
          {dialogRequiresLL &&
          !dialogGameIncompatible &&
          !dialogLLStateLoading &&
          dialogLLInstalled &&
          !dialogInstalledLLCompatible ? (
            <div className="text-xs text-rose-500">
              {t("catalog.files.ll_installed_incompatible_hint", {
                installedVersion: dialogLLVersion || t("contentpage.none"),
              })}
            </div>
          ) : null}
          {installDialogFileState?.hasLLRequirement &&
          mappingReady &&
          !installDialogGameVersionCompatible ? (
            <div className="text-xs text-rose-500">
              {t("catalog.files.select_version_incompatible_hint", {
                version: installDialogTriggerVersion || t("contentpage.none"),
                gameVersion:
                  installDialogInstanceGameVersion || t("contentpage.none"),
              })}
            </div>
          ) : null}
          {dialogSetupTarget && !actionRunning ? (
            <div className="flex flex-col gap-2 rounded-xl bg-surface-secondary/60 p-3">
              <div className="text-xs text-muted dark:text-zinc-400">
                {t("catalog.files.new_instance_hint", {
                  version: installDialogTriggerVersion,
                  gameVersion: dialogSetupTarget.gameVersion,
                  llVersion: dialogSetupTarget.llVersion,
                })}
              </div>
              <Button
                size="sm"
                variant="secondary"
                className="self-start"
                onPress={handleCreateInstanceForVersion}
              >
                {t("catalog.files.new_instance_button", {
                  gameVersion: dialogSetupTarget.gameVersion,
                })}
              </Button>
            </div>
          ) : null}
          {actionRunning ? (
            pkgProgress.status === "running" ? (
              <PackageTaskProgress className="pt-1" />
            ) : (
              <ModalProgress label={t(installDialogPrimaryActionLabelKey)} />
            )
          ) : null}
        </div>
      </UnifiedModal>

    </PageContainer>
  );
};

export default ModPackagePage;
