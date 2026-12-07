import { useEffect, useState } from "react";
import { GetModConfigFiles } from "bindings/github.com/liteldev/LeviLauncher/internal/app/modsservice";

// The configuration files of a mod: the .json and .toml files below its
// config/ directory and its config.json and config.toml. The list is empty
// until it is read, and for a mod that has none.
export function useModConfigFiles(
  instance: string,
  folder: string,
  enabled: boolean,
): string[] {
  const [files, setFiles] = useState<string[]>([]);
  useEffect(() => {
    let cancelled = false;
    if (!enabled || !instance || !folder) {
      setFiles([]);
      return;
    }
    void GetModConfigFiles(instance, folder)
      .then((res) => {
        if (!cancelled) setFiles(res?.code ? [] : (res?.files ?? []));
      })
      .catch(() => {
        if (!cancelled) setFiles([]);
      });
    return () => {
      cancelled = true;
    };
  }, [instance, folder, enabled]);
  return files;
}
