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
  runInNewContext(output, { exports, require: (name) => { throw new Error(`unexpected dependency: ${name}`); } });
  return exports;
}

const m = loadUtility("../src/utils/modpackExport.ts");
const plain = (v) => JSON.parse(JSON.stringify(v));

const items = [
  { id: "dependency:ll", kind: "dependency", name: "ll", size: 0, required: true },
  { id: "dependency:foo", kind: "dependency", name: "foo", size: 0, required: false },
  { id: "config:Foo", kind: "config", name: "Foo", size: 10, required: false, owner: "dependency:foo" },
  { id: "world:a", kind: "world", name: "A", size: 100, required: false },
  { id: "mod:Raw", kind: "mod", name: "Raw", size: 5, required: false },
  { id: "package:levimc.internal/mcaddon/a", kind: "addon", name: "A", size: 0, required: false },
];

test("groups items by kind in the preview order", () => {
  assert.deepEqual(plain(m.groupModpackItems(items).map((g) => g.kind)), ["dependency", "config", "mod", "world", "addon"]);
});

test("a required item cannot be left out and configuration follows its dependency", () => {
  const excluded = new Set(["dependency:ll", "dependency:foo"]);
  assert.equal(m.isModpackItemIncluded(items[0], excluded), true);
  assert.equal(m.isModpackItemIncluded(items[2], excluded), false);
  assert.equal(m.isModpackItemIncluded(items[2], new Set()), true);
  assert.equal(m.modpackExportSize(items, excluded), 105);
  assert.equal(m.modpackExportSize(items, new Set(["world:a"])), 15);
});

test("default id, file name and validation", () => {
  assert.equal(m.defaultModpackId("My Pack: Ünïcode!"), "modpack.local/my-pack-unicode");
  assert.equal(m.defaultModpackId("我的整合包"), "modpack.local/modpack");
  assert.equal(m.modpackFileName('a/b:c. '), "a_b_c.mcmodpack");
  assert.equal(m.modpackFileName(""), "modpack.mcmodpack");
  assert.equal(m.modpackFileName("My Pack", "1.2.0"), "My Pack-1.2.0.mcmodpack");
  assert.equal(m.modpackFileName("", " 1.0.0 "), "modpack-1.0.0.mcmodpack");
  assert.equal(m.isValidModpackId("modpack.local/my-pack"), true);
  assert.equal(m.isValidModpackId("github.com/Owner/Pack"), true);
  assert.equal(m.isValidModpackId("nodot/pack"), false);
  assert.equal(m.isValidModpackId("Modpack.Local/x"), false);
  assert.equal(m.isValidModpackId("modpack.local/a b"), false);
  assert.equal(m.isValidModpackVersion("1.0.0"), true);
  assert.equal(m.isValidModpackVersion("1.0.0-beta.1"), true);
  assert.equal(m.isValidModpackVersion("v1.0.0"), false);
  assert.equal(m.isValidModpackVersion("1.0"), false);
});
