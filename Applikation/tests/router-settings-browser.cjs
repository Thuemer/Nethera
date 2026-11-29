// Intercepted local fixtures only: no requests reach the real router or cloud.
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const { chromium } = require('playwright');
const root = process.env.NETHERA_TEST_ROOT || path.resolve(__dirname, '..');
(async () => {
 const browser = await chromium.launch({ channel: process.env.NETHERA_BROWSER || 'chrome', headless: true });
 try {
  const context = await browser.newContext(); const page = await context.newPage(); const errors = [], writes = [];
  page.on('pageerror', e => errors.push(e.message));
  let mode = 'live', fail = false;
  let status = { available: true, fresh: true, writable: true, waiting: false, adblock: { desired: true, confirmed: true }, report: {
   v: 1, ts: Math.floor(Date.now() / 1000), version: 0, state: 'ready', revision: 'a'.repeat(64),
   values: { model: 'Cudy WR3000S', kernel: '6.12.94', wanUp: true, wanIp: '10.0.0.2', dhcpEnabled: true, routerName: 'OpenWrt', mode: 'GATEWAY', updates: false, lanIp: '192.168.1.1', netmask: '255.255.255.0', gatewayIp: '10.0.0.1', gatewayOverride: '', guestNetwork: false, guestSsid: '', profiling: false, uplinkSsid: '', uplinkRadio: '', wifi: [{ section: 'main', ssid: 'Home', radio: 'radio0', encryption: 'psk2', hidden: false }] },
   capabilities: { routerName: true, lanIp: true, gatewayIp: true, updates: true, wifi: true, guestNetwork: true, profiling: true, repeater: true, bridge: true, radios: ['radio0'] }, maintenance: { state: '' }
  } };
  await context.route('**/*', async route => {
   const req = route.request(), url = new URL(req.url()); if (url.hostname !== 'nethera.test') return route.abort();
   if (url.pathname.startsWith('/api/')) {
    if (url.pathname === '/api/routers/list') return route.fulfill({ json: [{ id: 1, dataMode: mode, connection: mode === 'demo' ? 'offline' : 'online', devices: [] }] });
    if (url.pathname === '/api/router-settings') {
     if (req.method() === 'POST') {
      if (fail) return route.fulfill({ status: 500, json: {} });
      const body = req.postDataJSON(); writes.push(body); status.requestId = `request-${writes.length}`; status.report.requestId = status.requestId;
      if (body.action === 'apply') {
       const oldWiFi = status.report.values.wifi; Object.assign(status.report.values, body.changes);
       if (body.changes.wifi) status.report.values.wifi = oldWiFi.map(w => ({...w, ...body.changes.wifi.find(c => c.section === w.section)})); status.report.state = 'pendingConfirmation'; status.report.revision = 'b'.repeat(64); status.report.pendingUntil = Math.floor(Date.now() / 1000) + 120;
      } else { status.report.state = body.action === 'confirm' ? 'applied' : 'rolledBack'; }
     }
     return route.fulfill({ json: status });
    }
    return route.fulfill({ status: 404, json: {} });
   }
   if (url.pathname === '/config.js') return route.fulfill({ contentType: 'text/javascript', body: "window.NETHERA_CONFIG={API_BASE_URL:'http://nethera.test',ROUTERS_PATH:'/api/routers/list'};" });
   const file = url.pathname.startsWith('/website/') ? path.join(root, '../Website', decodeURIComponent(url.pathname.slice('/website/'.length))) : path.join(root, decodeURIComponent(url.pathname));
   if (!fs.existsSync(file) || !fs.statSync(file).isFile()) return route.fulfill({ status: 404, body: '' });
   return route.fulfill({ body: fs.readFileSync(file), contentType: ({ '.html': 'text/html', '.js': 'text/javascript', '.css': 'text/css', '.png': 'image/png' })[path.extname(file)] || 'application/octet-stream' });
  });
  // Reproduce the live failure: source refresh during the asynchronous pre-write check.
  await page.addInitScript(() => document.addEventListener('DOMContentLoaded', () => {
    NetheraApi.watchSource = callback => { window.__sourceRefresh = callback; };
    const requireLive = NetheraApi.requireLive;
    NetheraApi.requireLive = async () => { window.__sourceRefresh?.(); await new Promise(resolve => setTimeout(resolve, 30)); return requireLive(); };
  }));
  await page.goto('http://nethera.test/configuration.html');
  await page.waitForFunction(() => document.getElementById('routerName').value === 'OpenWrt');
  assert.equal(await page.locator('#gatewayIp').inputValue(), '');
  assert.equal(await page.locator('#saveConfig').isEnabled(), false);
  assert.ok((await page.locator('#routerDetails').innerText()).includes('Cudy WR3000S'));
  async function checkLayout(name) {
   const clipped = await page.locator('button:visible, input:visible, select:visible').evaluateAll(elements => elements.filter(element => {
    const rect = element.getBoundingClientRect();
    return rect.left < -1 || rect.right > innerWidth + 1 || element.scrollWidth > element.clientWidth + 2;
   }).map(element => element.id || element.textContent));
   assert.deepEqual(clipped, [], name);
   if (process.env.NETHERA_SCREENSHOTS) {
    fs.mkdirSync(process.env.NETHERA_SCREENSHOTS, {recursive:true});
    await page.screenshot({path:path.join(process.env.NETHERA_SCREENSHOTS, `${name}.png`), fullPage:true});
   }
  }
  for (const width of [1440, 768, 390, 320]) {
   await page.setViewportSize({width, height:1000});
   await checkLayout(`settings-live-${width}`);
   assert.equal(await page.locator('#securityMode').evaluate(element => getComputedStyle(element).appearance), 'auto');
   assert.equal(await page.locator('#guestNetwork').evaluate(element => Math.round(element.getBoundingClientRect().width)), 20);
  }
  await page.setViewportSize({width:1440, height:1000});
  await page.locator('#useNetheraName').click(); assert.equal(await page.locator('#routerName').inputValue(), 'Nethera'); assert.equal(writes.length, 0); await page.locator('#discardChanges').click();
  await page.locator('#routerName').fill('Changed'); await page.locator('#discardChanges').click();
  assert.equal(await page.locator('#routerName').inputValue(), 'OpenWrt'); assert.equal(writes.length, 0);
  await page.locator('#guestNetwork').check(); await page.locator('#guestSsid').fill('Guests'); await page.locator('#guestPassword').fill('guest-testing-123');
  await page.locator('#saveConfig').click(); await page.locator('#confirmation').waitFor({ state: 'visible' });
  for (const width of [1440, 390, 320]) {
   await page.setViewportSize({width, height:1000});
   await checkLayout(`settings-confirmation-${width}`);
  }
  await page.setViewportSize({width:1440, height:1000});
  await page.evaluate(() => updateChangeState());
  assert.equal(await page.locator('#saveConfig').isDisabled(), true);
  assert.equal(await page.locator('#confirmConfig').isEnabled(), true);
  assert.match(await page.locator('#statusBox').getAttribute('text'), /Bitte Verbindung prüfen und bestätigen/);
  assert.deepEqual(writes[0].changes, { guestNetwork: true, guestSsid: 'Guests', guestPassword: 'guest-testing-123' });
  assert.equal(await page.locator('#guestPassword').inputValue(), ''); assert.equal(await page.locator('#configFields').evaluate(fieldset => fieldset.disabled), true);
  await page.locator('#confirmConfig').click(); await page.waitForFunction(() => document.getElementById('statusBox').getAttribute('text').includes('Erfolgreich gespeichert'));
  assert.equal(writes[1].action, 'confirm'); assert.deepEqual(writes[1].changes, {}); assert.equal(writes[1].baseRevision, 'b'.repeat(64));
  await page.locator('[data-hidden]').check(); await page.locator('#saveConfig').click();
  await page.locator('#confirmation').waitFor({state:'visible'});
  assert.deepEqual(writes[2].changes, {wifi:[{section:'main', hidden:true}]});
  await page.locator('#confirmConfig').click(); await page.waitForFunction(() => document.getElementById('statusBox').getAttribute('text').includes('Erfolgreich gespeichert'));
  delete status.report.values.wifi[0].hidden; await page.locator('#retryConfig').click();
  await page.waitForFunction(() => document.querySelector('[data-hidden]').disabled);
  await page.locator('#useNetheraName').click(); await page.locator('#saveConfig').click();
  await page.locator('#confirmation').waitFor({state:'visible'});
  assert.deepEqual(writes[4].changes, {routerName:'Nethera'});
  await page.locator('#confirmConfig').click(); await page.waitForFunction(() => document.getElementById('statusBox').getAttribute('text').includes('Erfolgreich gespeichert'));
  assert.equal(await page.locator('#routerName').inputValue(), 'Nethera');
  fail = true; await page.locator('#routerName').fill('New'); await page.locator('#saveConfig').click();
  await page.waitForFunction(() => document.getElementById('statusBox').getAttribute('text').includes('500'));
  assert.equal(await page.locator('#routerName').inputValue(), 'New'); assert.equal(await page.locator('#saveConfig').isEnabled(), true);
  status.fresh = false; status.writable = false; fail = false; await page.locator('#retryConfig').click();
  await page.waitForFunction(() => document.getElementById('configFields').disabled); assert.equal(await page.locator('#saveConfig').isEnabled(), false);
  for (const width of [390, 320]) { await page.setViewportSize({ width, height: 1000 }); assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)); }
  mode = 'demo'; await page.reload(); await page.waitForFunction(() => document.getElementById('configName').textContent.includes('Demo')); assert.equal(await page.locator('#configFields').evaluate(fieldset => fieldset.disabled), true);
  assert.deepEqual(errors, []); console.log('Router settings browser: drafts, scoped writes, confirmation, failures, offline/demo and mobile layout passed.');
 } finally { await browser.close(); }
})().catch(e => { console.error(e); process.exitCode = 1; });
