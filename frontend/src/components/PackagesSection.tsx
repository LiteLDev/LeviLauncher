import React, { useMemo, useState } from "react";
import { Button, Chip, Spinner } from "@heroui/react";
import { useTranslation } from "react-i18next";
import { LuChevronDown, LuChevronRight, LuDownload, LuPackage } from "react-icons/lu";
import { FaTrash } from "react-icons/fa";
import { LAYOUT } from "@/constants/layout";
import { usePackageUninstall } from "@/hooks/usePackageUninstall";
import type { ManagedPackageUpdate } from "@/hooks/usePackageUpdates";
import { normalizeIdentifierLookupKey } from "@/utils/modIntelligenceResolver";
import {
  ResourceItemCard,
  ResourceSourceChip,
  useOpenResource,
} from "@/components/resource/ResourceItemCard";
import { resourceFromPackage } from "@/utils/resourceItem";
import { stripMcText } from "@/utils/mcformat";
import { displayPackageId } from "@/utils/modCatalog";
import {
  type InstalledPackageInfo,
  type ResourceContentKind,
  packageVersionLabel,
  useResourcePackages,
} from "@/utils/resourcePackages";

const KIND_ORDER: ResourceContentKind[] = ["behavior", "resource", "skin", "world"];

const baseName = (path: string) =>
  String(path || "").replace(/[\\/]+$/, "").split(/[\\/]/).pop() || path;

// PackagesSection lists the packages installed in an instance as their
// markets describe them, with what each installed (mods, packs, worlds),
// and uninstalls them.
export const PackagesSection: React.FC<{
  instanceName: string;
  query: string;
  onChanged?: () => void | Promise<void>;
  updatesByIdentifier?: Map<string, ManagedPackageUpdate>;
  onUpdatePackage?: (item: ManagedPackageUpdate) => void;
  isPackageUpdating?: (identifier: string) => boolean;
}> = ({
  instanceName,
  query,
  onChanged,
  updatesByIdentifier,
  onUpdatePackage,
  isPackageUpdating,
}) => {
  const { t } = useTranslation();
  const openResource = useOpenResource();
  const { packages, loading, metaFor } = useResourcePackages();
  const { requestUninstall, modal } = usePackageUninstall(instanceName, onChanged);
  const [expanded, setExpanded] = useState<Set<string>>(new Set());

  const visible = useMemo(() => {
    const q = query.trim().toLowerCase();
    return packages
      .map((pkg) => ({ pkg, item: resourceFromPackage(pkg, metaFor(pkg.identifier)) }))
      .filter(
        ({ pkg, item }) =>
          !q ||
          stripMcText(item.title).toLowerCase().includes(q) ||
          stripMcText(pkg.name).toLowerCase().includes(q) ||
          pkg.identifier.toLowerCase().includes(q) ||
          (item.author?.name || "").toLowerCase().includes(q),
      )
      .sort((a, b) => {
        if (a.pkg.explicit !== b.pkg.explicit) return a.pkg.explicit ? -1 : 1;
        return stripMcText(a.item.title).localeCompare(stripMcText(b.item.title));
      });
  }, [packages, metaFor, query]);

  const summary = (pkg: InstalledPackageInfo) => {
    const parts: string[] = [];
    if (pkg.folders.length > 0) {
      parts.push(t("packagespage.count.mods", { count: pkg.folders.length }));
    }
    for (const kind of KIND_ORDER) {
      const n = pkg.content.filter((c) => c.kind === kind).length;
      if (n > 0) parts.push(t(`packagespage.count.${kind}`, { count: n }));
    }
    return parts.join(" · ");
  };

  const toggle = (id: string) =>
    setExpanded((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });

  return (
    <>
      <div className={LAYOUT.LIST_PAGE.SCROLL}>
        {loading && packages.length === 0 ? (
          <div className="flex items-center justify-center py-16 gap-3 text-muted">
            <Spinner size="sm" />
            {t("common.loading")}
          </div>
        ) : visible.length === 0 ? (
          <div className="flex flex-col items-center justify-center py-16 gap-3 text-muted text-center">
            <LuPackage size={40} className="opacity-50" />
            <p>{query ? t("common.no_results") : t("packagespage.empty")}</p>
          </div>
        ) : (
          <div className="flex flex-col gap-3">
            {visible.map(({ pkg, item }) => {
              const open = expanded.has(pkg.identifier);
              const members = [
                ...pkg.folders.map((f) => ({ kind: "mods", name: f })),
                ...pkg.content.map((c) => ({ kind: c.kind, name: baseName(c.path) })),
              ];
              const version = packageVersionLabel(pkg, (id) =>
                t("packagespage.file_label", { id }),
              );
              const counts = summary(pkg);
              const updateInfo = updatesByIdentifier?.get(
                normalizeIdentifierLookupKey(pkg.identifier),
              );
              const updating = isPackageUpdating?.(pkg.identifier) ?? false;
              return (
                <ResourceItemCard
                  key={pkg.identifier}
                  testId="package-card"
                  mcText
                  item={item}
                  onOpen={() => openResource(item)}
                  badges={
                    <>
                      {(version || updateInfo) && (
                        <span className="text-xs tabular-nums text-muted">
                          {version}
                          {updateInfo && <>{version && " → "}<span className="font-semibold text-foreground">{updateInfo.targetLabel}</span></>}
                        </span>
                      )}
                      {!pkg.explicit && (
                        <Chip size="sm" variant="soft" color="warning">
                          <Chip.Label>{t("packagespage.dependency")}</Chip.Label>
                        </Chip>
                      )}
                      <ResourceSourceChip item={item} />
                    </>
                  }
                  actions={
                    <div className="flex items-center gap-2">
                      {updateInfo && onUpdatePackage && (
                        <Button
                          size="sm"
                          variant="ghost"
                          isIconOnly
                          aria-label={t(updating ? "common.updating" : "mods.action_update") + " " + item.title}
                          isDisabled={updating}
                          onPress={() => onUpdatePackage(updateInfo)}
                        >
                          {updating ? <Spinner size="sm" /> : <LuDownload size={16} />}
                        </Button>
                      )}
                      {pkg.explicit ? (
                        <Button
                          size="sm"
                          variant="danger-soft"
                          isDisabled={updating}
                          onPress={() => requestUninstall(pkg)}
                        >
                          <FaTrash />
                          {t("packagespage.uninstall_package")}
                        </Button>
                      ) : null}
                    </div>
                  }
                  footer={
                    members.length > 0 ? (
                      <div className="flex flex-col gap-1">
                        <button
                          type="button"
                          className="flex items-center gap-1 text-xs text-muted hover:text-foreground w-fit"
                          aria-label={t(open ? "packagespage.collapse" : "packagespage.expand")}
                          aria-expanded={open}
                          onClick={() => toggle(pkg.identifier)}
                        >
                          {open ? <LuChevronDown /> : <LuChevronRight />}
                          <span className="font-mono">{displayPackageId(pkg.identifier)}</span>
                          {counts ? <span>· {counts}</span> : null}
                        </button>
                        {open && (
                          <ul className="ml-5 flex flex-col gap-1 text-sm">
                            {members.map((m) => (
                              <li
                                key={`${m.kind}:${m.name}`}
                                className="flex items-center gap-2 min-w-0"
                              >
                                <Chip size="sm" variant="soft">
                                  <Chip.Label>{t(`packagespage.kind.${m.kind}`)}</Chip.Label>
                                </Chip>
                                <span className="truncate font-mono text-xs">{m.name}</span>
                              </li>
                            ))}
                          </ul>
                        )}
                      </div>
                    ) : (
                      <div className="text-xs text-muted font-mono truncate">{displayPackageId(pkg.identifier)}</div>
                    )
                  }
                />
              );
            })}
          </div>
        )}
      </div>
      {modal}
    </>
  );
};
