// The value of a mod configuration file as the editor holds it. A Node keeps
// the order of the members and the text of numbers, which a JavaScript value
// would not; it is the shape of internal/modconfig.Node.

export type NodeType =
  | "object"
  | "array"
  | "string"
  | "number"
  | "boolean"
  | "null";

export interface ConfigNode {
  type: NodeType;
  text?: string;
  bool?: boolean;
  keys?: string[];
  children?: ConfigNode[];
}

// A path is the keys and the indexes from the root to a value, as strings.
export type NodePath = string[];

export const isContainer = (n: ConfigNode): boolean =>
  n.type === "object" || n.type === "array";

export const childrenOf = (n: ConfigNode): ConfigNode[] => n.children ?? [];

const escapeToken = (t: string): string =>
  t.replace(/~/g, "~0").replace(/\//g, "~1");

// The JSON Pointer of a path ("" is the root).
export const pointerOf = (path: NodePath): string =>
  path.map((t) => "/" + escapeToken(t)).join("");

export const getAt = (root: ConfigNode, path: NodePath): ConfigNode | null => {
  let cur: ConfigNode | undefined = root;
  for (const token of path) {
    if (!cur) return null;
    cur = childAt(cur, token);
  }
  return cur ?? null;
};

const indexOfToken = (n: ConfigNode, token: string): number => {
  if (n.type === "object") return (n.keys ?? []).indexOf(token);
  if (n.type === "array") {
    const i = Number(token);
    return Number.isInteger(i) && i >= 0 && i < childrenOf(n).length ? i : -1;
  }
  return -1;
};

const childAt = (n: ConfigNode, token: string): ConfigNode | undefined => {
  const i = indexOfToken(n, token);
  return i < 0 ? undefined : childrenOf(n)[i];
};

// Returns a copy of root where the node at path is replaced by next.
export const replaceAt = (
  root: ConfigNode,
  path: NodePath,
  next: ConfigNode,
): ConfigNode => {
  if (path.length === 0) return next;
  const [head, ...rest] = path;
  const i = indexOfToken(root, head);
  if (i < 0) return root;
  const children = childrenOf(root).slice();
  children[i] = replaceAt(children[i], rest, next);
  return { ...root, children };
};

// Returns a copy of root without the member or element at path.
export const removeAt = (root: ConfigNode, path: NodePath): ConfigNode => {
  if (path.length === 0) return root;
  const parentPath = path.slice(0, -1);
  const parent = getAt(root, parentPath);
  if (!parent) return root;
  const i = indexOfToken(parent, path[path.length - 1]);
  if (i < 0) return root;
  const children = childrenOf(parent).filter((_, k) => k !== i);
  const next: ConfigNode =
    parent.type === "object"
      ? { ...parent, keys: (parent.keys ?? []).filter((_, k) => k !== i), children }
      : { ...parent, children };
  return replaceAt(root, parentPath, next);
};

// Returns a copy of root with a member (key given) or an element (appended)
// added to the container at path, and the path of the new value.
export const addTo = (
  root: ConfigNode,
  path: NodePath,
  value: ConfigNode,
  key?: string,
): { root: ConfigNode; path: NodePath } | null => {
  const parent = getAt(root, path);
  if (!parent) return null;
  if (parent.type === "object") {
    if (key === undefined || (parent.keys ?? []).includes(key)) return null;
    const next: ConfigNode = {
      ...parent,
      keys: [...(parent.keys ?? []), key],
      children: [...childrenOf(parent), value],
    };
    return { root: replaceAt(root, path, next), path: [...path, key] };
  }
  if (parent.type === "array") {
    const next: ConfigNode = {
      ...parent,
      children: [...childrenOf(parent), value],
    };
    return {
      root: replaceAt(root, path, next),
      path: [...path, String(childrenOf(parent).length)],
    };
  }
  return null;
};

export const emptyNode = (type: NodeType): ConfigNode => {
  switch (type) {
    case "object":
      return { type, keys: [], children: [] };
    case "array":
      return { type, children: [] };
    case "string":
      return { type, text: "" };
    case "number":
      return { type, text: "0" };
    case "boolean":
      return { type, bool: false };
    default:
      return { type: "null" };
  }
};

const NUMBER = /^-?(0|[1-9]\d*)(\.\d+)?([eE][+-]?\d+)?$/;

export const isJsonNumber = (text: string): boolean => NUMBER.test(text.trim());

// What a scalar becomes when the user types text into it, or null when the
// text is not a value of its type.
export const scalarFromText = (
  current: ConfigNode,
  text: string,
): ConfigNode | null => {
  if (current.type === "string") return { type: "string", text };
  if (current.type === "number") {
    return isJsonNumber(text) ? { type: "number", text: text.trim() } : null;
  }
  return null;
};

// A short text for a value that is a container, or a scalar.
export const summarize = (n: ConfigNode): string => {
  switch (n.type) {
    case "object":
      return `{${childrenOf(n).length}}`;
    case "array":
      return `[${childrenOf(n).length}]`;
    case "string":
      return n.text ?? "";
    case "number":
      return n.text ?? "0";
    case "boolean":
      return n.bool ? "true" : "false";
    default:
      return "null";
  }
};

// The messages of the errors at a pointer and below it.
export interface ConfigReport {
  titles: Record<string, string>;
  descriptions: Record<string, string>;
  errors: Record<string, { key: string; message: string }[]>;
}

export const emptyReport = (): ConfigReport => ({
  titles: {},
  descriptions: {},
  errors: {},
});

export const errorsAtOrBelow = (
  report: ConfigReport,
  pointer: string,
): string[] => {
  const out: string[] = [];
  for (const [at, issues] of Object.entries(report.errors ?? {})) {
    if (at === pointer || at.startsWith(pointer + "/")) {
      for (const issue of issues) out.push(issue.message);
    }
  }
  return out;
};

export const errorsAt = (report: ConfigReport, pointer: string): string[] =>
  (report.errors?.[pointer] ?? []).map((i) => i.message);

// The location that a change is judged at: the value itself, or the
// container for a value added to it or removed from it.
export const locationOfChange = (
  kind: "set" | "add" | "remove",
  path: NodePath,
): string =>
  pointerOf(kind === "set" ? path : path.slice(0, kind === "add" ? undefined : -1));
