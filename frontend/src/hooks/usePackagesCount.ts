import React from "react";
import { GetInstalledPackageStates } from "bindings/github.com/liteldev/LeviLauncher/internal/app/minecraft";
import { parseInstalledPackages } from "@/utils/resourcePackages";

// usePackagesCount counts the explicitly installed packages of an instance;
// null while unknown.
export const usePackagesCount = (instanceName: string) => {
  const name = String(instanceName || "").trim();
  const [count, setCount] = React.useState<number | null>(null);
  React.useEffect(() => {
    let cancelled = false;
    if (!name) {
      setCount(0);
      return;
    }
    setCount(null);
    GetInstalledPackageStates(name)
      .then((raw) => {
        if (!cancelled) setCount(parseInstalledPackages(raw).filter((p) => p.explicit).length);
      })
      .catch(() => {
        if (!cancelled) setCount(0);
      });
    return () => {
      cancelled = true;
    };
  }, [name]);
  return count;
};
