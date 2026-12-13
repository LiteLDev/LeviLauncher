import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { runInNewContext } from "node:vm";
import ts from "typescript";

const source = readFileSync(new URL("../src/utils/content.ts", import.meta.url), "utf8");
const { outputText } = ts.transpileModule(source, {
  compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
});
const exports = {};
let directories = [];
runInNewContext(outputText, {
  exports,
  require(name) {
    assert.ok(["./fs", "./version", "./modCatalog", "bindings/github.com/liteldev/LeviLauncher/internal/app/userservice"].includes(name));
    if (name === "./fs") {
      return { listDirectories: async () => directories };
    }
    return {};
  },
});

test("the shared GDK folder is not selectable as a player", async () => {
  directories = [{ name: "Shared" }, { name: "shared" }, { name: "123" }];
  assert.deepEqual(await exports.listPlayers("/tmp/Users"), ["123"]);
});

test("UWP content uses direct folders without a player, including stale GDK selections", () => {
  const root = "C:\\Users\\玩家\\AppData\\Local\\Packages\\Microsoft.MinecraftUWP_8wekyb3d8bbwe\\LocalState\\games\\com.mojang";
  const roots = { packageType: "uwp", comMojangRoot: root, worlds: `${root}\\minecraftWorlds`, skinPacks: `${root}\\skin_packs`, screenshots: `${root}\\Screenshots`, usersRoot: "" };
  for (const kind of ["minecraftWorlds", "skin_packs", "Screenshots", "minecraftpe"]) {
    for (const player of ["", "123456789"]) {
      assert.equal(exports.resolveContentPath(roots, kind, player), `${root}\\${kind}`);
    }
  }
});

test("GDK still requires a valid single player folder", () => {
  const roots = { usersRoot: "D:\\Minecraft Bedrock\\Users" };
  assert.equal(exports.resolveContentPath(roots, "minecraftWorlds", "123"), "D:\\Minecraft Bedrock\\Users\\123\\games\\com.mojang\\minecraftWorlds");
  for (const player of ["", ".", "..", "../other", "..\\other", "C:\\other"]) {
    assert.equal(exports.resolveContentPath(roots, "minecraftWorlds", player), "");
  }
});

test("unresolved roots never manufacture relative content paths", () => {
  assert.equal(exports.resolveContentPath(exports.EMPTY_CONTENT_ROOTS, "minecraftWorlds", "123"), "");
  assert.equal(exports.resolveContentPath({ packageType: "uwp" }, "Screenshots"), "");
});

test("macOS GDK and UWP content paths use the host separators", () => {
  const usersRoot = "/Users/player/Library/Application Support/LeviLauncher/Instances/中文112233/Minecraft Bedrock/Users";
  assert.equal(
    exports.resolveContentPath({ packageType: "gdk", usersRoot }, "minecraftWorlds", "123"),
    `${usersRoot}/123/games/com.mojang/minecraftWorlds`,
  );
  assert.equal(
    exports.resolveContentPath({ packageType: "gdk", usersRoot }, "skin_packs", "123"),
    `${usersRoot}/123/games/com.mojang/skin_packs`,
  );
  const comMojangRoot = "/Users/player/Library/Application Support/LeviLauncher/Instances/uwp/games/com.mojang/";
  assert.equal(
    exports.resolveContentPath({ packageType: "uwp", comMojangRoot }, "skin_packs"),
    "/Users/player/Library/Application Support/LeviLauncher/Instances/uwp/games/com.mojang/skin_packs",
  );
});

test("frontend directory openers never hardcode Windows backslashes on POSIX roots", () => {
  const useLauncherSrc = readFileSync(new URL("../src/hooks/useLauncher.ts", import.meta.url), "utf8");
  assert.doesNotMatch(useLauncherSrc, /vdir\s*\+\s*["']\\\\["']/);
  const skinPacksSrc = readFileSync(new URL("../src/pages/SkinPacksPage.tsx", import.meta.url), "utf8");
  assert.doesNotMatch(skinPacksSrc, /usersRoot\}?\\\\/);
  const contentPageSrc = readFileSync(new URL("../src/hooks/useContentPage.ts", import.meta.url), "utf8");
  assert.doesNotMatch(contentPageSrc, /usersRoot\}?\\\\/);
});

test("isolated UWP content resolves inside each instance without a player", () => {
  for (const folder of ["Minecraft Bedrock", "Minecraft Bedrock Beta", "Minecraft Bedrock Preview"]) {
    const root = `D:\\instances\\isolated\\${folder}\\games\\com.mojang`;
    const roots = { packageType: "uwp", isIsolation: true, comMojangRoot: root };
    for (const kind of ["minecraftWorlds", "skin_packs", "Screenshots", "minecraftpe"]) {
      assert.equal(exports.resolveContentPath(roots, kind), `${root}\\${kind}`);
    }
  }
});

test("UWP transfer excludes shared LocalState aliases but allows either isolated endpoint", () => {
  for (const sourceIsolated of [false, true]) {
    for (const targetIsolated of [false, true]) {
      for (const sourcePreview of [false, true]) {
        for (const type of ["release", "Beta", "preview"]) {
          const source = { packageType: "uwp", isIsolation: sourceIsolated, isPreview: sourcePreview };
          const target = { packageType: "uwp", enableIsolation: targetIsolated, type };
          assert.equal(exports.isContentTransferTarget(source, target),
            sourceIsolated || targetIsolated || sourcePreview !== (type === "preview"),
            JSON.stringify({ source, target }));
        }
      }
    }
  }
});

test("content transfer keeps GDK target policy and supports transfers between package types", () => {
  for (const packageType of ["gdk", "uwp"]) {
    assert.equal(exports.isContentTransferTarget({ packageType }, { enableIsolation: true }), true);
    assert.equal(exports.isContentTransferTarget({ packageType }, { packageType: "gdk", enableIsolation: false }), false);
  }
  assert.equal(exports.isContentTransferTarget({ packageType: "gdk" }, { packageType: "uwp", type: "release" }), true);
});

test("content overview counts valid packs by manifest type instead of raw directories", () => {
  const contentPageSrc = readFileSync(new URL("../src/hooks/useContentPage.ts", import.meta.url), "utf8");
  assert.match(contentPageSrc, /ListPacksForVersion/);
  assert.doesNotMatch(contentPageSrc, /GetSkinPackDirectories/);
  assert.doesNotMatch(contentPageSrc, /countDirectories\(safe\.resourcePacks\)/);
  assert.doesNotMatch(contentPageSrc, /countDirectories\(safe\.behaviorPacks\)/);
});

test("GDK player paths tolerate a trailing host separator, including UNC shares", () => {
  for (const root of ["/Users/玩家/Instances/demo/Users", "D:\\Games\\Users", "\\\\server\\share\\Users"]) {
    const sep = root.startsWith("/") ? "/" : "\\";
    assert.equal(exports.resolveContentPath({ usersRoot: root + sep }, "minecraftWorlds", "111"),
      [root, "111", "games", "com.mojang", "minecraftWorlds"].join(sep));
  }
});
