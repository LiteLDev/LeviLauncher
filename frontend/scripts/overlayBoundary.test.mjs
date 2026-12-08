import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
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

// A list of 10 rows at most (372px) that needs 5 rows (192px) on a side.
const ROWS_10 = 372;
const ROWS_5 = 192;

test("a list opens below whenever 5 of its rows fit there, even with more room above", () => {
  // 250px below, 800px above.
  const trigger = { top: 884, bottom: 924, left: 631, right: 1370 };
  assert.equal(chooseSide(trigger, area, 739, ROWS_10, "bottom", ROWS_5), "bottom");
});

test("a list opens above when 5 rows fit above but not below", () => {
  // 150px below.
  const trigger = { top: 984, bottom: 1024, left: 631, right: 1370 };
  assert.equal(chooseSide(trigger, area, 739, ROWS_10, "bottom", ROWS_5), "top");
});

test("a list opens to a side only when 5 rows fit neither below nor above", () => {
  const short = { top: 56, left: 0, right: 2000, bottom: 400 };
  const trigger = { top: 200, bottom: 236, left: 300, right: 600 };
  assert.equal(chooseSide(trigger, short, 300, ROWS_10, "bottom", ROWS_5), "right");
});

test("every select and dropdown popover is an adaptive one", () => {
  // Select.Popover and Dropdown.Popover used directly open where React Aria
  // puts them, with no row limit: use AdaptiveSelectPopover and
  // AdaptiveDropdownPopover from components/AdaptivePopover.tsx.
  const root = new URL("../src/", import.meta.url);
  const offenders = [];
  const walk = (dir) => {
    for (const entry of readdirSync(dir, { withFileTypes: true })) {
      const url = new URL(entry.name + (entry.isDirectory() ? "/" : ""), dir);
      if (entry.isDirectory()) walk(url);
      else if (/\.tsx?$/.test(entry.name) && !entry.name.startsWith("AdaptivePopover")) {
        readFileSync(url, "utf8").split("\n").forEach((line, i) => {
          if (/<(Select|Dropdown)\.Popover\b/.test(line)) offenders.push(`${url.pathname.split("/src/")[1]}:${i + 1}`);
        });
      }
    }
  };
  walk(root);
  assert.deepEqual(offenders, []);
});
