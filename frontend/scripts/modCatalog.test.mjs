// The launcher's port of the levimc.org/mods catalogue logic
// (src/utils/modCatalog.ts) against the shared fixture: the same JSON bytes
// the site's own tests, the Go modindex tests and LeviLauncher-Android read. The
// expected values are the site's (mods/src/lib/{catalog-query,search}.ts) on
// these bytes.
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { runInNewContext } from "node:vm";
import test from "node:test";
import ts from "typescript";

const source = readFileSync(new URL("../src/utils/modCatalog.ts", import.meta.url), "utf8");
const { outputText } = ts.transpileModule(source, {
  compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
});
const pkg = {};
runInNewContext(outputText, { exports: pkg });

const testdata = new URL("../../internal/modindex/testdata/", import.meta.url);
const readJSON = (path) => JSON.parse(readFileSync(new URL(path, testdata), "utf8"));
const entries = pkg.parseModCatalog(readJSON("index.json"));
const detail = (id) => pkg.parseCatalogModDetail(readJSON(`${id}/index.json`));

// Plain copies: values made in the vm context have other prototypes.
const plain = (value) => JSON.parse(JSON.stringify(value));
const ANDROID = ["github.com/MiracleForest/iAutomaticFishing", "github.com/MiracleForest/iInfiniteNightVision"];
const ids = (list) => plain(list.map((e) => e.id));
const run = (state = {}, q = "", list = entries, extra) =>
  pkg.runQuery(list, { ...pkg.DEFAULT_QUERY_STATE, ...state, q }, pkg.searchCatalog(list, q), extra);

test("the catalogue parses in index order", () => {
  assert.equal(entries.length, 111);
  assert.equal(entries[0].id, "github.com/LiteLDev/Arke");
  assert.equal(entries[0].owner, "LiteLDev");
  assert.deepEqual(plain(entries[0].side), ["client"]);
  assert.deepEqual(plain(entries[0].platform), ["win-x64"]);
  assert.deepEqual(plain(entries[0].deps), { "github.com/LiteLDev/LeviLamina": "26.60.*" });
  assert.equal(entries[0].license, undefined);
  assert.ok(entries.every((e, i) => e.order === i));
  assert.equal(pkg.ownerUrl("LiteLDev"), "https://github.com/LiteLDev");
});

test("the old (tooth-era) shape is rejected", () => {
  assert.deepEqual(plain(pkg.parseModCatalog({ mods: [{ tooth: "github.com/a/b", env: ["client"] }] })), []);
  assert.equal(pkg.parseCatalogModDetail({ tooth: "github.com/a/b", versions: [] }), null);
});

test("the launcher lists what has a client entry for its platform", () => {
  const client = pkg.launcherEntries(entries, "client", "win-x64");
  assert.equal(client.length, 62);
  assert.ok(client.some((e) => e.id === "github.com/LiteLDev/Arke"));
  assert.ok(!client.some((e) => e.id === "github.com/IceBlcokMC/PLand"), "server only");
  assert.deepEqual(ids(pkg.launcherEntries(entries, "client", "android-arm64")), ANDROID);
  // The forced side and platform give the same set as the site's filters.
  assert.equal(run({ side: ["client"], platform: ["win-x64"] }).matched.length, 62);
});

test("the launcher lists only what has an installable variant (as Go and LeviLauncher-Android)", () => {
  assert.equal(pkg.hasLauncherVariant(detail("github.com/LiteLDev/Arke")), true);
  assert.equal(pkg.hasLauncherVariant(detail("github.com/LiteLDev/LegacyScriptEngine")), true);
  // PLand's latest versions run on the server only, but its versions up to
  // 0.10.0 have client entries: some version is enough (Go variantsOf).
  assert.equal(pkg.hasLauncherVariant(detail("github.com/IceBlcokMC/PLand")), true);
  assert.equal(pkg.hasLauncherVariant(detail("github.com/IceBlcokMC/PLand"), "client", "linux-x64"), false);
  assert.equal(pkg.hasLauncherVariant(detail("github.com/LiteLDev/Arke"), "client", "android-arm64"), false);
  assert.equal(pkg.hasLauncherVariant(null), false, "a detail that failed");
  // The index's side and platform are unions: client entries only for
  // Android and server entries only for Windows pass launcherEntries for
  // Windows, yet no variant is installable there.
  const split = pkg.parseCatalogModDetail({
    ...readJSON("github.com/LiteLDev/Arke/index.json"),
    versions: [
      {
        version: "1.0.0",
        variants: {
          "": [{ side: "server", platform: "win-x64", deps: {} }],
          client: [{ side: "client", platform: "android-arm64", deps: {} }],
        },
      },
    ],
  });
  assert.ok(split);
  assert.equal(pkg.hasLauncherVariant(split), false);
  assert.equal(pkg.hasLauncherVariant(split, "client", "android-arm64"), true);
});

test("a modpack is marked by the virtual dependency @modpack, which names no package", () => {
  const modpack = pkg.parseCatalogModDetail({
    ...readJSON("github.com/LiteLDev/Arke/index.json"),
    versions: [
      {
        version: "2.0.0",
        variants: {
          "": [{
            side: "client", platform: "win-x64",
            deps: { "@modpack": "*", "github.com/LiteLDev/LeviLamina": "1.2.*", "github.com/a/b": "^1.0.0" },
          }],
        },
      },
      { version: "1.0.0", variants: { "": [{ side: "client", platform: "win-x64", deps: {} }] } },
    ],
  });
  assert.ok(modpack);
  const files = pkg.variantFiles(modpack, "", "client", "win-x64");
  assert.deepEqual(plain(files.map((f) => f.modpack)), [true, false]);
  assert.deepEqual(plain(files[0].otherDeps), { "github.com/a/b": "^1.0.0" });
  assert.equal("@modpack" in files[0].deps, false);
  assert.deepEqual(plain(pkg.parseModCatalog({ mods: [{ id: "github.com/a/pack", deps: { "@modpack": "*" } }] })[0].deps), {});
});

test("facet options", () => {
  const options = pkg.facetOptions(entries);
  assert.deepEqual(plain(options.tags.slice(0, 20)), [
    "adventure", "decoration", "economy", "food", "game-mechanics", "library", "management", "optimization",
    "storage", "technology", "transportation", "utility", "worldgen", "gmlib", "lse", "pland", "backpack",
    "building", "camera-editor", "carry",
  ]);
  assert.ok(!options.tags.includes("magic"), "a featured tag no mod has is not offered");
  assert.deepEqual(plain(options.license), [
    { family: "permissive", ids: ["MIT", "CC0-1.0", "Apache-2.0", "BSD-3-Clause", "Unlicense"] },
    { family: "weak-copyleft", ids: ["LGPL-3.0"] },
    { family: "copyleft", ids: ["GPL-3.0", "AGPL-3.0"] },
    { family: "none", ids: [] },
  ]);
  assert.deepEqual(plain(options.dep.slice(0, 3)), [
    "github.com/LiteLDev/LeviLamina", "github.com/GroupMountain/GMLIB-Release", "github.com/GroupMountain/ModAPI-Release",
  ]);
  assert.deepEqual(plain(options.author.slice(0, 3)), ["MiracleForest", "GroupMountain", "LiteLDev"]);
  assert.deepEqual(plain(options.gv.slice(0, 3)), ["1.26.60", "1.26.51", "1.26.40"]);
  assert.equal(options.gv.length, 26);
  assert.deepEqual(plain(options.platform), ["win-x64", "win-arm64", "linux-x64", "linux-arm64", "android-arm64"]);
});

test("facet counts", () => {
  const { counts, matched } = run();
  assert.equal(matched.length, 111);
  assert.deepEqual(ids(matched.slice(0, 3)), ["github.com/LiteLDev/Arke", "github.com/LiteLDev/LegacyScriptEngine", "github.com/IceBlcokMC/PLand"]);
  assert.deepEqual(
    plain(Object.entries(counts.tags).slice(0, 15)),
    // visual and protocol count as utility, anticheat as management, teleport as transportation
    [["adventure", 1], ["decoration", 1], ["economy", 2], ["food", 1], ["game-mechanics", 6], ["library", 8], ["management", 3],
      ["optimization", 2], ["storage", 1], ["technology", 2], ["transportation", 2], ["utility", 15], ["worldgen", 2], ["gmlib", 6], ["lse", 5]],
  );
  assert.deepEqual(plain(counts.license), {
    permissive: 38, "weak-copyleft": 20, copyleft: 41, other: 0, none: 12,
    MIT: 19, "CC0-1.0": 12, "Apache-2.0": 5, "BSD-3-Clause": 1, Unlicense: 1, "LGPL-3.0": 20, "GPL-3.0": 31, "AGPL-3.0": 10,
  });
});

test("filters", () => {
  assert.deepEqual(ids(run({ tags: { inc: ["economy"], exc: [] } }).matched), ["github.com/LiteLDev/LegacyMoney", "github.com/carefly/RLXMoney"]);
  assert.equal(run({ tags: { inc: [], exc: ["library"] } }).matched.length, 103);
  assert.equal(run({ license: ["permissive"] }).matched.length, 38);
  assert.equal(run({ license: ["GPL-3.0"] }).matched.length, 31);
  assert.equal(run({ license: ["none"] }).matched.length, 12);
  assert.equal(run({ license: ["permissive", "LGPL-3.0"] }).matched.length, 58, "license values are OR");
  assert.deepEqual(ids(run({ dep: ["github.com/liteldev/legacyscriptengine"] }).matched), ["github.com/copper-lamp/LitematicaBE", "github.com/superx101/CALL"]);
  assert.equal(run({ author: ["liteldev"] }).matched.length, 7);
  assert.equal(run({ gv: ["1.21.80"] }).matched.length, 26);
  // An extra filter (the launcher's LeviLamina version) narrows results and counts alike.
  const onlyArke = run({}, "", entries, (e) => e.id === "github.com/LiteLDev/Arke");
  assert.deepEqual(ids(onlyArke.matched), ["github.com/LiteLDev/Arke"]);
  assert.equal(onlyArke.counts.license.none, 1);
  assert.equal(pkg.filterCount({ ...pkg.DEFAULT_QUERY_STATE, tags: { inc: ["a"], exc: ["b"] }, dep: ["x"] }), 3);
});

test("search", () => {
  assert.deepEqual(ids(run({}, "land").matched), ["github.com/IceBlcokMC/PLand", "github.com/IceBlcokMC/PLand-LegacyRemoteCallApi", "github.com/lwenk/PlandProjectileFix"]);
  assert.deepEqual(plain([...pkg.searchCatalog(entries, "land").entries()].sort((a, b) => b[1] - a[1])), [
    ["github.com/IceBlcokMC/PLand", 14], ["github.com/IceBlcokMC/PLand-LegacyRemoteCallApi", 8], ["github.com/lwenk/PlandProjectileFix", 5],
  ]);
  assert.deepEqual(ids(run({}, "领地").matched), ["github.com/IceBlcokMC/PLand"]);
  // Featured labels in every language find their tags' aliases (tp, waystones).
  assert.deepEqual(ids(run({}, "teleport").matched), ["github.com/engsr6982/TeleportSystem", "github.com/MiracleForest/Bedstones"]);
  assert.deepEqual(ids(run({}, "交通运输").matched), ["github.com/engsr6982/TeleportSystem", "github.com/MiracleForest/Bedstones"]);
  assert.deepEqual(ids(run({}, "lse waila").matched), ["github.com/zimuya4153/LSE_Waila"], "every word is required");
  assert.equal(pkg.searchCatalog(entries, "  "), null);
});

test("sorts", () => {
  assert.deepEqual(plain(pkg.MOD_SORTS), ["relevance", "popularity", "updated", "newest"]);
  const first = (sort) => ids(run({ sort }).matched.slice(0, 3));
  assert.deepEqual(first("popularity"), ["github.com/LiteLDev/LegacyScriptEngine", "github.com/GroupMountain/GMLIB-Release", "github.com/LiteLDev/LeviOptimize"]);
  assert.deepEqual(first("updated"), ["github.com/Ieckseyr/HologramLib", "github.com/neverforward/Insight", "github.com/MRUIAW/UtilityRenderDistanceExpansion"]);
  assert.deepEqual(first("newest"), ["github.com/LiteLDev/Arke", "github.com/ch1-k-mc/BetterF3-Bedrock", "github.com/MRUIAW/UtilityRenderDistanceExpansion"]);
});

test("tags", () => {
  assert.equal(pkg.normalizeTag(" Category:Utility "), "utility");
  assert.deepEqual(plain(pkg.visibleTags(["platform:levilamina", "type:mod", "LeviLamina", "client", "Shader", "shader", "lse", "pland:library"])), ["shader", "lse", "pland:library"]);
  assert.equal(pkg.tagKey("money"), "economy");
  assert.equal(pkg.tagKey("pland:library"), "library");
  assert.equal(pkg.tagKey("type:mod"), null);
  assert.deepEqual(plain(pkg.tagFacet(["tp", "-teleport", "money", "mod"])), { inc: ["economy"], exc: ["transportation"] });
  const featured = pkg.featuredTagsOf(["tp", "waystones", "money", "custom"]).map(({ tag, raw }) => [tag.id, [...raw]]);
  assert.deepEqual(plain(featured), [["economy", ["money"]], ["transportation", ["tp", "waystones"]]]);
  assert.deepEqual(plain(pkg.plainTagsOf(["tp", "custom", "type:mod"])), ["custom"]);
  assert.deepEqual(plain(pkg.FEATURED_TAGS.map((f) => f.id)), [
    "adventure", "cursed", "decoration", "economy", "equipment", "food", "game-mechanics", "library", "magic", "management",
    "minigame", "mobs", "optimization", "social", "storage", "technology", "transportation", "utility", "worldgen",
  ]);
  let facet = pkg.includeTag(pkg.EMPTY_FACET, "lse");
  assert.deepEqual(plain(facet), { inc: ["lse"], exc: [] });
  facet = pkg.excludeTag(facet, "lse");
  assert.deepEqual(plain(facet), { inc: [], exc: ["lse"] });
  facet = pkg.includeTag(facet, "lse");
  assert.deepEqual(plain(facet), { inc: ["lse"], exc: [] });
  facet = pkg.includeTag(facet, "lse");
  assert.deepEqual(plain(facet), { inc: [], exc: [] });
});

test("licenses", () => {
  assert.equal(pkg.licenseFamily("mit"), "permissive");
  assert.equal(pkg.licenseFamily("BSD-2-Clause"), "permissive");
  assert.equal(pkg.licenseFamily("LGPL-2.1"), "weak-copyleft");
  assert.equal(pkg.licenseFamily("AGPL-3.0"), "copyleft");
  assert.equal(pkg.licenseFamily("NOASSERTION"), "other");
  assert.equal(pkg.licenseFamily(undefined), "none");
  assert.equal(pkg.licenseOf({ id: "github.com/Copper-Lamp/BSChat", license: "NOASSERTION" }), "AGPL-3.0");
  assert.equal(pkg.licenseOf({ id: "github.com/Ieckseyr/HologramLib" }), "MIT");
  assert.equal(pkg.licenseOf({ id: "github.com/a/b", license: "" }), undefined);
  // license= as the site reads it: families in any case, SPDX ids as a mod spells them.
  assert.deepEqual(plain(pkg.licenseFilterValues(["Permissive", "mit", "MIT", "WTFPL"])), ["permissive", "mit", "WTFPL"]);
  const spdx = pkg.facetOptions(entries).license.flatMap((o) => o.ids);
  assert.deepEqual(plain(pkg.licenseFilterValues(["Permissive", "mit", "MIT", "WTFPL", "NONE"], spdx)), ["permissive", "MIT", "none"]);
  assert.equal(run({ license: plain(pkg.licenseFilterValues(["Permissive"])) }).matched.length, 38);
});

test("variant choice (A2) on the fixture details", () => {
  // the fixture is a tooth.json's (version 4 of the catalogue): "client" is folded into ""
  const arke = detail("github.com/LiteLDev/Arke");
  assert.equal(pkg.preferredVariant(arke.versions[0].variants, "client", "win-x64"), "");
  assert.equal(pkg.preferredVariant(arke.versions[0].variants, "server"), undefined);
  assert.equal(arke.latest.variant, "");

  const lse = detail("github.com/LiteLDev/LegacyScriptEngine");
  const latest = lse.versions[0].variants;
  assert.deepEqual(plain(pkg.qualifyingVariants(latest, "client", "win-x64")), ["", "lua", "nodejs", "python", "quickjs"]);
  assert.equal(pkg.preferredVariant(latest, "server"), "", "the site's latest.variant");
  assert.equal(lse.latest.variant, "");
  assert.equal(pkg.preferredVariant(latest, "client", "android-arm64"), undefined);
  assert.deepEqual(plain(pkg.selfVariantAliases(lse)), ["client_lua", "client_quickjs", "lua", "quickjs"]);

  const files = pkg.variantFiles(lse, "", "client", "win-x64");
  assert.equal(files[0].version, "0.23.1");
  assert.deepEqual(plain(files[0].llRanges), ["26.60.*"]);
  assert.ok(!Object.keys(files[0].otherDeps).some(pkg.isLeviLaminaKey));

  const pland = detail("github.com/IceBlcokMC/PLand");
  assert.equal(pkg.preferredVariant(pland.versions[0].variants, "client", "win-x64"), undefined, "server only");
  assert.equal(pkg.preferredVariant(pland.versions[0].variants, "server"), "");
  assert.equal(pland.owner, "IceBlcokMC");
  assert.equal(pkg.licenseFamily(pkg.licenseOf(pland)), "copyleft");

  assert.equal(pkg.compareVariantNames("", "client") > 0, true);
  assert.equal(pkg.variantIdentifier("github.com/a/b#x", ""), "github.com/a/b#");
});

test("game versions", () => {
  assert.equal(pkg.catalogGameVersion("1.21.50.07"), "1.21.50");
  assert.equal(pkg.catalogGameVersion("1.26.051.1"), "1.26.51");
  assert.ok(pkg.compareGameVersions("1.26.10", "1.21.132") > 0);
  assert.ok(pkg.compareGameVersions("1.0.0-beta", "1.0.0") < 0);
});

test("popularity ranks match the shared heat fixture (and internal/modindex.Ranks)", () => {
  const { mods } = readJSON("heat.json");
  const ranks = plain(pkg.popularityRanks(mods.map((m) => m.stars), mods.map((m) => m.downloads ?? 0)));
  assert.deepEqual(ranks, mods.map((m) => ({ percentile: m.percentile, heat: m.heat })));
  // parseModCatalog ranks the whole index, a missing download count being 0.
  const parsed = pkg.parseModCatalog({ mods });
  assert.deepEqual(plain(parsed.map((e) => [e.percentile, e.heat])), mods.map((m) => [m.percentile, m.heat]));
  assert.deepEqual(plain(pkg.popularityRanks([], [])), []);
});

test("popularity sorts by percentile, then the last updated", () => {
  const mods = [
    { id: "a", stars: 5, updated: "2024-01-01T00:00:00Z" },
    { id: "b", stars: 50, updated: "2023-01-01T00:00:00Z" },
    { id: "c", stars: 5, updated: "2025-01-01T00:00:00Z" },
    { id: "D", stars: 5, updated: "2025-01-01T00:00:00Z" },
  ];
  const list = pkg.parseModCatalog({ mods });
  assert.deepEqual(ids([...list].sort(pkg.compareEntries("popularity", null))), ["b", "c", "D", "a"]);
  assert.deepEqual(ids([...list].sort(pkg.compareEntries("updated", null))), ["c", "D", "a", "b"]);
});

test("a pre-release is a version with a \"-\"", () => {
  const d = pkg.parseCatalogModDetail({ id: "github.com/a/b", versions: [
    { version: "1.0.0-rc.1", prerelease: false }, { version: "0.9.0", prerelease: true }] });
  assert.deepEqual(plain(d.versions.map((v) => v.prerelease)), [true, false]);
});

test("the Category filter: mods and modpacks (an index without kinds: its modpack flag)", () => {
  assert.deepEqual(plain(pkg.MOD_CATEGORIES), ["mod", "modpack", "addon", "world"]);
  // The shared fixture has no modpack and no kinds: every mod is a mod.
  assert.ok(entries.every((e) => e.modpack === false && plain(pkg.categoriesOf(e)).join() === "mod"));
  assert.deepEqual(plain(run().counts.category), { mod: 111, modpack: 0, addon: 0, world: 0 });
  assert.deepEqual(plain(pkg.facetOptions(entries).category), ["mod", "modpack", "addon", "world"]);

  const list = pkg.parseModCatalog({ mods: [
    { id: "github.com/a/pack", modpack: true, deps: { "github.com/a/b": "^1.0.0" } },
    { id: "github.com/a/mod", deps: { "github.com/a/b": "^1.0.0" } },
    { id: "github.com/a/other", modpack: "true" },
  ] });
  assert.deepEqual(plain(list.map((e) => e.modpack)), [true, false, false], "only modpack: true marks one");
  assert.deepEqual(ids(run({ category: ["modpack"] }, "", list).matched), ["github.com/a/pack"]);
  assert.deepEqual(ids(run({ category: ["mod"] }, "", list).matched), ["github.com/a/mod", "github.com/a/other"]);
  assert.equal(run({ category: ["mod", "modpack"] }, "", list).matched.length, 3, "category values are OR");
  // Each option counted as if it were the group's only value, within the other filters.
  assert.deepEqual(plain(run({ category: ["modpack"] }, "", list).counts.category), { mod: 2, modpack: 1, addon: 0, world: 0 });
  assert.deepEqual(plain(run({ dep: ["github.com/a/b"] }, "", list).counts.category), { mod: 1, modpack: 1, addon: 0, world: 0 });
  assert.equal(pkg.filterCount({ ...pkg.DEFAULT_QUERY_STATE, category: ["modpack"], dep: ["x"] }), 2);
  assert.deepEqual(plain(pkg.clearFilters({ ...pkg.DEFAULT_QUERY_STATE, category: ["mod"], q: "x" })), { ...plain(pkg.DEFAULT_QUERY_STATE), q: "x" });
  // category= in any case, each once, in the group's order; unknown values go.
  assert.deepEqual(plain(pkg.categoryValues(["MODPACK", " mod ", "modpack", "plugin"])), ["mod", "modpack"]);
  assert.deepEqual(plain(pkg.categoryValues(["World", "addon"])), ["addon", "world"]);
});

test("the Category filter: the index's kinds, a mod in each of them", () => {
  const list = pkg.parseModCatalog({ mods: [
    { id: "github.com/a/mod", kinds: ["mod"] },
    { id: "github.com/a/both", kinds: ["addon", "mod"] },
    { id: "github.com/a/addon", kinds: ["addon"] },
    { id: "github.com/a/world", kinds: ["world", "skin"] },
    { id: "github.com/a/pack", modpack: true, kinds: ["modpack"] },
    // a modpack is only a modpack; unknown or empty kinds fall back to the modpack flag
    { id: "github.com/a/odd", kinds: ["mod", "modpack"] },
    { id: "github.com/a/none", kinds: [] },
  ] });
  assert.deepEqual(plain(list.map((e) => e.kinds)), [["mod"], ["mod", "addon"], ["addon"], ["world"], ["modpack"], ["modpack"], ["mod"]]);
  assert.deepEqual(ids(run({ category: ["addon"] }, "", list).matched).sort(), ["github.com/a/addon", "github.com/a/both"]);
  assert.deepEqual(ids(run({ category: ["mod"] }, "", list).matched).sort(), ["github.com/a/both", "github.com/a/mod", "github.com/a/none"]);
  assert.deepEqual(ids(run({ category: ["world"] }, "", list).matched), ["github.com/a/world"]);
  assert.deepEqual(plain(run({}, "", list).counts.category), { mod: 3, modpack: 2, addon: 2, world: 1 });
});

test("a detail's category is its latest version's", () => {
  const entry = (deps) => ({ "": [{ side: "client", platform: "win-x64", deps }] });
  const of = (latest, versions) => pkg.detailIsModpack(pkg.parseCatalogModDetail({ id: "github.com/a/b", latest, versions }));
  assert.equal(of(undefined, [{ version: "2.0.0", variants: entry({ "@modpack": "*" }) }, { version: "1.0.0", variants: entry({}) }]), true);
  assert.equal(of(undefined, [{ version: "2.0.0", variants: entry({}) }, { version: "1.0.0", variants: entry({ "@modpack": "*" }) }]), false);
  assert.equal(of({ version: "1.0.0" }, [{ version: "2.0.0-rc.1", variants: entry({}) }, { version: "1.0.0", variants: entry({ "@modpack": "*" }) }]), true);
  // Any entry of any variant, side or platform.
  assert.equal(of(undefined, [{ version: "1.0.0", variants: { "": [{ side: "server", platform: "linux-x64", deps: { "@modpack": "*" } }] } }]), true);
  assert.equal(of(undefined, []), false);
});

test("legacy client variants: folded as the catalogue's version 5 has them", () => {
  assert.equal(pkg.foldVariantName("client"), "");
  assert.equal(pkg.foldVariantName("client_lua"), "lua");
  assert.equal(pkg.foldVariantName("client_"), "client_");
  assert.equal(pkg.foldVariantName("lua"), "lua");
  assert.equal(pkg.foldVariantIdentifier("github.com/a/b#client"), "github.com/a/b#");
  assert.equal(pkg.foldVariantIdentifier("github.com/a/b#client_lua"), "github.com/a/b#lua");
  assert.equal(pkg.foldVariantIdentifier("github.com/a/b"), "github.com/a/b");
  assert.equal(pkg.displayIdentity("github.com/a/b#client"), "github.com/a/b");
  assert.equal(pkg.displayIdentity("github.com/a/b#client_lua"), "github.com/a/b#lua");
  assert.equal(pkg.displayIdentity("github.com/a/b#"), "github.com/a/b#");

  const entry = (side, platform = "win-x64", deps = {}) => ({ side, platform, deps, modpack: false });
  const folded = plain(pkg.foldLegacyClientVariants({
    variants: {
      "": [entry("server"), entry("client", "win-x64", { x: "1" })],
      client: [entry("server"), entry("client", "win-x64", { y: "1" })],
      lua: [entry("server")],
      client_lua: [entry("client")],
      client_other: [entry("server")],
    },
  }));
  assert.deepEqual(Object.keys(folded).sort(), ["", "client_other", "lua"]);
  assert.deepEqual(folded[""], [entry("server"), entry("client", "win-x64", { y: "1" })]);
  assert.deepEqual(folded.lua, [entry("server"), entry("client")]);
  // a lip.toml version is as published
  const toml = { format: 4, variants: { client: [entry("client")] } };
  assert.equal(pkg.foldLegacyClientVariants(toml), toml.variants);

  // version 4 (as published) and version 5 (folded) of the catalogue read the same
  const v4 = plain(detail("github.com/LiteLDev/LegacyScriptEngine"));
  const v5 = plain(detail("v5/github.com/LiteLDev/LegacyScriptEngine"));
  assert.deepEqual(v4.versions.map((v) => v.variants), v5.versions.map((v) => v.variants));
  assert.equal(v4.latest.variant, v5.latest.variant);
});

test("a dependency on the client game is a game range, not a package to install", () => {
  assert.ok(pkg.isClientGameKey("github.com/LiteLDev/minecraft"));
  assert.ok(pkg.isClientGameKey("GitHub.com/liteldev/Minecraft#x"));
  assert.ok(!pkg.isClientGameKey("github.com/LiteLDev/minecraft-extra"));
  assert.ok(!pkg.isClientGameKey("github.com/LiteLDev/LeviLamina"));
  const modpack = pkg.parseCatalogModDetail({
    id: "github.com/a/pack",
    name: "pack",
    versions: [
      {
        version: "1.0.0",
        variants: {
          "": [{
            side: "client", platform: "win-x64",
            deps: { "@modpack": "*", "github.com/LiteLDev/minecraft": "1.21.130", "github.com/a/b": "^1.0.0" },
          }],
        },
      },
    ],
  });
  const files = pkg.variantFiles(modpack, "", "client", "win-x64");
  assert.deepEqual(plain(files[0].gameRanges), ["1.21.130"]);
  assert.deepEqual(plain(files[0].llRanges), []);
  assert.deepEqual(plain(files[0].otherDeps), { "github.com/a/b": "^1.0.0" });
});

test("names: bare deps keys, game dependencies and levimc.internal", () => {
  assert.equal(pkg.expandBare("bds"), "github.com/LiteLDev/bds");
  assert.equal(pkg.expandBare("LeviLamina#client"), "github.com/LiteLDev/LeviLamina#client");
  assert.equal(pkg.expandBare("example.com/x"), "example.com/x");
  assert.equal(pkg.expandBare("@modpack"), "@modpack");
  assert.equal(pkg.isGameDependency("minecraft"), true);
  assert.equal(pkg.isGameDependency("github.com/LiteLDev/bds"), true);
  assert.equal(pkg.isGameDependency("github.com/LiteLDev/bds#x"), false);
  assert.equal(pkg.isGameDependency("LeviLamina"), false);
  // levimc.internal is never shown; the id itself is what is looked up.
  assert.equal(pkg.displayPackageId("levimc.internal/mcpack/0d6f8c2a"), "mcpack/0d6f8c2a");
  assert.equal(pkg.displayPackageId("github.com/LiteLDev/LeviLamina"), "github.com/LiteLDev/LeviLamina");
  const [mod] = pkg.parseModCatalog({ mods: [{ id: "example.com/m", deps: { bds: "1.21.130", minecraft: "*", LeviLamina: "1.7.0", "@modpack": "*" } }] });
  assert.deepEqual(plain(mod.deps), { "github.com/LiteLDev/LeviLamina": "1.7.0" });
});
