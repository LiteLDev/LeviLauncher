import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { runInNewContext } from "node:vm";
import test from "node:test";
import ts from "typescript";

function loadUtility(path) {
  const source = readFileSync(new URL(path, import.meta.url), "utf8");
  const output = ts.transpileModule(source, {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
  }).outputText;
  const exports = {};
  runInNewContext(output, { exports });
  return exports;
}

const tree = loadUtility("../src/utils/modConfigTree.ts");
const plain = (value) => JSON.parse(JSON.stringify(value));

const sample = () => ({
  type: "object",
  keys: ["name", "ports", "nested"],
  children: [
    { type: "string", text: "x" },
    { type: "array", children: [{ type: "number", text: "80" }] },
    { type: "object", keys: ["a/b"], children: [{ type: "boolean", bool: true }] },
  ],
});

test("pointers escape ~ and /", () => {
  assert.equal(tree.pointerOf([]), "");
  assert.equal(tree.pointerOf(["nested", "a/b"]), "/nested/a~1b");
  assert.equal(tree.pointerOf(["~x", "0"]), "/~0x/0");
});

test("getAt, replaceAt and removeAt keep the order and do not mutate", () => {
  const root = sample();
  const before = JSON.stringify(root);
  assert.equal(tree.getAt(root, ["ports", "0"]).text, "80");
  assert.equal(tree.getAt(root, ["ports", "1"]), null);
  const replaced = tree.replaceAt(root, ["name"], { type: "string", text: "y" });
  assert.equal(replaced.children[0].text, "y");
  assert.deepEqual(plain(replaced.keys), root.keys);
  const removed = tree.removeAt(root, ["name"]);
  assert.deepEqual(plain(removed.keys), ["ports", "nested"]);
  assert.equal(removed.children.length, 2);
  const noPort = tree.removeAt(root, ["ports", "0"]);
  assert.equal(tree.getAt(noPort, ["ports"]).children.length, 0);
  assert.equal(JSON.stringify(root), before);
});

test("addTo appends members and elements, and refuses duplicate keys", () => {
  const root = sample();
  const member = tree.addTo(root, [], tree.emptyNode("boolean"), "debug");
  assert.deepEqual(plain(member.path), ["debug"]);
  assert.deepEqual(plain(member.root.keys), ["name", "ports", "nested", "debug"]);
  assert.equal(tree.addTo(root, [], tree.emptyNode("string"), "name"), null);
  const element = tree.addTo(root, ["ports"], { type: "number", text: "81" });
  assert.deepEqual(plain(element.path), ["ports", "1"]);
  assert.equal(tree.addTo(root, ["name"], tree.emptyNode("string"), "k"), null);
});

test("numbers are JSON numbers and keep their text", () => {
  const num = { type: "number", text: "1" };
  for (const ok of ["0", "-1", "1.50", "1e5", "-0.5E-3"]) {
    assert.deepEqual(plain(tree.scalarFromText(num, ok)), { type: "number", text: ok });
  }
  for (const bad of ["", "01", "1.", ".5", "0x10", "NaN", "1 2"]) {
    assert.equal(tree.scalarFromText(num, bad), null);
  }
  assert.deepEqual(plain(tree.scalarFromText({ type: "string", text: "" }, " a ")), {
    type: "string",
    text: " a ",
  });
});

test("the location of a change is the value, or its container", () => {
  assert.equal(tree.locationOfChange("set", ["a", "b"]), "/a/b");
  assert.equal(tree.locationOfChange("add", ["a"]), "/a");
  assert.equal(tree.locationOfChange("remove", ["a", "0"]), "/a");
  assert.equal(tree.locationOfChange("remove", ["a"]), "");
});

test("errors are found at a pointer and below it", () => {
  const report = {
    titles: {},
    descriptions: {},
    errors: {
      "/a": [{ key: "k", message: "own" }],
      "/a/b": [{ key: "k2", message: "below" }],
      "/ab": [{ key: "k3", message: "sibling" }],
    },
  };
  assert.deepEqual([...tree.errorsAt(report, "/a")], ["own"]);
  assert.deepEqual([...tree.errorsAtOrBelow(report, "/a")].sort(), ["below", "own"]);
  assert.deepEqual([...tree.errorsAtOrBelow(report, "")].sort(), ["below", "own", "sibling"]);
});
