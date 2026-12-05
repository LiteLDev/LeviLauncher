// Run against npm run dev:ui-review. Shell activation and imports use fixture APIs.
const { chromium } = require(process.env.PLAYWRIGHT_MODULE || 'playwright');
const assert = require('node:assert/strict');
const t = require('../src/assets/locales/zh_CN.json');

const baseURL = process.env.UI_REVIEW_URL || 'http://127.0.0.1:5174/';
const world = 'C:\\Fixture\\example.mcworld';
const mod = 'C:\\Fixture\\example.mcmod';

function dialog(page, name) {
  return page.getByRole('dialog', { name, exact: true });
}
function confirm(modal) {
  return modal.getByRole('button', { name: t.common.confirm, exact: true }).click();
}
async function openFile(page, file) {
  await page.evaluate(path => {
    (window.__audit.openedFiles ||= []).push([path]);
    window._wails.dispatchWailsEvent({ name: 'content-files.open' });
  }, file);
}
async function chooseTarget(page, modal, name) {
  await modal.getByRole('button', { name: new RegExp(t.file_open.target) }).click();
  await page.getByRole('option', { name: new RegExp(name) }).click();
}
async function assertImport(page, name, args) {
  await page.waitForFunction(method => window.__audit.calls.some(call => call.name === method), name);
  const calls = await page.evaluate(method => window.__audit.calls.filter(call => call.name === method), name);
  assert.deepEqual(calls, [{ name, args }]);
}

(async () => {
  const browser = await chromium.launch({ channel: process.env.UI_REVIEW_BROWSER || 'msedge', headless: true });
  async function check(scenario, route, test) {
    const page = await browser.newPage({ viewport: { width: 1200, height: 720 } });
    const errors = [];
    page.on('pageerror', error => errors.push(error.message));
    page.setDefaultTimeout(8000);
    try {
      await page.goto(baseURL + '?scenario=' + scenario + '#' + route);
      await test(page);
      assert.deepEqual(errors, []);
    } finally {
      await page.close();
    }
  }
  try {
    await check('uwp-content-import', '/about', async page => {
      await page.waitForFunction(() => window.__audit.calls?.some(call => call.name === 'TakeFiles'));
      await page.evaluate(() => { window.__audit.uwpMetas[1].enableIsolation = true; });
      await openFile(page, world);
      const modal = dialog(page, t.common.import_resources);
      await modal.getByRole('button', { name: /UWP release instance/ }).waitFor();
      await chooseTarget(page, modal, 'UWP beta instance');
      await modal.getByText(t.file_open.isolated, { exact: true }).waitFor();
      await confirm(modal);
      await assertImport(page, 'ImportResource', ['UWP beta instance', '', world, false]);
      assert.equal(await page.evaluate(() => localStorage.getItem('ll.currentVersionName')), 'UWP release instance');
    });

    await check('content-import', '/about', async page => {
      await page.waitForFunction(() => window.__audit.calls?.some(call => call.name === 'TakeFiles'));
      await page.evaluate(() => {
        const state = window.__audit;
        const original = state.call;
        const alternate = { name: 'Isolated GDK instance', enableIsolation: true, gameVersion: '1.21.0' };
        const usersRoot = 'C:\\Fixture\\alternate\\users';
        state.call = async (name, ...args) => {
          if (name === 'ListVersionMetas') return [...await original(name, ...args), alternate];
          if (name === 'GetVersionMeta' && args[0] === alternate.name) return alternate;
          if (name === 'GetContentRoots' && args[0] === alternate.name) return { usersRoot, packageType: 'gdk' };
          if (name === 'ListDir' && args[0] === usersRoot) return [{ name: 'alternate-player', isDir: true }];
          return original(name, ...args);
        };
      });
      await openFile(page, world);
      const modal = dialog(page, t.common.import_resources);
      await chooseTarget(page, modal, 'Isolated GDK instance');
      await confirm(modal);
      const players = dialog(page, t.contentpage.select_player_title);
      await players.getByRole('button', { name: 'alternate-player', exact: true }).click();
      assert.equal(await players.getByRole('button', { name: 'Preview player', exact: true }).count(), 0);
      await assertImport(page, 'ImportResource', ['Isolated GDK instance', 'alternate-player', world, false]);
    });

    await check('mods-import', '/about', async page => {
      await page.waitForFunction(() => window.__audit.calls?.some(call => call.name === 'TakeFiles'));
      await page.evaluate(() => {
        const state = window.__audit;
        const original = state.call;
        state.call = (name, ...args) => name === 'ListVersionMetas'
          ? Promise.resolve([{ name: 'UI test instance' }, { name: 'Other Mod Instance' }])
          : original(name, ...args);
      });
      await openFile(page, mod);
      const modal = dialog(page, t.common.import_resources);
      await modal.getByRole('button', { name: /UI test instance/ }).waitFor();
      await chooseTarget(page, modal, 'Other Mod Instance');
      await confirm(modal);
      await assertImport(page, 'ImportResource', ['Other Mod Instance', '', mod, false]);
      assert.ok(page.url().endsWith('#/mods'), 'a mod-only batch opens the mods page');
    });

    await check('content-import', '/settings', async page => {
      const input = page.getByRole('textbox', { name: t.settings.body.paths.base_root, exact: true });
      await page.waitForFunction(() => [...document.querySelectorAll('input')].some(e => e.value === 'C:\\Fixture'));
      await input.fill('C:\\Unsaved');
      await openFile(page, world);
      assert.equal(await dialog(page, t.common.import_resources).count(), 0);
      await page.evaluate(() => {
        window.dispatchEvent(new CustomEvent('ll-try-nav', { detail: { path: '/about' } }));
      });
      const unsaved = dialog(page, t.settings.unsaved.title);
      await unsaved.getByRole('button', { name: t.audit.usability.continue_editing, exact: true }).click();
      assert.equal(await input.inputValue(), 'C:\\Unsaved');
      await page.evaluate(() => {
        window.dispatchEvent(new CustomEvent('ll-try-nav', { detail: { path: '/about' } }));
      });
      await unsaved.getByRole('button', { name: t.audit.usability.discard_leave, exact: true }).click();
      await dialog(page, t.common.import_resources).waitFor();
    });
    console.log('PASS external file import target, UWP world, and settings guard');
  } finally {
    await browser.close();
  }
})().catch(error => {
  console.error(error);
  process.exitCode = 1;
});
