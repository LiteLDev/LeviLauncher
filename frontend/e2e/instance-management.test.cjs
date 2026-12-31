// Run with dev:ui-review. Assert the player passed to the bindings, not just the sidebar label.
const assert = require("node:assert/strict");
const { chromium } = require(process.env.PLAYWRIGHT_MODULE || "playwright");
const t = require("../src/assets/locales/zh_CN.json");
const baseURL = process.env.UI_REVIEW_URL || "http://127.0.0.1:5174/";

async function checkHistory(page, route, label, method) {
  await page.goto(`${baseURL}?scenario=content-import#/content`);
  const text = name => page.getByText(name, { exact: true });
  await text("Preview player").first().waitFor();
  await text(label).last().click();
  await page.waitForURL(`**#/content/${route}`);
  const waitForPlayer = player => page.waitForFunction(({ method, player }) =>
    window.__audit.calls.some(call => call.name === method &&
      (method === "ListDir" ? call.args[0].includes(player) && call.args[0].includes("minecraftWorlds")
        : call.args[1] === player)), { method, player });
  await waitForPlayer("player-one");
  await text("Preview player").first().click();
  await page.getByRole("menuitemradio", { name: "Second player" }).click();
  await waitForPlayer("player-two");
  await text(t.contentpage.resource_packs).first().click();
  await page.waitForURL("**#/content/resourcePacks");
  await page.waitForFunction(() => window.__audit.calls.some(call =>
    call.name === "ListPackDetailsForVersion" && call.args[2] === 6));
  await page.evaluate(() => { window.__audit.calls = []; });
  await page.goBack();
  await page.waitForURL(`**#/content/${route}`);
  await text("Second player").first().waitFor();
  await waitForPlayer("player-two");
  const stale = await page.evaluate(name => window.__audit.calls.some(
    call => call.name === name && call.args.some(value => String(value).includes("player-one")),
  ), method);
  assert.equal(stale, false, route);
}

async function checkLastResource(page) {
  await page.addInitScript(() => {
    window.__auditOverrides = {
      IsVcRuntimeInstalled: true, IsGamingServicesInstalled: true, IsGameInputInstalled: true,
    };
  });
  await page.goto(`${baseURL}?scenario=managed-content#/content/resourcePacks`);
  await page.getByText("模组", { exact: true }).first().click();
  await page.waitForURL("**#/mods");
  await page.getByText("首页", { exact: true }).first().click();
  await page.getByRole("button", { name: t.common.view_all, exact: true }).click();
  await page.waitForURL("**#/content/resourcePacks");
}

async function checkUpdates(page, gameVersion, hasCompatibleFile) {
  await page.addInitScript(({ gameVersion, hasCompatibleFile }) => {
    const file = (id, game) => ({
      id, modId: 4242, releaseType: 1, isAvailable: true, gameVersions: [game],
      fileName: "demo.mcaddon", downloadUrl: "https://example.com/demo.mcaddon",
    });
    const latestFiles = [file(7100, "26.70")];
    const mod = { id: 4242, name: "Fixture CF Addon", authors: [], categories: [], links: {}, latestFiles };
    window.__auditOverrides = {
      GetVersionMeta: gameVersion ? { name: "UI test instance", gameVersion } : null,
      GetCurseForgeModsByIDs: { data: [mod] },
      GetCurseForgeModFiles: { data: hasCompatibleFile ? [...latestFiles, file(7050, "26.60")] : latestFiles },
    };
  }, { gameVersion, hasCompatibleFile });
  await page.goto(`${baseURL}?scenario=managed-content#/content/packages`);
  const card = page.getByTestId("package-card").filter({ hasText: "Fixture CF Addon" });
  await card.waitFor();
  const canUpdate = hasCompatibleFile && gameVersion === "1.26.60.05";
  const updateAll = page.getByRole("button", { name: new RegExp(t.mods.update_all_button) });
  if (canUpdate) {
    await updateAll.waitFor();
    await card.getByText(/7000.*7050/).waitFor();
  } else {
    await page.waitForFunction(() => window.__audit.calls.some(call => call.name === "GetCurseForgeModsByIDs"));
    assert.equal(await updateAll.count(), 0);
  }
  await card.getByRole("button", { name: /Fixture CF Addon/ }).first().click();
  await page.locator("#cf-description").waitFor();
  const button = page.getByRole("button", {
    name: canUpdate ? t.mods.action_update : t.settings.wine.managed.version_installed, exact: true,
  });
  await button.waitFor();
  assert.equal(await button.isEnabled(), canUpdate);
}

(async () => {
  const browser = await chromium.launch({ channel: process.env.UI_REVIEW_BROWSER || "msedge" });
  const run = async (name, check) => {
    const page = await browser.newPage({ viewport: { width: 1050, height: 700 } });
    page.setDefaultTimeout(8000);
    const errors = [];
    page.on("pageerror", error => errors.push(error.message));
    await check(page);
    assert.deepEqual(errors, []);
    await page.close();
    console.log("PASS", name);
  };
  try {
    for (const [route, label, method] of [
      ["worlds", t.contentpage.worlds, "ListDir"],
      ["servers", t.contentpage.servers, "ListServers"],
      ["screenshots", t.contentpage.screenshots, "ListScreenshots"],
      ["skinPacks", t.contentpage.skin_packs, "ListPackDetailsForVersion"],
    ]) {
      await run(route, page => checkHistory(page, route, label, method));
    }
    await run("last resource", checkLastResource);
    await run("compatible fallback", page => checkUpdates(page, "1.26.60.05", true));
    await run("incompatible only", page => checkUpdates(page, "1.26.60.05", false));
    await run("missing instance version", page => checkUpdates(page, null, false));
    await run("invalid instance version", page => checkUpdates(page, "1.26.70x", false));
  } finally {
    await browser.close();
  }
})().catch(error => { console.error(error); process.exitCode = 1; });
