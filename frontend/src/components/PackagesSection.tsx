import React, { useMemo, useState } from "react";
import { Button, Card, Chip, Spinner } from "@heroui/react";
import { useTranslation } from "react-i18next";
import { useNavigate } from "react-router-dom";
import { LuChevronDown, LuChevronRight, LuPackage } from "react-icons/lu";
import { FaTrash } from "react-icons/fa";
import { LAYOUT } from "@/constants/layout";
import { usePackageUninstall } from "@/hooks/usePackageUninstall";
import {
  type InstalledPackageInfo,
  type ResourceContentKind,
  packageDisplayName,
  packageRoute,
  packageVersionLabel,
  useResourcePackages,
} from "@/utils/resourcePackages";

const KIND_ORDER: ResourceContentKind[] = ["behavior", "resource", "skin", "world"];

const baseName = (path: string) =>
  String(path || "").replace(/[\\/]+$/, "").split(/[\\/]/).pop() || path;

// PackagesSection lists the packages installed in an instance, with what
// each installed (mods, packs, worlds), and uninstalls them.
export const PackagesSection: React.FC<{
  instanceName: string;
  query: string;
  onChanged?: () => void | Promise<void>;
}> = ({ instanceName, query, onChanged }) => {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const { packages, loading } = useResourcePackages();
  const { requestUninstall, modal } = usePackageUninstall(instanceName, onChanged);
  const [expanded, setExpanded] = useState<Set<string>>(new Set());

  const visible = useMemo(() => {
    const q = query.trim().toLowerCase();
    return packages
      .filter(
        (p) =>
          !q ||
          packageDisplayName(p).toLowerCase().includes(q) ||
          p.identifier.toLowerCase().includes(q),
      )
      .sort((a, b) => {
        if (a.explicit !== b.explicit) return a.explicit ? -1 : 1;
        return packageDisplayName(a).localeCompare(packageDisplayName(b));
      });
  }, [packages, query]);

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
            <p>
              {query
                ? t("common.no_results")
                : t("packagespage.empty")}
            </p>
          </div>
        ) : (
          visible.map((pkg) => {
            const open = expanded.has(pkg.identifier);
            const members = [
              ...pkg.folders.map((f) => ({ kind: "mods", name: f })),
              ...pkg.content.map((c) => ({ kind: c.kind, name: baseName(c.path) })),
            ];
            const version = packageVersionLabel(pkg, (id) =>
              t("packagespage.file_label", { id }),
            );
            return (
              <Card key={pkg.identifier} className={LAYOUT.GLASS_CARD.BASE}>
                <Card.Content className="p-4 flex flex-col gap-3">
                  <div className="flex items-center gap-3">
                    <Button
                      isIconOnly
                      size="sm"
                      variant="ghost"
                      aria-label={t(open ? "packagespage.collapse" : "packagespage.expand")}
                      aria-expanded={open}
                      isDisabled={members.length === 0}
                      onPress={() => toggle(pkg.identifier)}
                    >
                      {open ? <LuChevronDown /> : <LuChevronRight />}
                    </Button>
                    <div className="min-w-0 flex-1">
                      <div className="flex items-center gap-2 flex-wrap">
                        <button
                          type="button"
                          className="font-semibold text-foreground truncate hover:underline text-left"
                          onClick={() => navigate(packageRoute(pkg.identifier))}
                        >
                          {packageDisplayName(pkg)}
                        </button>
                        {version && (
                          <Chip size="sm" variant="soft">
                            <Chip.Label>{version}</Chip.Label>
                          </Chip>
                        )}
                        {!pkg.explicit && (
                          <Chip size="sm" variant="soft" color="warning">
                            <Chip.Label>{t("packagespage.dependency")}</Chip.Label>
                          </Chip>
                        )}
                      </div>
                      <div className="text-xs text-muted truncate font-mono">
                        {pkg.identifier}
                      </div>
                      {summary(pkg) && (
                        <div className="text-xs text-muted mt-1">{summary(pkg)}</div>
                      )}
                    </div>
                    {pkg.explicit && (
                      <Button
                        size="sm"
                        variant="danger-soft"
                        onPress={() => requestUninstall(pkg)}
                      >
                        <FaTrash />
                        {t("packagespage.uninstall_package")}
                      </Button>
                    )}
                  </div>
                  {open && members.length > 0 && (
                    <ul className="ml-11 flex flex-col gap-1 text-sm">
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
                </Card.Content>
              </Card>
            );
          })
        )}
      </div>
      {modal}
    </>
  );
};
