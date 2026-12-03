import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { runInNewContext } from "node:vm";
import test from "node:test";
import ts from "typescript";

function transpile(path) {
  const source = readFileSync(new URL(path, import.meta.url), "utf8");
  return ts.transpileModule(source, {
    compilerOptions: {
      module: ts.ModuleKind.CommonJS,
      target: ts.ScriptTarget.ES2022,
    },
  }).outputText;
}

function loadModule(path, dependencies, globals = {}) {
  const exports = {};
  runInNewContext(transpile(path), {
    exports,
    ...globals,
    require(name) {
      assert.ok(name in dependencies, `unexpected dependency: ${name}`);
      return dependencies[name];
    },
  });
  return exports;
}

const MOD_ID = "github.com/LiteLDev/ExampleMod";
const INDEX_URL = "https://levimc.org/api/v4/mods/index.json";
const DETAIL_URL = `https://levimc.org/api/v4/mods/${MOD_ID}/index.json`;

const catalog = {
  mods: [
    {
      id: MOD_ID,
      name: "ExampleMod",
      side: ["client"],
      platform: ["win-x64"],
    },
  ],
};

const detailWithVersion = (version) => ({
  id: MOD_ID,
  name: "ExampleMod",
  versions: [
    {
      version,
      prerelease: false,
      variants: {
        "": [{ side: "client", platform: "win-x64", deps: {} }],
      },
    },
  ],
});

/**
 * content.ts with a mocked clock and network: `server.version` is what the
 * mod's detail currently says, `server.fail` makes every request fail.
 */
function setup() {
  const clock = { now: 1_000_000 };
  const server = { version: "1.0.0", fail: false, urls: [] };
  const FakeDate = class extends Date {
    static now() {
      return clock.now;
    }
  };
  const version = loadModule("../src/utils/version.ts", {});
  const modCatalog = loadModule("../src/utils/modCatalog.ts", {});
  const content = loadModule(
    "../src/utils/content.ts",
    {
      "./fs": {},
      "./version": version,
      "./modCatalog": modCatalog,
      "bindings/github.com/liteldev/LeviLauncher/internal/app/userservice": {},
    },
    {
      AbortController,
      setTimeout,
      clearTimeout,
      Date: FakeDate,
      fetch: async (url) => {
        server.urls.push(String(url));
        if (server.fail) throw new Error("offline");
        // The body is taken before any delay, as a response already sent.
        const body = String(url) === INDEX_URL ? catalog : detailWithVersion(server.version);
        if (server.hook) await server.hook(String(url));
        return { ok: true, status: 200, json: async () => body };
      },
    },
  );
  return { clock, server, content };
}

const latestVersion = (pkg) => pkg?.variantDetails?.[0]?.versions?.[0];

test("the package index is reused within its TTL", async () => {
  const { clock, server, content } = setup();

  const first = await content.fetchPackagesIndex();
  assert.equal(first.length, 1);
  assert.deepEqual(server.urls, [INDEX_URL, DETAIL_URL]);
  assert.equal(content.isPackageIndexCacheFresh(), true);

  server.version = "1.1.0";
  clock.now += content.PKG_INDEX_CACHE_TTL_MS - 1;
  await content.fetchPackagesIndex();
  assert.equal(server.urls.length, 2, "no refetch within the TTL");
  assert.equal(latestVersion(await content.fetchPackageDetail(MOD_ID)), "1.0.0");
});

test("the package index is refetched once older than its TTL", async () => {
  const { clock, server, content } = setup();
  await content.fetchPackagesIndex();

  server.version = "1.1.0";
  clock.now += content.PKG_INDEX_CACHE_TTL_MS;
  assert.equal(content.isPackageIndexCacheFresh(), false);

  await content.fetchPackagesIndex();
  assert.deepEqual(server.urls, [INDEX_URL, DETAIL_URL, INDEX_URL, DETAIL_URL]);
  assert.equal(content.isPackageIndexCacheFresh(), true);
  assert.equal(latestVersion(await content.fetchPackageDetail(MOD_ID)), "1.1.0");
});

test("concurrent loads of a stale package index share one fetch", async () => {
  const { clock, server, content } = setup();
  await content.fetchPackagesIndex();
  clock.now += content.PKG_INDEX_CACHE_TTL_MS;

  await Promise.all([
    content.fetchPackagesIndex(),
    content.fetchPackageSelfVariantRelations(),
    content.fetchPackageModsSource(),
  ]);
  assert.equal(server.urls.filter((url) => url === INDEX_URL).length, 2);
});

test("a load that finishes after a newer forced one does not overwrite it", async () => {
  const { clock, server, content } = setup();
  await content.fetchPackagesIndex();
  clock.now += content.PKG_INDEX_CACHE_TTL_MS;

  // The stale reload's detail request resolves only after the forced one.
  let releaseSlow;
  const slow = new Promise((resolve) => {
    releaseSlow = resolve;
  });
  let detailCalls = 0;
  server.version = "1.1.0";
  server.hook = async (url) => {
    if (url === DETAIL_URL && detailCalls++ === 0) await slow;
  };

  const staleLoad = content.fetchPackagesIndex();
  await new Promise((resolve) => setTimeout(resolve, 0));
  server.version = "1.2.0";
  await content.fetchPackagesIndex({ forceRefresh: true });
  releaseSlow();
  await staleLoad;

  assert.equal(detailCalls, 2, "both loads reached the detail");
  assert.equal(latestVersion(await content.fetchPackageDetail(MOD_ID)), "1.2.0");
  assert.equal(content.isPackageIndexCacheFresh(), true);
});

test("forceRefresh refetches a fresh package index", async () => {
  const { server, content } = setup();
  await content.fetchPackagesIndex();
  server.version = "1.2.0";

  await content.fetchPackagesIndex({ forceRefresh: true });
  assert.equal(server.urls.filter((url) => url === INDEX_URL).length, 2);
  assert.equal(latestVersion(await content.fetchPackageDetail(MOD_ID)), "1.2.0");
});

test("a stale package index is served when refetching it fails", async () => {
  const { clock, server, content } = setup();
  await content.fetchPackagesIndex();

  server.fail = true;
  clock.now += content.PKG_INDEX_CACHE_TTL_MS + 1;
  const stale = await content.fetchPackagesIndex();
  assert.equal(stale.length, 1);
  assert.equal(server.urls.filter((url) => url === INDEX_URL).length, 2);
  assert.equal(content.isPackageIndexCacheFresh(), false, "still due for a refetch");

  // Right after the failure the stale index is served without a retry.
  server.fail = false;
  server.version = "2.0.0";
  await content.fetchPackagesIndex();
  await content.fetchPackageSelfVariantRelations();
  assert.equal(server.urls.filter((url) => url === INDEX_URL).length, 2);

  clock.now += 60_000;
  await content.fetchPackagesIndex();
  assert.equal(server.urls.filter((url) => url === INDEX_URL).length, 3);
  assert.equal(content.isPackageIndexCacheFresh(), true);
  assert.equal(latestVersion(await content.fetchPackageDetail(MOD_ID)), "2.0.0");
});

test("with no index loaded, a failed fetch still throws", async () => {
  const { server, content } = setup();
  server.fail = true;
  await assert.rejects(content.fetchPackagesIndex(), /offline/);
});

test("offline, a direct detail falls back to the stale catalogue's", async () => {
  const { clock, server, content } = setup();
  await content.fetchPackagesIndex();

  server.fail = true;
  clock.now += content.PKG_INDEX_CACHE_TTL_MS;
  const detail = await content.fetchPackageDetailDirect(MOD_ID);
  assert.equal(latestVersion(detail), "1.0.0");
  assert.equal(server.urls.at(-1), DETAIL_URL, "it tried the network first");
});

test("a directly fetched detail expires with the same TTL and falls back when offline", async () => {
  const { clock, server, content } = setup();

  const first = await content.fetchPackageDetailDirect(MOD_ID);
  assert.equal(latestVersion(first), "1.0.0");
  await content.fetchPackageDetailDirect(MOD_ID);
  assert.equal(server.urls.length, 1, "reused within the TTL");

  server.version = "1.1.0";
  clock.now += content.PKG_INDEX_CACHE_TTL_MS;
  assert.equal(latestVersion(await content.fetchPackageDetailDirect(MOD_ID)), "1.1.0");
  assert.equal(server.urls.length, 2);

  server.fail = true;
  clock.now += content.PKG_INDEX_CACHE_TTL_MS;
  assert.equal(latestVersion(await content.fetchPackageDetailDirect(MOD_ID)), "1.1.0");
  await assert.rejects(
    content.fetchPackageDetailDirect(MOD_ID, { forceRefresh: true }),
    /offline/,
  );
});
