import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { runInNewContext } from "node:vm";
import test from "node:test";
import ts from "typescript";

function loadUtility(path, modules = {}) {
  const source = readFileSync(new URL(path, import.meta.url), "utf8");
  const output = ts.transpileModule(source, {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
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

const {
  curseForgeProjectOf,
  indexMetas,
  metaKey,
  packageKindOf,
  parseResourceMetas,
  pickReadme,
  resourceFromContent,
  resourceFromMod,
  resourceFromPackage,
} = loadUtility("../src/utils/resourceItem.ts");

const plain = (value) => JSON.parse(JSON.stringify(value));

const pkg = (over = {}) => ({
  identifier: "github.com/Owner/Mod",
  name: "Mod (file)",
  version: "1.0.0",
  explicit: true,
  folders: [],
  content: [],
  logo: "",
  description: "",
  tags: [],
  ...over,
});

const catalogMeta = {
  id: "github.com/Owner/Mod#client",
  source: "catalog",
  name: "Mod",
  summary: "A mod.",
  author: "Owner",
  authorUrl: "https://github.com/Owner",
  logo: "https://example.com/mod.png",
  tags: ["utility"],
  stars: 12,
  downloads: 3456,
  heat: 789,
  updated: "2026-01-02",
  created: "",
  license: "MIT",
  projectUrl: "https://github.com/Owner/Mod",
  sourceUrl: "https://github.com/Owner/Mod",
  issuesUrl: "https://github.com/Owner/Mod/issues",
  websiteUrl: "",
};

test("metaKey and curseForgeProjectOf match any form of a package id", () => {
  assert.equal(metaKey("github.com/Owner/Mod#client"), "github.com/owner/mod");
  assert.equal(metaKey(" github.com/Owner/Mod/ "), "github.com/owner/mod");
  assert.equal(curseForgeProjectOf("curseforge.com/42"), "42");
  assert.equal(curseForgeProjectOf("CurseForge.com/42#x"), "42");
  assert.equal(curseForgeProjectOf("curseforge.com/0"), null);
  assert.equal(curseForgeProjectOf("github.com/a/b"), null);
});

test("parseResourceMetas keeps the descriptions of the markets", () => {
  const metas = parseResourceMetas([catalogMeta, { id: "x", source: "other" }, null, { source: "catalog" }]);
  assert.equal(metas.length, 1);
  assert.equal(metas[0].name, "Mod");
  assert.equal(parseResourceMetas("").length, 0);
  assert.equal(indexMetas(metas).get("github.com/owner/mod").name, "Mod");
});

test("packageKindOf is the kind of what a package installed", () => {
  assert.equal(packageKindOf({ folders: ["a"], content: [] }), "mod");
  assert.equal(packageKindOf({ folders: [], content: [{ kind: "world", path: "w" }] }), "world");
  assert.equal(
    packageKindOf({ folders: [], content: [{ kind: "behavior", path: "b" }, { kind: "resource", path: "r" }] }),
    "mixed",
  );
  assert.equal(packageKindOf({ folders: [], content: [] }), "mod");
});

test("a package the catalogue has is described by the catalogue", () => {
  const item = plain(resourceFromPackage(pkg({ folders: ["mod"], logo: "https://example.com/own.png" }), catalogMeta));
  assert.equal(item.source, "catalog");
  assert.equal(item.title, "Mod");
  assert.deepEqual(item.icons, ["https://example.com/mod.png", "https://example.com/own.png"]);
  assert.deepEqual(item.author, { name: "Owner", url: "https://github.com/Owner" });
  assert.equal(item.downloads, 3456);
  assert.equal(item.heat, 789);
  assert.equal(item.stars, undefined);
  assert.equal(item.tagStyle, "catalog");
  assert.deepEqual(item.detail, { type: "catalog", id: "github.com/Owner/Mod" });
  assert.equal(item.packageSize, 1);
});

test("a CurseForge package opens its CurseForge page and counts downloads", () => {
  const meta = { ...catalogMeta, id: "curseforge.com/42", source: "curseforge", downloads: 500, stars: 0, heat: 0 };
  const item = plain(resourceFromPackage(pkg({ identifier: "curseforge.com/42" }), meta));
  assert.equal(item.source, "curseforge");
  assert.equal(item.downloads, 500);
  assert.equal(item.heat, undefined);
  assert.equal(item.tagStyle, "plain");
  assert.deepEqual(item.detail, { type: "curseforge", id: "42" });
  // Without a description it is still CurseForge's page.
  assert.deepEqual(plain(resourceFromPackage(pkg({ identifier: "curseforge.com/42" })).detail), {
    type: "curseforge",
    id: "42",
  });
});

test("a package no market has is described by its package file", () => {
  const item = plain(
    resourceFromPackage(
      pkg({ identifier: "github.com/Me/Local", logo: "https://example.com/l.png", description: "Mine.", tags: ["x"] }),
    ),
  );
  assert.equal(item.source, "lip-local");
  assert.equal(item.title, "Mod (file)");
  assert.equal(item.summary, "Mine.");
  assert.deepEqual(item.icons, ["https://example.com/l.png"]);
  assert.deepEqual(item.author, { name: "Me", url: "https://github.com/Me" });
  assert.equal(item.links.project, "https://github.com/Me/Local");
  assert.deepEqual(item.detail, { type: "package", id: "github.com/Me/Local" });
});

test("a pack a package installed is described by the market, its name kept", () => {
  const content = { kind: "resource", path: "/rp/a", name: "Pack A", description: "Own.", icon: "data:own" };
  const item = plain(
    resourceFromContent(content, pkg({ content: [{ kind: "resource", path: "/rp/a" }, { kind: "behavior", path: "/bp/a" }] }), catalogMeta),
  );
  assert.equal(item.source, "catalog");
  assert.equal(item.kind, "resource");
  assert.equal(item.title, "Mod");
  assert.equal(item.subtitle, "Pack A");
  assert.deepEqual(item.icons, ["https://example.com/mod.png", "data:own"]);
  assert.equal(item.packageSize, 2);
  assert.equal(item.key, "resource:/rp/a");
});

test("a pack imported by hand is described by its own files", () => {
  const item = plain(resourceFromContent({ kind: "world", path: "C:\\w\\abc", name: "", icon: "" }));
  assert.equal(item.source, "unmanaged");
  assert.equal(item.title, "abc");
  assert.deepEqual(item.icons, []);
  assert.deepEqual(item.detail, { type: "local", kind: "world", path: "C:\\w\\abc" });
});

test("a mod is described by its package's market, else its manifest", () => {
  const mod = { folder: "mod", name: "ModDll", author: "Someone", entry: "mod.dll" };
  const managed = plain(resourceFromMod(mod, pkg({ folders: ["mod"] }), catalogMeta));
  assert.equal(managed.title, "Mod");
  assert.equal(managed.subtitle, "ModDll");
  assert.equal(managed.packageId, "github.com/Owner/Mod");
  const own = plain(resourceFromMod(mod, undefined, undefined, catalogMeta));
  assert.equal(own.source, "unmanaged");
  assert.equal(own.title, "ModDll");
  assert.equal(own.summary, "mod.dll");
  assert.deepEqual(own.icons, ["https://example.com/mod.png"]);
  assert.deepEqual(own.author, { name: "Someone" });
});

test("pickReadme prefers the language, then its family, then the default", () => {
  const readmes = [
    { lang: null, text: "default" },
    { lang: "zh-CN", text: "chinese" },
    { lang: "ja", text: "japanese" },
    { lang: "de", text: "" },
  ];
  assert.equal(pickReadme(readmes, "zh_CN"), "chinese");
  assert.equal(pickReadme(readmes, "zh_HK"), "chinese");
  assert.equal(pickReadme(readmes, "ja_JP"), "japanese");
  assert.equal(pickReadme(readmes, "de_DE"), "default");
  assert.equal(pickReadme([{ lang: "fr", text: "french" }], "en_US"), "french");
  assert.equal(pickReadme([], "en_US"), "");
  assert.equal(pickReadme(undefined, "en_US"), "");
});

test("pickReadme gives Chinese in the script of the language", () => {
  // As levimc.org labels them: README.md, README.zh-Hans.md, README.zh-Hant.md.
  const readmes = [
    { lang: "en", text: "english" },
    { lang: "zh-Hans", text: "simplified" },
    { lang: "zh-Hant", text: "traditional" },
  ];
  assert.equal(pickReadme(readmes, "zh_CN"), "simplified");
  assert.equal(pickReadme(readmes, "zh_HK"), "traditional");
  assert.equal(pickReadme(readmes, "en_US"), "english");
  // The other script when the language's is missing.
  assert.equal(pickReadme(readmes.slice(0, 2), "zh_HK"), "simplified");
  assert.equal(pickReadme([readmes[0], readmes[2]], "zh_CN"), "traditional");
});

// The counts and dates of the stats in the Resource Hub (utils/formatting.ts).
const { compactNumber, relativeTime } = loadUtility("../src/utils/formatting.ts", {
  "@/utils/intlLocale": { getIntlLocale: () => "en-US" },
});

test("counts are compact in the UI language, at most one decimal", () => {
  assert.equal(compactNumber(999, "en-US"), "999");
  assert.equal(compactNumber(55912, "en-US"), "55.9K");
  assert.equal(compactNumber(999950, "en-US"), "1M");
  assert.equal(compactNumber(9999, "zh-CN"), "9999");
  assert.equal(compactNumber(55912, "zh-CN"), "5.6万");
  assert.equal(compactNumber(999950, "zh-CN"), "100万");
  // zh_HK is formatted as zh-TW (getIntlLocale).
  assert.equal(compactNumber(55912, "zh-TW"), "5.6萬");
});

test("list dates are relative: the largest whole unit, a month being 30 days", () => {
  const now = Date.parse("2026-12-06T12:00:00Z");
  const ago = (seconds) => new Date(now - seconds * 1000).toISOString();
  const day = 86400;
  assert.equal(relativeTime(ago(30), "en-US", now), "now");
  assert.equal(relativeTime(ago(90), "en-US", now), "1 minute ago");
  assert.equal(relativeTime(ago(3 * 3600 + 59 * 60), "en-US", now), "3 hours ago");
  assert.equal(relativeTime(ago(day), "en-US", now), "yesterday");
  assert.equal(relativeTime(ago(3 * day), "zh-CN", now), "3天前");
  assert.equal(relativeTime(ago(13 * day), "en-US", now), "last week");
  assert.equal(relativeTime(ago(45 * day), "zh-CN", now), "上个月");
  assert.equal(relativeTime(ago(364 * day), "en-US", now), "12 months ago");
  assert.equal(relativeTime(ago(800 * day), "en-US", now), "2 years ago");
  assert.equal(relativeTime("", "en-US", now), "");
  assert.equal(relativeTime("not a date", "en-US", now), "");
});

test("content ownership matches Windows aliases without folding POSIX paths", () => {
  const { contentPathKey } = loadUtility("../src/utils/resourceItem.ts");
  assert.equal(contentPathKey("D:\\游戏\\Packs\\RP\\"), contentPathKey("d:/游戏/packs/rp"));
  assert.equal(contentPathKey("\\\\host\\share\\RP"), contentPathKey("//HOST/share/rp"));
  assert.notEqual(contentPathKey("/Users/玩家/RP"), contentPathKey("/Users/玩家/rp"));
  assert.notEqual(contentPathKey("/Users/玩家/a\\b"), contentPathKey("/Users/玩家/a/b"));
});
