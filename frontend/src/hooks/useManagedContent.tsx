import { useCallback } from "react";
import { toast } from "@heroui/react";
import { useTranslation } from "react-i18next";
import { usePackageUninstall } from "@/hooks/usePackageUninstall";
import { stripMcText } from "@/utils/mcformat";
import { useResourcePackages } from "@/utils/resourcePackages";

/**
 * useManagedContent keeps the packs and worlds a package installed from
 * being deleted behind the package manager's back: deleting one asks to
 * uninstall its package instead (a dependency's cannot be), and a batch
 * delete leaves them, failed with the reason.
 */
export const useManagedContent = (onUninstalled?: () => void | Promise<void>) => {
  const { t } = useTranslation();
  const { instanceName, packageForPath, metaFor } = useResourcePackages();
  const { requestUninstall, modal } = usePackageUninstall(instanceName, onUninstalled);

  const nameOf = useCallback(
    (path: string) => {
      const pkg = packageForPath(path);
      if (!pkg) return "";
      return stripMcText(metaFor(pkg.identifier)?.name || pkg.name || pkg.identifier);
    },
    [packageForPath, metaFor],
  );

  // uninstallInstead asks to uninstall the package of a managed path, and
  // tells whether it was one.
  const uninstallInstead = useCallback(
    (path: string) => {
      const pkg = packageForPath(path);
      if (!pkg) return false;
      if (pkg.explicit) {
        requestUninstall(pkg);
      } else {
        toast(t("resource.delete_dependency", { name: nameOf(path) }), {
          variant: "warning",
          timeout: 5000,
        });
      }
      return true;
    },
    [packageForPath, requestUninstall, nameOf, t],
  );

  // guard fails the deletion of a managed path instead of deleting it.
  const guard = useCallback(
    <T,>(remove: (path: string) => Promise<T>) =>
      async (path: string): Promise<T> => {
        if (packageForPath(path)) {
          throw new Error(t("resource.delete_managed", { name: nameOf(path) }));
        }
        return remove(path);
      },
    [packageForPath, nameOf, t],
  );

  return { uninstallInstead, guard, uninstallModal: modal };
};
