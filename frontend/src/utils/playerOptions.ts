/** A "key:value" line of options.txt. */
export type GameOption = { key: string; value: string };

/** Whether a key can be written to options.txt: no ':' or line break. */
export function isValidOptionKey(key: string): boolean {
  return key.length > 0 && !/[:\r\n]/.test(key);
}

/** Whether a value can be written to options.txt: no line break. */
export function isValidOptionValue(value: string): boolean {
  return !/[\r\n]/.test(value);
}

/**
 * The values to write: the keys whose edited value differs from the file,
 * and the added keys. Invalid entries are left out.
 */
export function changedOptions(
  original: GameOption[],
  edited: Record<string, string>,
  added: GameOption[] = [],
): Record<string, string> {
  const out: Record<string, string> = {};
  const known = new Map(original.map((o) => [o.key, o.value]));
  for (const [key, value] of Object.entries(edited)) {
    if (known.has(key) && known.get(key) !== value && isValidOptionValue(value)) out[key] = value;
  }
  for (const { key, value } of added) {
    const k = key.trim();
    if (isValidOptionKey(k) && isValidOptionValue(value) && known.get(k) !== value) out[k] = value;
  }
  return out;
}

/** The options whose key or value contains the query, ignoring case. */
export function filterOptions(options: GameOption[], query: string): GameOption[] {
  const q = query.trim().toLowerCase();
  if (!q) return options;
  return options.filter((o) => o.key.toLowerCase().includes(q) || o.value.toLowerCase().includes(q));
}
