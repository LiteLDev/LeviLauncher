// Run against npm run dev:ui-review. Opens the LeviLamina version select (a
// list of 40 versions) in windows of several sizes and checks where its
// popover opens: below whenever 5 rows fit there, with 5 to 10 rows shown,
// and never cut by the window or the title bar.
const { chromium } = require(process.env.PLAYWRIGHT_MODULE || 'playwright');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const { runInNewContext } = require('node:vm');
const ts = require('typescript');
const translations = require('../src/assets/locales/zh_CN.json');
const routes = {};
runInNewContext(ts.transpileModule(fs.readFileSync(path.join(__dirname, '../src/constants/routes.ts'), 'utf8'), {
  compilerOptions: { module: ts.ModuleKind.CommonJS },
}).outputText, { exports: routes });
const { ROUTES } = routes;
const baseURL = process.env.UI_REVIEW_URL || 'http://127.0.0.1:5174/';
const outputDir = process.env.UI_REVIEW_OUTPUT;
const TITLE_BAR = 56;

// [width, height, the side it opens on]
const SIZES = [
  [600, 400, 'bottom'], // the smallest window: 5 rows fit nowhere, below shows the most
  [600, 700, 'bottom'],
  [1000, 600, 'bottom'],
  [1366, 768, 'bottom'],
  [2000, 1194, 'bottom'], // reported: opened to the left, cut by the window
  [2000, 600, 'bottom'],
  [2400, 450, 'right'], // 5 rows fit neither below nor above
  [3840, 2160, 'bottom'],
];

const measure = () => {
  const listbox = document.querySelector('[role="listbox"]');
  const popover = listbox.closest('[data-placement]');
  const box = popover.getBoundingClientRect();
  const rows = [...listbox.querySelectorAll('[role="option"]')].filter(option => {
    const r = option.getBoundingClientRect();
    return r.top >= box.top - 1 && r.bottom <= box.bottom + 1;
  });
  return {
    placement: popover.getAttribute('data-placement'),
    box: { left: box.left, top: box.top, right: box.right, bottom: box.bottom },
    rows: rows.length,
  };
};

(async () => {
  const browser = await chromium.launch();
  const context = await browser.newContext({ viewport: { width: 1024, height: 720 } });
  await context.addInitScript(usr => history.replaceState({ usr, key: 'select-popover', idx: 0 }, ''),
    { name: 'UI test instance', tab: 'loader', returnTo: ROUTES.instances });
  const page = await context.newPage();
  page.setDefaultTimeout(8000);
  const errors = [];
  page.on('pageerror', error => errors.push(error.message));
  try {
    await page.goto(`${baseURL}?scenario=pkg-progress&llVersions=40#${ROUTES.instanceSettings}`);
    await page.getByRole('button', { name: translations.catalog.files.install, exact: true }).click();
    const dialog = page.getByRole('dialog', { name: translations.versions.edit.loader.ll_select_version, exact: true });
    const trigger = dialog.locator('button[aria-haspopup="listbox"]');
    for (const [width, height, side] of SIZES) {
      const label = `${width}x${height}`;
      await page.setViewportSize({ width, height });
      await trigger.click();
      const listbox = page.locator('[role="listbox"]');
      await listbox.waitFor();
      // Measure once the popover's zoom-in animation has ended.
      await page.waitForFunction(() => {
        const popover = document.querySelector('[role="listbox"]')?.closest('[data-placement]');
        return popover && popover.getAnimations({ subtree: true }).every(a => a.playState !== 'running');
      });
      await page.waitForTimeout(150);
      const m = await page.evaluate(measure);
      if (outputDir) await page.screenshot({ path: path.join(outputDir, `select-popover-${label}.png`) });
      assert.equal(m.placement, side, `${label}: opens ${side}`);
      assert.ok(m.box.left >= -1 && m.box.right <= width + 1 && m.box.top >= TITLE_BAR - 1 && m.box.bottom <= height + 1,
        `${label}: the popover stays in the window below the title bar`);
      assert.ok(m.rows <= 10, `${label}: at most 10 rows (${m.rows})`);
      if (height >= 550) assert.ok(m.rows >= 5, `${label}: at least 5 rows (${m.rows})`);
      await page.keyboard.press('Escape');
      await listbox.waitFor({ state: 'detached' });
      console.log(`PASS ${label} ${m.placement} ${m.rows} rows`);
    }
    assert.deepEqual(errors, []);
  } finally {
    await browser.close();
  }
})().catch(error => {
  console.error(error);
  process.exit(1);
});
