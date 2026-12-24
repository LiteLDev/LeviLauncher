import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { runInNewContext } from "node:vm";
import ts from "typescript";

const source = readFileSync(new URL("../src/hooks/useAppNavigation.ts", import.meta.url), "utf8");
const { outputText } = ts.transpileModule(source, {
  compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
});

function navigation(SetCloseBlocked) {
  const exports = {};
  runInNewContext(outputText, {
    exports,
    require: (name) => name.endsWith("/minecraft") ? { SetCloseBlocked } : {},
  });
  return exports;
}

const flush = () => new Promise((resolve) => setImmediate(resolve));

test("prompts lock navigation only and overlapping tasks release close protection last", async () => {
  const calls = [];
  const nav = navigation((blocked) => calls.push(blocked));
  nav.setNavLockReason("app-modal", true);
  assert.equal(nav.getNavLockState(), true);
  await flush();
  assert.deepEqual(calls, [false]);
  const finishFirst = nav.beginPackageTask();
  const finishSecond = nav.beginPackageTask();
  nav.setNavLockReason("resource-import", true);
  finishSecond();
  nav.setNavLockReason("resource-import", false);
  await flush();
  assert.deepEqual(calls, [false, true]);
  finishFirst();
  await flush();
  assert.deepEqual(calls, [false, true, false]);
  assert.equal(nav.getNavLockState(), true);
});

test("a slow Wails lock cannot complete after its release", async () => {
  let resolveLock;
  const calls = [];
  const nav = navigation((blocked) => {
    calls.push(blocked);
    if (blocked) return new Promise((resolve) => { resolveLock = resolve; });
  });
  nav.setNavLockReason("instance-upgrade", true);
  nav.setNavLockReason("instance-upgrade", false);
  await flush();
  assert.deepEqual(calls, [true]);
  resolveLock();
  await flush();
  assert.deepEqual(calls, [true, false]);
});

test("a failed update can stay on the update page without blocking close", async () => {
  const calls = [];
  const nav = navigation((blocked) => calls.push(blocked));
  nav.setNavLockReason("updating-route", true);
  nav.setNavLockReason("launcher-update", true);
  nav.setNavLockReason("launcher-update", false);
  await flush();
  assert.equal(nav.getNavLockState(), true);
  assert.deepEqual(calls, [false, true, false]);
});
