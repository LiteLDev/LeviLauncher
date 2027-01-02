import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { runInNewContext } from "node:vm";
import test from "node:test";
import ts from "typescript";

function loadUtility(path, dependencies, globals = {}) {
  const source = readFileSync(new URL(path, import.meta.url), "utf8");
  const { outputText } = ts.transpileModule(source, {
    compilerOptions: {
      module: ts.ModuleKind.CommonJS,
      target: ts.ScriptTarget.ES2022,
    },
  });
  const exports = {};
  runInNewContext(outputText, {
    exports,
    ...globals,
    require(name) {
      assert.ok(name in dependencies, `unexpected dependency: ${name}`);
      return dependencies[name];
    },
  });
  return exports;
}

const version = loadUtility("../src/utils/version.ts", {});
const modCatalog = loadUtility("../src/utils/modCatalog.ts", {});
const content = loadUtility(
  "../src/utils/content.ts",
  {
    "./fs": {},
    "./version": version,
    "./modCatalog": modCatalog,
    "bindings/github.com/liteldev/LeviLauncher/internal/app/userservice": {},
  },
  { AbortController, setTimeout, clearTimeout },
);
const resolver = loadUtility("../src/utils/modIntelligenceResolver.ts", {
  "@/utils/content": content,
  "@/utils/modCatalog": modCatalog,
  "@/utils/version": version,
  "bindings/github.com/liteldev/LeviLauncher/internal/types/models": {},
});
const {
  buildInstalledPackageFolders,
  buildListItems,
  buildModPackageStateByFolder,
  compareModVersions,
  isNewerVersion,
  pickSetupTarget,
  pickTargetVersion,
  resolveCompatibleLLVersions,
} = resolver;

const plain = (value) => JSON.parse(JSON.stringify(value));

const LL_26_20 = ">=26.20.0 <26.30.0";
const LL_26_60 = ">=26.60.0 <26.70.0";

const gameToLLVersions = {
  "1.26.20.04": ["26.20.1", "26.20.0"],
  "1.26.60.01": ["26.60.0"],
};

const file = (version, ranges, prerelease = version.includes("-")) => ({
  version,
  prerelease,
  dependencies: {},
  llDependencyRanges: ranges,
  otherDependencies: {},
});

// Newest first, as the catalogue lists them.
const samplePackage = {
  id: "github.com/example/SampleMod",
  identifier: "github.com/example/SampleMod",
  name: "SampleMod",
  versions: ["2.1.0-rc.1", "2.0.0", "1.6.0-beta.1", "1.5.0", "1.4.0"],
  files: [
    file("2.1.0-rc.1", [LL_26_60]),
    file("2.0.0", [LL_26_60]),
    file("1.6.0-beta.1", [LL_26_20]),
    file("1.5.0", [LL_26_20]),
    file("1.4.0", [LL_26_20]),
  ],
};

const compatibleFor = (gameVersion, installedLLVersion = "") =>
  resolveCompatibleLLVersions({
    gameVersion,
    gameToLLVersions,
    installedLLVersion,
  });

const resolveState = (modVersion, compatibleLLVersions) => {
  const mod = { name: "SampleMod", folder: "SampleMod", version: modVersion };
  const states = buildModPackageStateByFolder({
    modsInfo: [mod],
    pkgSourceLoaded: true,
    selfVariantCandidates: [],
    pkgPackagesByName: { samplemod: [samplePackage] },
    pkgPackageByIdentifier: {},
    compatibleLLVersions,
  });
  return { mod, states, state: plain(states.get("SampleMod")) };
};

test("an older-game instance is offered the newest compatible release, not the newest overall", () => {
  const { state } = resolveState("1.4.0", compatibleFor("1.26.20.04"));
  assert.equal(state.sourceType, "unique");
  assert.equal(state.targetVersion, "1.5.0");
  assert.equal(state.canUpdate, true);
});

test("an instance on the newer game is offered the newest stable release", () => {
  const { state } = resolveState("1.5.0", compatibleFor("1.26.60.01"));
  assert.equal(state.targetVersion, "2.0.0");
  assert.equal(state.canUpdate, true);
});

test("no update is offered when no compatible release is newer than the installed one", () => {
  const { state } = resolveState("1.5.0", compatibleFor("1.26.20.04"));
  assert.equal(state.targetVersion, "1.5.0");
  assert.equal(state.canUpdate, false);
});

test("a newer installed version is never downgraded", () => {
  const { state } = resolveState("2.0.0", compatibleFor("1.26.20.04"));
  assert.equal(state.canUpdate, false);
  const unknown = resolveState("3.0.0", null).state;
  assert.equal(unknown.targetVersion, "2.0.0");
  assert.equal(unknown.canUpdate, false);
});

test("a game version the LeviLamina DB does not list gets no LeviLamina-dependent release", () => {
  const { state } = resolveState("1.4.0", compatibleFor("1.21.0.03"));
  assert.equal(state.targetVersion, "");
  assert.equal(state.canUpdate, false);
  // Unless LeviLamina is installed anyway: then its version decides.
  const installed = resolveState("1.4.0", compatibleFor("1.26.30.01", "26.20.1"));
  assert.equal(installed.state.targetVersion, "1.5.0");
});

test("prereleases are offered only to an instance already on a prerelease", () => {
  const ll = compatibleFor("1.26.20.04");
  assert.equal(pickTargetVersion(samplePackage, "1.5.0", ll), "1.5.0");
  assert.equal(
    pickTargetVersion(samplePackage, "1.6.0-alpha.1", ll),
    "1.6.0-beta.1",
  );
  // A newer stable release still wins over a prerelease.
  assert.equal(pickTargetVersion(samplePackage, "1.5.0-rc.1", ll), "1.5.0");
});

test("releases without LeviLamina ranges count as compatible", () => {
  const pkg = {
    versions: ["1.1.0", "1.0.0"],
    files: [file("1.1.0", []), file("1.0.0", [LL_26_20])],
  };
  assert.equal(pickTargetVersion(pkg, "1.0.0", compatibleFor("1.21.0.03")), "1.1.0");
});

test("without a game version or DB, the installed LeviLamina version decides", () => {
  assert.deepEqual(
    plain(resolveCompatibleLLVersions({
      gameVersion: "",
      gameToLLVersions,
      installedLLVersion: "26.20.1",
    })),
    ["26.20.1"],
  );
  assert.deepEqual(
    plain(resolveCompatibleLLVersions({
      gameVersion: "1.26.20.04",
      gameToLLVersions: {},
      installedLLVersion: "26.20.1",
    })),
    ["26.20.1"],
  );
  assert.equal(
    resolveCompatibleLLVersions({ gameVersion: "", gameToLLVersions: {} }),
    null,
  );
  const { state } = resolveState("1.4.0", ["26.20.1"]);
  assert.equal(state.targetVersion, "1.5.0");
});

test("without any compatibility info, the newest stable release newer than installed is offered", () => {
  const { state } = resolveState("1.4.0", null);
  assert.equal(state.targetVersion, "2.0.0");
  assert.equal(state.canUpdate, true);
  // Packages known only by their version strings still resolve.
  const versionsOnly = { versions: ["1.2.0-rc.1", "1.1.0", "1.0.0"] };
  assert.equal(pickTargetVersion(versionsOnly, "1.0.0", null), "1.1.0");
});

test("isNewerVersion compares versions instead of testing for inequality", () => {
  assert.equal(isNewerVersion("1.5.0", "1.4.0"), true);
  assert.equal(isNewerVersion("1.5.0", "v1.5.0"), false);
  assert.equal(isNewerVersion("1.5.0", "2.0.0"), false);
  assert.equal(isNewerVersion("1.0.0", "1.0.0-rc.1"), true);
  assert.equal(isNewerVersion("1.0.0", ""), true);
  assert.equal(isNewerVersion("", "1.0.0"), false);
  // Versions outside strict semver, as mods' manifests carry them.
  assert.equal(isNewerVersion("1.2.3", "1.2.3.0"), false);
  assert.equal(isNewerVersion("1.10", "1.9"), true);
  assert.equal(isNewerVersion("1.2.3", "1.2.3+build.5"), false);
  assert.equal(isNewerVersion("1.2.4", "1.2.3.7"), true);
  assert.equal(compareModVersions("1.0.0-rc.10", "1.0.0-rc.9"), 1);
});

test("a package's recorded mod folders link it even when its catalogue name differs", () => {
  const mod = { name: "tacz", folder: "tacz", version: "1.2.0-beta.1" };
  const pkg = {
    id: "github.com/MRUIAW/TACZ-Bedrock",
    identifier: "github.com/MRUIAW/TACZ-Bedrock",
    name: "TACZ Bedrock",
    versions: ["1.2.0-beta.1"],
    files: [file("1.2.0-beta.1", [LL_26_60])],
  };
  const installedPackageFolders = buildInstalledPackageFolders([
    {
      installed: true,
      explicitInstalled: true,
      installedVersion: "1.2.0-beta.1",
      error: "",
      identifier: "github.com/MRUIAW/TACZ-Bedrock",
      folders: ["tacz"],
    },
  ]);
  const states = buildModPackageStateByFolder({
    modsInfo: [mod],
    pkgSourceLoaded: true,
    selfVariantCandidates: [],
    pkgPackagesByName: { "tacz bedrock": [pkg] },
    pkgPackageByIdentifier: { "github.com/mruiaw/tacz-bedrock": pkg },
    installedPackageFolders,
  });

  const state = plain(states.get("tacz"));
  assert.equal(state.sourceType, "unique");
  assert.equal(state.identifier, "github.com/MRUIAW/TACZ-Bedrock");
  assert.equal(state.packageName, "TACZ Bedrock");
  assert.equal(state.mappingKind, "install");

  // The mod is grouped under its package, not listed as a normal mod.
  const { pkgGroupItems, normalItems } = buildListItems({
    modsInfo: [mod],
    modPackageStateByFolder: states,
    pkgInstallStateByIdentifier: new Map([
      [
        "github.com/mruiaw/tacz-bedrock",
        {
          installed: true,
          explicitInstalled: true,
          installedVersion: "1.2.0-beta.1",
          error: "",
        },
      ],
    ]),
    enabledByFolder: new Map([["tacz", true]]),
  });
  assert.equal(normalItems.length, 0);
  assert.equal(pkgGroupItems.length, 1);
  assert.equal(pkgGroupItems[0].identifier, "github.com/MRUIAW/TACZ-Bedrock");
  assert.deepEqual(plain(pkgGroupItems[0].folders), ["tacz"]);
});

test("a package group compares against the package's installed version", () => {
  const ll = compatibleFor("1.26.20.04");
  const { mod, states } = resolveState("1.4.0", ll);
  const build = (installedVersion) =>
    buildListItems({
      modsInfo: [mod],
      modPackageStateByFolder: states,
      pkgInstallStateByIdentifier: new Map([
        [
          "github.com/example/samplemod",
          {
            installed: true,
            explicitInstalled: true,
            installedVersion,
            error: "",
          },
        ],
      ]),
      enabledByFolder: new Map([["SampleMod", true]]),
    }).pkgGroupItems[0];
  const outdated = build("1.4.0");
  assert.equal(outdated.pkgState.targetVersion, "1.5.0");
  assert.equal(outdated.pkgState.canUpdate, true);
  assert.equal(build("1.5.0").pkgState.canUpdate, false);
  assert.equal(build("2.0.0").pkgState.canUpdate, false);
});

test("pickSetupTarget picks the first LeviLamina version and its newest available game", () => {
  const db = {
    "1.21.130.3": ["1.7.0", "1.7.1-rc.1"],
    "1.21.124.2": ["1.6.2", "1.6.1"],
    "1.21.120.4": ["1.6.1"],
  };
  assert.deepEqual(plain(pickSetupTarget({ llRanges: [">=1.6.0"], gameToLLVersions: db })), {
    gameVersion: "1.21.130.3",
    llVersion: "1.7.0",
  });
  assert.deepEqual(plain(pickSetupTarget({ llRanges: ["1.6.1"], gameToLLVersions: db })), {
    gameVersion: "1.21.124.2",
    llVersion: "1.6.1",
  });
  assert.deepEqual(
    plain(pickSetupTarget({ llRanges: ["1.6.1"], gameToLLVersions: db, availableGames: ["1.21.120.4"] })),
    { gameVersion: "1.21.120.4", llVersion: "1.6.1" },
  );
  assert.equal(pickSetupTarget({ llRanges: [">=100.0.0"], gameToLLVersions: db }), null);
  assert.equal(pickSetupTarget({ llRanges: [], gameToLLVersions: db }), null);
});

test("pickSetupTarget limits the games to the ranges of the client game", () => {
  const db = {
    "1.21.130.3": ["1.7.0"],
    "1.21.124.2": ["1.6.2", "1.6.1"],
    "1.21.120.4": ["1.6.1"],
  };
  assert.deepEqual(
    plain(pickSetupTarget({ llRanges: [">=1.6.0"], gameRanges: [">=1.21.120 <1.21.130"], gameToLLVersions: db })),
    { gameVersion: "1.21.124.2", llVersion: "1.6.2" },
  );
  assert.deepEqual(
    plain(pickSetupTarget({ llRanges: ["1.6.1"], gameRanges: ["1.21.120-patch.4"], gameToLLVersions: db })),
    { gameVersion: "1.21.120.4", llVersion: "1.6.1" },
  );
  assert.equal(pickSetupTarget({ llRanges: ["1.7.0"], gameRanges: ["1.21.120"], gameToLLVersions: db }), null);
  // The client game alone: the newest available game it accepts, no LeviLamina.
  assert.deepEqual(
    plain(pickSetupTarget({
      llRanges: [],
      gameRanges: ["1.21.120 || 1.21.124"],
      gameToLLVersions: db,
      availableGames: ["1.21.130.3", "1.21.124.2", "1.21.120.4", "1.21.110.2"],
    })),
    { gameVersion: "1.21.124.2", llVersion: "" },
  );
  assert.deepEqual(
    plain(pickSetupTarget({ llRanges: [], gameRanges: ["*"], gameToLLVersions: {}, availableGames: ["1.21.110.2"] })),
    { gameVersion: "1.21.110.2", llVersion: "" },
  );
  assert.deepEqual(
    plain(pickSetupTarget({ llRanges: [], gameRanges: [">=1.21.0"], gameToLLVersions: db })),
    { gameVersion: "1.21.130.3", llVersion: "" },
  );
  assert.equal(pickSetupTarget({ llRanges: [], gameRanges: ["1.22.0"], gameToLLVersions: db }), null);
});

test("releases for another client game are not offered", () => {
  const gameFile = (version, gameRanges) => ({ ...file(version, []), gameDependencyRanges: gameRanges });
  const pkg = {
    versions: ["2.0.0", "1.0.0"],
    files: [gameFile("2.0.0", ["1.26.60"]), gameFile("1.0.0", [">=1.26.20 <1.26.60"])],
  };
  assert.equal(pickTargetVersion(pkg, "1.0.0", null, "1.26.20.04"), "1.0.0");
  assert.equal(pickTargetVersion(pkg, "1.0.0", null, "1.26.60.01"), "2.0.0");
  // Without the game version every release counts.
  assert.equal(pickTargetVersion(pkg, "1.0.0", null), "2.0.0");
});

test("the game of an instance satisfies a range of the client game as a.b.c, or a.b.c-patch.d", () => {
  const { isGameVersionCompatible, clientGameVersions } = content;
  assert.deepEqual(plain(clientGameVersions("1.21.50.07")), { release: "1.21.50", patch: "1.21.50-patch.7" });
  assert.deepEqual(plain(clientGameVersions("v1.21.13001.0")), { release: "1.21.130", patch: "1.21.130-patch.1" });
  assert.deepEqual(plain(clientGameVersions("1.26.60")), { release: "1.26.60", patch: "" });
  assert.equal(clientGameVersions("1.21"), null);
  assert.equal(isGameVersionCompatible("1.21.50.07", ["1.21.50"]), true);
  assert.equal(isGameVersionCompatible("1.21.50.07", [">=1.21.50 <1.21.60"]), true);
  assert.equal(isGameVersionCompatible("1.21.50.07", ["1.21.60"]), false);
  assert.equal(isGameVersionCompatible("1.21.50.07", ["1.21.60", "1.21.50"]), true);
  assert.equal(isGameVersionCompatible("1.21.50.07", ["1.21.40 || 1.21.50"]), true);
  assert.equal(isGameVersionCompatible("1.21.50.07", ["1.21.50-patch.7"]), true);
  assert.equal(isGameVersionCompatible("1.21.50.07", ["1.21.50-patch.6"]), false);
  assert.equal(isGameVersionCompatible("", ["*"]), false);
});

test("home and management rows keep disabled mods and use lip versions for grouped mods", () => {
  const { mod, states } = resolveState("0.10.4", compatibleFor("1.26.20.04"));
  const child = { ...mod, name: "Child", folder: "Child" };
  states.set(child.folder, states.get(mod.folder));
  const local = { name: "Local", folder: "Local", version: "1.1.0" };
  const { normalItems, pkgGroupItems } = buildListItems({
    modsInfo: [mod, child, local],
    modPackageStateByFolder: states,
    pkgInstallStateByIdentifier: new Map([
      ["github.com/example/samplemod", {
        installed: true, explicitInstalled: true, installedVersion: "0.12.0", error: "",
      }],
    ]),
    enabledByFolder: new Map([["SampleMod", true], ["Child", true], ["Local", false]]),
  });
  const rows = resolver.sortModRows([...normalItems, ...pkgGroupItems]);
  assert.deepEqual(rows.map(row => row.kind), ["mod", "packages"]);
  assert.deepEqual(rows.map(resolver.modRowVersion), ["1.1.0", "0.12.0"]);
  assert.equal(rows[1].mods.length, 2);
});
