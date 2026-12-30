// Run against npm run dev:ui-review. The managed-content scenario of the
// preview fixture installs three packages (one the catalogue describes, one
// CurseForge describes, one no market has) next to content imported by hand.
const assert = require("node:assert/strict");
const { chromium } = require(process.env.PLAYWRIGHT_MODULE || "playwright");
const translations = require("../src/assets/locales/zh_CN.json");
const baseURL = process.env.UI_REVIEW_URL || "http://127.0.0.1:5174/";

async function run() {
  const browser = await chromium.launch({ channel: process.env.UI_REVIEW_BROWSER || "msedge" });
  try {
    const page = await browser.newPage();
    const errors = [];
    page.on("pageerror", error => errors.push(error.message));
    const navigate = route => page.evaluate(hash => { location.hash = hash; }, route);
    const source = translations.resource.source;

    // The packages page shows each package as its market describes it.
    await page.goto(`${baseURL}?scenario=managed-content#/content/packages`);
    const packageCards = page.getByTestId("package-card");
    await packageCards.filter({ hasText: "Managed Mod" }).waitFor();
    assert.equal(await packageCards.count(), 3);
    const catalogCard = packageCards.filter({ hasText: "Managed Mod" });
    await catalogCard.getByText(source.catalog, { exact: true }).waitFor();
    await catalogCard.getByText("A mod the catalogue describes.").waitFor();
    assert.equal(await catalogCard.locator("img").getAttribute("src"), "/src/assets/images/LeviLamina.png");
    const curseCard = packageCards.filter({ hasText: "Fixture CF Addon" });
    await curseCard.getByText(source.curseforge, { exact: true }).waitFor();
    await curseCard.getByText("1.2万", { exact: true }).waitFor();
    // A package no market has is described by its package file.
    const localCard = packageCards.filter({ hasText: "Local package" });
    await localCard.getByText(source["lip-local"], { exact: true }).waitFor();
    await localCard.getByText("Installed from a local package file.").waitFor();
    // The market descriptions were asked for once, from the cache.
    const metaCalls = await page.evaluate(() => window.__audit.resourceMetaCalls);
    assert.equal(metaCalls.length, 1);
    assert.equal(metaCalls[0][1], false);
    // Refreshing fetches them again.
    await page.getByRole("button", { name: translations.common.refresh, exact: true }).click();
    await page.waitForFunction(() => window.__audit.resourceMetaCalls.some(call => call[1] === true));

    // A package no market has opens its own details page.
    await localCard.getByRole("button", { name: /Local package/ }).first().click();
    await page.getByTestId("resource-item-page").waitFor();
    await page.getByTestId("installed-package-panel").waitFor();
    assert.match(await page.evaluate(() => location.hash), /#\/content\/item\?package=example\.com/);

    // The resource packs page shows a managed pack as its market describes
    // it, under one name; a pack imported by hand as its files do.
    await navigate("/content/resourcePacks");
    const packCards = page.getByTestId("pack-card");
    await packCards.filter({ hasText: "Hand pack" }).waitFor();
    const managedPack = packCards.filter({ has: page.getByRole("heading", { name: "Managed Mod" }) });
    await managedPack.waitFor();
    assert.equal(await managedPack.getByText("Managed pack", { exact: true }).count(), 0);
    await managedPack.getByText(source.catalog, { exact: true }).waitFor();
    const handPack = packCards.filter({ hasText: "Hand pack" });
    assert.equal(await handPack.getByText(source.catalog, { exact: true }).count(), 0);

    // Deleting a managed pack asks to uninstall its package instead.
    await managedPack.getByRole("button", { name: translations.common.delete, exact: true }).click({ force: true });
    const dialog = page.getByRole("dialog");
    await dialog.getByText("github.com/Fixture/ManagedMod").waitFor();
    await page.keyboard.press("Escape");
    await dialog.waitFor({ state: "detached" });

    // A pack imported by hand opens its local details page.
    await handPack.getByRole("button", { name: /Hand pack/ }).first().click();
    const details = page.getByTestId("resource-item-page");
    await details.getByRole("heading", { name: "Hand pack" }).waitFor();
    await details.getByText(source.unmanaged, { exact: true }).waitFor();
    await details.getByText("Imported by hand.").waitFor();

    // The mods page shows the managed mod with its market's logo and the
    // mod imported by hand with its manifest.
    await navigate("/mods");
    const modCards = page.getByTestId("mod-card");
    await modCards.filter({ hasText: "Hand mod" }).waitFor();
    const managedMod = modCards.filter({ hasText: "Managed Mod" });
    await managedMod.waitFor();
    assert.equal(await managedMod.getByText("ManagedModDll", { exact: true }).count(), 0);
    assert.equal(await managedMod.locator("img").getAttribute("src"), "/src/assets/images/LeviLamina.png");
    assert.equal(await modCards.filter({ hasText: "Hand mod" }).locator("img").count(), 0);

    const modsPage = page.locator("#mods-drop-zone");
    assert.equal(await modsPage.getByRole("tab").count(), 0);
    const search = modsPage.getByRole("textbox");
    await search.fill("Hand");
    await managedMod.waitFor({ state: "hidden" });
    await modsPage.getByRole("button", { name: translations.audit.mods.clear_search }).click();
    await managedMod.waitFor();
    await modsPage.getByText(translations.mods.only_enabled, { exact: true }).click();
    await modsPage.getByRole("button", { name: translations.audit.mods.clear_filters }).click();
    await managedMod.waitFor();

    const handMod = modCards.filter({ hasText: "Hand mod" });
    await managedMod.getByText("Managed Mod").click();
    assert.equal(await managedMod.getByRole("checkbox").isChecked(), false);
    assert.equal(new URL(page.url()).hash, "#/mods");
    await handMod.getByText("Hand mod").dblclick();
    assert.equal(new URL(page.url()).hash, "#/mods");
    await managedMod.getByText("Managed Mod").dblclick();
    await page.waitForFunction(() => location.hash !== "#/mods");
    assert.notEqual(new URL(page.url()).hash, "#/mods");

    // A CurseForge project's page tells it is installed, shows the README of
    // its GitHub source, and sanitizes its description.
    await navigate("/curseforge/mod/4242");
    await page.getByTestId("installed-package-panel").waitFor();
    await page.locator("#cf-description").waitFor();
    assert.equal(await page.locator("#cf-description img[onerror]").count(), 0);
    assert.equal(await page.evaluate(() => Boolean(window.__audit.descriptionScriptRan)), false);
    await page.getByRole("tab", { name: translations.resource.readme, exact: true }).click();
    await page.getByRole("heading", { name: "Fixture README" }).waitFor();

    assert.deepEqual(errors, []);
  } finally {
    await browser.close();
  }
}

run().catch(error => {
  console.error(error);
  process.exitCode = 1;
});
