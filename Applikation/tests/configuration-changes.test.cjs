const { test } = require('node:test');
const assert = require('node:assert/strict');
global.window = {};
const { changesFrom } = require('../configuration.js');
const original = { routerName: 'Home', mode: 'GATEWAY', updates: false, lanIp: '192.168.1.1', gatewayIp: '', guestNetwork: false,
  guestSsid: '', profiling: false, uplinkSsid: '', uplinkRadio: '', wifi: [{ section: 'main', ssid: 'Home' }] };
test('hostname edit cannot overwrite independent network or update settings', () => {
  assert.deepEqual(changesFrom(original, { ...original, routerName: 'Nethera' }), { routerName: 'Nethera' });
});
test('empty password fields keep existing credentials and never send masked placeholders', () => {
  assert.deepEqual(changesFrom(original, { ...original, guestPassword: '', uplinkPassword: '', wifi: [{ ...original.wifi[0], password: '' }] }), {});
});
test('guest and uplink credentials remain separate from primary WLAN changes', () => {
  assert.deepEqual(changesFrom(original, { ...original, guestNetwork: true, guestSsid: 'Guests', guestPassword: 'guest-testing-123', uplinkPassword: '', wifi: [{ section: 'main', ssid: 'Home', password: '' }] }),
    { guestNetwork: true, guestSsid: 'Guests', guestPassword: 'guest-testing-123' });
});
