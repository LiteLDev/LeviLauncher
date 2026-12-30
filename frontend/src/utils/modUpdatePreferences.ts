import { useCallback, useSyncExternalStore } from "react";
import { normalizeIdentifierLookupKey } from "@/utils/modIntelligenceResolver";

const storageKey = "ll.ignoredModUpdates";
const listeners = new Set<() => void>();
const subscribe = (fn: () => void) => {
  listeners.add(fn);
  return () => {
    listeners.delete(fn);
  };
};
const read = (): Map<string, string> => {
  try {
    return new Map(JSON.parse(localStorage.getItem(storageKey) || "[]"));
  } catch {
    return new Map();
  }
};
let ignored = read();
const getSnapshot = () => ignored;

type Update = {
  identifier: string;
  identifierKey?: string;
  targetVersion: string;
};
const keyFor = (instance: string, item: Update) =>
  JSON.stringify([
    instance,
    normalizeIdentifierLookupKey(item.identifierKey || item.identifier),
  ]);
const versionFor = (item: Update) =>
  item.targetVersion.trim().replace(/^v/i, "");

export function useModUpdatePreferences(instance: string) {
  const versions = useSyncExternalStore(subscribe, getSnapshot);
  const isIgnored = useCallback(
    (item: Update) =>
      !!item.targetVersion &&
      versions.get(keyFor(instance, item)) === versionFor(item),
    [instance, versions],
  );
  const toggleIgnored = (item: Update) => {
    if (
      !instance ||
      !item.targetVersion ||
      !(item.identifierKey || item.identifier)
    )
      return;
    const key = keyFor(instance, item);
    ignored = new Map(ignored);
    if (isIgnored(item)) ignored.delete(key);
    else ignored.set(key, versionFor(item));
    try {
      localStorage.setItem(storageKey, JSON.stringify([...ignored]));
    } catch {}
    listeners.forEach((fn) => fn());
  };
  return { isIgnored, toggleIgnored };
}
