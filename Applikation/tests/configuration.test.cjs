const { test } = require('node:test');
const assert = require('node:assert/strict');
global.window = {};
const { configErrors, isRouterAddress, normalizeConfig } = require('../configuration.js');
const valid = { routerName: 'Heimrouter', mode: 'GATEWAY', lanIp: '192.168.1.1', gatewayIp: '10.0.0.1' };

test('accepts router IPv4 addresses and rejects malformed, multicast and loopback addresses', () => {
  for (const ip of ['192.168.1.1', '10.0.0.1', '172.16.0.254']) assert.equal(isRouterAddress(ip), true, ip);
  for (const ip of ['', '1.2.3', '1.2.3.256', '01.2.3.4', 'localhost', '127.0.0.1', '0.0.0.0', '224.0.0.1', '192.168.1.1/24', '::1']) assert.equal(isRouterAddress(ip), false, ip);
});

test('reports each invalid field instead of sending incomplete configuration', () => {
  assert.deepEqual(configErrors(valid), {});
  assert.deepEqual(Object.keys(configErrors({ routerName: '', mode: 'unknown', lanIp: 'abc', gatewayIp: '' })), ['routerName', 'securityMode', 'lanIp']);
  assert.ok(configErrors({ ...valid, routerName: 'a'.repeat(101) }).routerName);
});

test('normalizes backend fields without inventing defaults for missing IP addresses', () => {
  const result = normalizeConfig({ id: 5, router_name: 'Router', lan_ip: '10.0.0.1', dns_blocking: false, guest_network: true });
  assert.equal(result.id, 5);
  assert.equal(result.routerName, 'Router');
  assert.equal(result.lanIp, '10.0.0.1');
  assert.equal(result.gatewayIp, '');
  assert.equal(result.dnsBlocking, false);
  assert.equal(result.guestNetwork, true);
});

const { changesFrom } = require('../configuration.js');
test('sends only changed values and new write-only credentials', () => {
 const before = { ...valid, updates: false, guestNetwork: false, profiling: false, wifi: [{ section: 'main', ssid: 'Home' }] };
 assert.deepEqual(changesFrom(before, { ...before, wifi: [{ section: 'main', ssid: 'Home', password: '' }] }), {});
 assert.deepEqual(changesFrom(before, { ...before, routerName: 'New', wifi: [{ section: 'main', ssid: 'Home', password: 'new-password' }] }), { routerName: 'New', wifi: [{ section: 'main', password: 'new-password' }] });
 assert.deepEqual(configErrors({ ...valid, gatewayIp: '' }), {});
});

test('pending router confirmation updates dirty form controls without an undefined report', () => {
 const vm = require('node:vm');
 const fs = require('node:fs');
 const controls = new Map();
 const context = vm.createContext({ window: {}, document: {
  addEventListener() {},
  getElementById(id) {
   if (!controls.has(id)) controls.set(id, { value: id === 'securityMode' ? 'GATEWAY' : '', checked: false });
   return controls.get(id);
  }
 } });
 vm.runInContext(fs.readFileSync(require.resolve('../configuration.js'), 'utf8'), context);
 vm.runInContext(`
  hasUnsavedChanges = () => true;
  currentStatus = { writable: true, waiting: false, report: {
   state: 'pendingConfirmation', pendingUntil: Math.floor(Date.now() / 1000) + 120,
   capabilities: { lanIp: true, gatewayIp: true }
  } };
  updateChangeState();
 `, context);
 assert.equal(controls.get('saveConfig').disabled, true);
 assert.equal(controls.get('discardChanges').disabled, false);
 vm.runInContext("currentStatus.report.state = 'applied'; updateChangeState();", context);
 assert.equal(controls.get('saveConfig').disabled, false);
 vm.runInContext('currentStatus.waiting = true; updateChangeState();', context);
 assert.equal(controls.get('saveConfig').disabled, true);
});
