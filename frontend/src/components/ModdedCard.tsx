import { useModUpdatePreferences } from "@/utils/modUpdatePreferences";
import { Button, Card, Chip, ScrollShadow } from "@heroui/react";
import React, { useEffect } from "react";

import * as types from "bindings/github.com/liteldev/LeviLauncher/internal/types/models";
import { FaPuzzlePiece, FaArrowRight } from "react-icons/fa";
import { useTranslation } from "react-i18next";
import { useNavigate } from "react-router-dom";
import { motion, AnimatePresence } from "framer-motion";
import { LAYOUT } from "@/constants/layout";
import { ROUTES } from "@/constants/routes";
import { cn } from "@/utils/cn";
import { useModIntelligence } from "@/utils/ModIntelligenceContext";
import { modRowVersion, resolveModFolder, sortModRows } from "@/utils/modIntelligenceResolver";
import { fetchPackageModsSource } from "@/utils/content";
import { useModResource, usePackageGroupResource } from "@/utils/resourcePackages";
import { isExcludedFromUpdateAll } from "@/hooks/usePackageUpdates";

// catalogKey matches a package id of the mod catalogue whatever its form:
// "github.com/<owner>/<repo>", "<owner>/<repo>", with or without a variant.
const catalogKey = (identifier: string) =>
  String(identifier || "")
    .trim()
    .split("#")[0]
    .replace(/^github\.com\//i, "")
    .toLowerCase();

// useCatalogLogos maps the mods of the catalogue (catalogKey) to their logos;
// the catalogue is the one the mods page reads, cached.
const useCatalogLogos = () => {
  const [logos, setLogos] = React.useState<Map<string, string>>(new Map());
  useEffect(() => {
    let cancelled = false;
    fetchPackageModsSource()
      .then(({ packages }) => {
        if (cancelled) return;
        const map = new Map<string, string>();
        for (const pkg of packages) {
          if (!pkg.avatarUrl) continue;
          map.set(catalogKey(pkg.identifier), pkg.avatarUrl);
          const name = String(pkg.name || "").trim().toLowerCase();
          if (name && !map.has(`name:${name}`)) map.set(`name:${name}`, pkg.avatarUrl);
        }
        setLogos(map);
      })
      .catch(() => {});
    return () => {
      cancelled = true;
    };
  }, []);
  return logos;
};

// ModLogo is the first of a mod's logos that loads, or the puzzle piece
// when none does; the size of the icons of the cards next to it.
const ModLogo: React.FC<{ srcs: string[] }> = ({ srcs }) => {
  const [failed, setFailed] = React.useState(0);
  const key = srcs.join("\n");
  useEffect(() => setFailed(0), [key]);
  const src = srcs[failed];
  return src ? (
    <img
      src={src}
      alt=""
      className="w-7 h-7 shrink-0 rounded-lg object-cover bg-surface-secondary"
      onError={() => setFailed((n) => n + 1)}
    />
  ) : (
    <div className="w-7 h-7 shrink-0 rounded-lg bg-surface-secondary dark:bg-surface/20 text-indigo-500 flex items-center justify-center">
      <FaPuzzlePiece size={14} />
    </div>
  );
};

export const ModCard = (args: {
  localVersionMap: Map<string, any>;
  currentVersion: string;
}) => {
  const { t } = useTranslation();
  const { ensureInstanceHydrated, getInstanceSnapshot, snapshotRevision } =
    useModIntelligence();
  const currentVersionName = String(args.currentVersion || "").trim();
  const snapshot = React.useMemo(
    () => (currentVersionName ? getInstanceSnapshot(currentVersionName) : null),
    [currentVersionName, getInstanceSnapshot, snapshotRevision],
  );
  const rows = React.useMemo(
    () => snapshot ? sortModRows([...snapshot.normalItems, ...snapshot.pkgGroupItems]) : [],
    [snapshot],
  );
  const { isIgnored } = useModUpdatePreferences(currentVersionName);
  const updatableCount = React.useMemo(() => {
    if (!snapshot) return 0;
    const seen = new Set<string>();
    for (const item of snapshot.normalItems || []) {
      const st = item.pkgState;
      if (
        st?.sourceType === "unique" &&
        st.canUpdate && !isIgnored(st) &&
        !isExcludedFromUpdateAll(st.identifier) &&
        !isExcludedFromUpdateAll(st.identifierKey) &&
        !isExcludedFromUpdateAll(item.mod?.name)
      ) {
        seen.add((st.identifierKey || st.identifier || item.key).toLowerCase());
      }
    }
    for (const group of snapshot.pkgGroupItems || []) {
      const st = group.pkgState;
      if (
        st?.sourceType === "unique" &&
        st.canUpdate && !isIgnored(st) &&
        !isExcludedFromUpdateAll(group.identifier) &&
        !isExcludedFromUpdateAll(group.identifierKey) &&
        !isExcludedFromUpdateAll(group.packageName)
      ) {
        seen.add((group.identifierKey || group.identifier || group.key).toLowerCase());
      }
    }
    return seen.size;
  }, [snapshot, isIgnored]);
  const navigate = useNavigate();
  const logos = useCatalogLogos();
  const modResource = useModResource();
  const packageGroupResource = usePackageGroupResource();
  // logoOf is the catalogue logo of a mod: of the package it belongs to,
  // else of the catalogue mod with its name; "" for none.
  const logoOf = (mod: types.ModInfo) => {
    const state = snapshot?.modPackageStateByFolder?.get(resolveModFolder(mod));
    const byPackage = state?.identifier ? logos.get(catalogKey(state.identifier)) : "";
    return (
      byPackage ||
      logos.get(`name:${String(mod.name || "").trim().toLowerCase()}`) ||
      ""
    );
  };

  useEffect(() => {
    if (!currentVersionName) return;
    void ensureInstanceHydrated(currentVersionName, {
      background: true,
      reason: "launcher-modded-card",
    });
  }, [args.localVersionMap, currentVersionName, ensureInstanceHydrated]);

  return (
    <Card
      className={cn(
        "flex-1 min-h-0 flex flex-col transition-all group",
        LAYOUT.GLASS_CARD.BASE,
        "rounded-3xl",
      )}
    >
      <Card.Header className={LAYOUT.HOME_CARD_HEADER}>
        <div className="flex min-w-0 items-center gap-2">
          <div className="shrink-0 p-1.5 rounded-lg bg-indigo-500/10 text-indigo-600 dark:text-indigo-400">
            <FaPuzzlePiece size={16} />
          </div>
          <h3
            className="truncate whitespace-nowrap text-base font-bold text-foreground dark:text-zinc-100"
            title={t("moddedcard.title")}
          >
            {t("moddedcard.title")}
          </h3>
          {rows.length > 0 && (
            <Chip size="sm" variant="soft" color={"accent"} className={"h-6"}>
              <Chip.Label>{rows.length}</Chip.Label>
            </Chip>
          )}
          {updatableCount > 0 && (
            <button
              type="button"
              onClick={() => navigate(ROUTES.mods)}
              className="shrink-0 focus-visible:outline-none"
            >
              <Chip
                size="sm"
                variant="soft"
                color="success"
                className="h-6 cursor-pointer hover:opacity-85 transition-opacity"
              >
                <Chip.Label>
                  {t("mods.updatable_badge", { count: updatableCount })}
                </Chip.Label>
              </Chip>
            </button>
          )}
        </div>
        <Button
          size="sm"
          aria-label={t("moddedcard.manage")}
          onPress={() => navigate(ROUTES.mods)}
          isDisabled={!args.currentVersion}
          variant={"ghost"}
          className={
            "shrink-0 -mr-2.5 text-xs text-foreground dark:text-zinc-300 data-[hovered]:text-foreground dark:data-[hovered]:text-zinc-200"
          }
        >
          {/* Narrow columns (side by side under 1024px) keep only the arrow. */}
          <span className="home-row:max-lg:hidden">{t("moddedcard.manage")}</span>
          {<FaArrowRight size={10} />}
        </Button>
      </Card.Header>
      <Card.Content className="p-0 flex-1 min-h-0 overflow-hidden relative">
        <ScrollShadow className={LAYOUT.HOME_CARD_LIST}>
          {rows.length > 0 ? (
            <div className="flex flex-col gap-2">
              <AnimatePresence>
                {rows.map((row, idx) => {
                  const item = row.kind === "mod"
                    ? modResource(row.mod, row.folder)
                    : packageGroupResource(row);
                  const enabled = row.kind === "mod"
                    ? snapshot?.enabledByFolder.get(row.folder)
                    : row.anyEnabled;
                  const mod = row.kind === "mod" ? row.mod : row.mods[0];
                  const version = String(modRowVersion(row) || "").trim().replace(/^v/i, "");
                  return (
                  <motion.div
                    key={row.key}
                    initial={{ opacity: 0, x: -10 }}
                    animate={{ opacity: 1, x: 0 }}
                    transition={{ delay: idx * 0.05 }}
                    className="flex min-h-11 items-center justify-between px-2 rounded-xl hover:bg-surface-tertiary/50 transition-colors"
                  >
                    <div className="flex min-w-0 w-full items-center gap-3">
                      <ModLogo srcs={[...new Set([...item.icons, mod && logoOf(mod)].filter(Boolean))]} />
                      <div className="flex min-w-0 flex-col">
                        <span
                          className="text-sm font-semibold truncate text-foreground dark:text-zinc-200"
                          title={item.title}
                        >
                          {item.title}
                        </span>
                        <span className="text-xs text-muted dark:text-zinc-400 truncate">
                          {[
                            version,
                            !enabled && t("mods.toggle_off"),
                            item.author?.name
                              ? t("moddedcard.by_author", { author: item.author.name })
                              : "",
                          ]
                            .filter(Boolean)
                            .join(" · ")}
                        </span>
                      </div>
                    </div>
                  </motion.div>
                  );
                })}
              </AnimatePresence>
            </div>
          ) : (
            <div className="flex-1 flex flex-col items-center justify-center text-foreground dark:text-zinc-300 gap-2">
              <FaPuzzlePiece size={32} className="opacity-20" />
              <span className="text-sm">{t("moddedcard.content.none")}</span>
            </div>
          )}
        </ScrollShadow>
      </Card.Content>
    </Card>
  );
};
