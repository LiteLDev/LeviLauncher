// Run against npm run dev:ui-review.
const { chromium } = require(process.env.PLAYWRIGHT_MODULE || 'playwright');
const assert = require('node:assert/strict');
const baseURL = process.env.UI_REVIEW_URL || 'http://127.0.0.1:5174/';
let browser;

// Window.ToggleMaximise in @wailsio/runtime: object 6 (Window), method 39.
const isToggle = body => body?.object === 6 && body?.method === 39;

async function open({ scenario = 'normal', layout = 'sidebar', os, hash = '', ready = '#wails-draggable', gamingServices = true } = {}) {
  const context = await browser.newContext({ viewport: { width: 1024, height: 640 } });
  const page = await context.newPage();
  let toggles = 0;
  await page.route('**/wails/runtime**', async route => {
    if (isToggle(route.request().postDataJSON())) toggles++;
    await route.fulfill({ status: 200, contentType: 'application/json', body: 'null' });
  });
  await page.addInitScript(({ layout, os, gamingServices }) => {
    localStorage.setItem('app.layoutMode', layout);
    // Each missing component opens a dialog over the bar.
    window.__auditOverrides = { IsGameInputInstalled: true, IsGamingServicesInstalled: gamingServices, IsVcRuntimeInstalled: true };
    window.drags = 0;
    window.chrome = { webview: { postMessage: message => { if (message === 'wails:drag') window.drags++; } } };
    if (os) window._wails = { environment: { OS: os } };
  }, { layout, os, gamingServices });
  await page.goto(`${baseURL}?scenario=${scenario}${hash}`, { waitUntil: 'domcontentloaded' });
  await page.locator(ready).first().waitFor({ timeout: 30000 });
  await page.locator('#main-content').waitFor({ state: 'attached', timeout: 30000 });
  // The loading screen covers the bar until the first page is ready.
  await page.locator('#root > [role=status][aria-busy=true]').waitFor({ state: 'detached', timeout: 30000 });
  // How often the window is toggled by what action does.
  const count = async action => {
    const before = toggles;
    await action();
    // Longer than a double-click, so the next action starts a new one.
    await page.waitForTimeout(600);
    return toggles - before;
  };
  return { context, page, count };
}

async function test(name, options, body) {
  const view = await open(options);
  try {
    await body(view);
    console.log(`PASS ${name}`);
  } finally {
    await view.context.close();
  }
}

(async () => {
  browser = await chromium.launch({ channel: process.env.UI_REVIEW_BROWSER || 'msedge', headless: true });

  await test('sidebar layout: the bar toggles once, its controls never', {}, async ({ page, count }) => {
    assert.equal(await count(() => page.mouse.dblclick(520, 28)), 1, 'empty part of the bar');
    assert.equal(await count(() => page.mouse.dblclick(28, 28)), 1, 'the logo');
    assert.equal(await count(() => page.mouse.click(520, 28)), 0, 'a single click');
    assert.equal(await count(() => page.mouse.dblclick(520, 28, { button: 'right' })), 0, 'the right button');
    assert.equal(await count(() => page.locator('#wails-draggable nav a').first().dblclick()), 0, 'a breadcrumb link');
    assert.equal(await count(() => page.mouse.dblclick(520, 300)), 0, 'the page below the bar');
    assert.equal(await count(() => page.mouse.dblclick(28, 600)), 0, 'the sidebar');
    assert.equal(await count(async () => {
      await page.mouse.click(520, 28);
      await page.waitForTimeout(700);
      await page.mouse.click(520, 28);
    }), 0, 'two slow clicks');
    assert.equal(await count(async () => {
      await page.mouse.click(520, 28);
      await page.mouse.click(620, 28);
    }), 0, 'two clicks apart from each other');
    assert.equal(await count(() => page.mouse.click(520, 28, { clickCount: 3 })), 1, 'a triple click');
    // Wails starts dragging the window when the pointer moves during a press.
    // The drag of the second press would swallow the double-click.
    assert.equal(await count(async () => {
      await page.mouse.click(520, 28);
      await page.mouse.down();
      await page.mouse.move(521, 29);
      await page.mouse.up();
    }), 1, 'the hand moves during the second press');
    assert.equal(await page.evaluate(() => window.drags), 0, 'no drag on a double-click');
    assert.equal(await count(async () => {
      await page.mouse.down();
      await page.mouse.move(560, 40);
      await page.mouse.up();
    }), 0, 'dragging the window');
    assert.equal(await page.evaluate(() => window.drags), 1, 'the window can still be dragged');
    // Two presses of the maximize button are two toggles, not three.
    const maximize = page.locator('.pointer-events-none > .pointer-events-auto button').nth(1);
    assert.equal(await count(() => maximize.dblclick()), 2, 'the maximize button');
  });

  await test('top bar layout', { layout: 'navbar' }, async ({ page, count }) => {
    const title = page.locator('#wails-draggable p', { hasText: 'LeviLauncher' });
    assert.equal(await count(() => title.dblclick()), 1, 'the app name');
    const button = page.locator('#wails-draggable button.wails-no-drag').nth(1);
    assert.equal(await count(() => button.dblclick()), 0, 'a navigation button');
  });

  await test('behind an open dialog', { gamingServices: false, ready: '[role=dialog]' }, async ({ page, count }) => {
    assert.equal(await count(() => page.mouse.dblclick(520, 10)), 1, 'the drag strip of the dialog');
    assert.equal(await count(() => page.locator('[role=dialog]').first().dblclick({ position: { x: 40, y: 30 } })), 0,
      'the dialog itself');
  });

  await test('first run', { scenario: 'root-error' }, async ({ page, count }) => {
    assert.equal(await count(() => page.mouse.dblclick(520, 28)), 1, 'the bar works like the maximize button');
  });

  // The maximize button is disabled in these states.
  await test('while the launcher updates', { hash: '#/updating' }, async ({ page, count }) => {
    assert.equal(await count(() => page.mouse.dblclick(520, 28)), 0, 'the bar');
  });
  await test('before the terms are accepted', { scenario: 'sponsor-terms', ready: '[role=dialog]' }, async ({ page, count }) => {
    assert.equal(await count(() => page.mouse.dblclick(520, 10)), 0, 'the drag strip of the dialog');
  });

  await test('macOS leaves it to Wails', { os: 'darwin' }, async ({ page, count }) => {
    assert.equal(await count(() => page.mouse.dblclick(520, 28)), 0, 'the bar');
  });
})().catch(error => { console.error(error); process.exitCode = 1; }).finally(async () => {
  if (browser) await browser.close();
});
