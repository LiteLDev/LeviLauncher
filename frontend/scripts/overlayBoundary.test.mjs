import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { runInNewContext } from "node:vm";
import test from "node:test";
import ts from "typescript";

function loadUtility(path, modules = {}) {
  const source = readFileSync(new URL(path, import.meta.url), "utf8");
  const output = ts.transpileModule(source, {
    compilerOptions: {
      module: ts.ModuleKind.CommonJS,
      target: ts.ScriptTarget.ES2022,
      jsx: ts.JsxEmit.React,
    },
    fileName: path,
  }).outputText;
  const exports = {};
  runInNewContext(output, {
    exports,
    require(name) {
      if (name in modules) return modules[name];
      throw new Error(`unexpected dependency: ${name}`);
    },
  });
  return exports;
}

const { chooseSide } = loadUtility("../src/components/OverlayBoundary.tsx", {
  react: { default: { createElement: () => null }, createElement: () => null },
});

// A window of 2000 x 1194 below a 56px title bar.
const area = { top: 56, left: 0, right: 2000, bottom: 1194 };

test("a long select list too tall for every side stays below, not cut at the left", () => {
  // The LeviLamina version select in the middle of a dialog.
  const trigger = { top: 605, bottom: 645, left: 631, right: 1370 };
  assert.equal(chooseSide(trigger, area, 739, 1500, "bottom"), "bottom");
});

test("the tallest side as wide as the popover wins", () => {
  // Near the bottom: more height above.
  const trigger = { top: 900, bottom: 940, left: 631, right: 1370 };
  assert.equal(chooseSide(trigger, area, 739, 1500, "bottom"), "top");
});

test("a popover that fits below opens below", () => {
  const trigger = { top: 100, bottom: 140, left: 631, right: 1370 };
  assert.equal(chooseSide(trigger, area, 739, 300, "bottom"), "bottom");
});

test("a popover that fits only above opens above", () => {
  const trigger = { top: 1100, bottom: 1140, left: 631, right: 1370 };
  assert.equal(chooseSide(trigger, area, 739, 300, "bottom"), "top");
});

test("a narrow menu that fits whole only at the right opens at the right", () => {
  const trigger = { top: 605, bottom: 645, left: 100, right: 300 };
  assert.equal(chooseSide(trigger, area, 200, 900, "bottom"), "right");
});

test("a popover wider than every side falls back to the most area shown", () => {
  const narrow = { top: 56, left: 0, right: 400, bottom: 1194 };
  const trigger = { top: 605, bottom: 645, left: 100, right: 300 };
  assert.equal(chooseSide(trigger, narrow, 600, 1500, "bottom"), "bottom");
});
