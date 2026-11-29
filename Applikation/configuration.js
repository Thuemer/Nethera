const appConfig = window.NETHERA_CONFIG || {};
const API_BASE_URL = appConfig.API_BASE_URL || 'http://localhost:8080';
let savedConfig = null;
let currentStatus = null;
let saving = false;
let pollTimer;
let ownRequestId = null;
let loadedRouterId = null;
const fields = ['routerName', 'mode', 'updates', 'lanIp', 'gatewayIp', 'guestNetwork', 'guestSsid', 'profiling', 'uplinkSsid', 'uplinkRadio'];
const ids = { mode: 'securityMode' };
const el = id => document.getElementById(id);
function normalizeConfig(config) {
  return { id: config.id, routerName: config.routerName ?? config.router_name ?? '', mode: config.mode ?? '',
    updates: Boolean(config.updates), dnsBlocking: Boolean(config.dnsBlocking ?? config.dns_blocking),
    lanIp: config.lanIp ?? config.lan_ip ?? '', gatewayIp: config.gatewayOverride ?? config.gatewayIp ?? config.gateway_ip ?? '',
    guestNetwork: Boolean(config.guestNetwork ?? config.guest_network), profiling: Boolean(config.profiling ?? config.profimetric),
    guestSsid: config.guestSsid || '', uplinkSsid: config.uplinkSsid || '', uplinkRadio: config.uplinkRadio || '', wifi: config.wifi || [] };
}
function isRouterAddress(value) {
  const parts = value.split('.');
  return parts.length === 4 && parts.every(part => /^(0|[1-9]\d{0,2})$/.test(part) && Number(part) <= 255)
    && Number(parts[0]) > 0 && Number(parts[0]) < 224 && Number(parts[0]) !== 127;
}
function configErrors(config) {
  const errors = {};
  if (!/^[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$/.test(config.routerName)) errors.routerName = 'Bitte verwende 1 bis 63 Buchstaben, Ziffern oder Bindestriche.';
  if (!['GATEWAY', 'REPEATER', 'BRIDGE'].includes(config.mode)) errors.securityMode = 'Bitte wähle einen Betriebsmodus aus.';
  if (config.mode !== 'BRIDGE' && !isRouterAddress(config.lanIp)) errors.lanIp = 'Bitte gib eine gültige IPv4-Adresse ein.';
  if (config.gatewayIp && !isRouterAddress(config.gatewayIp)) errors.gatewayIp = 'Bitte gib eine gültige IPv4-Adresse ein oder lass das Feld leer.';
  return errors;
}
function readForm() {
  const result = {};
  for (const field of fields) { const input = el(ids[field] || field); result[field] = input.type === 'checkbox' ? input.checked : input.value.trim(); }
  result.dnsBlocking = el('dnsBlocking').checked;
  result.guestPassword = el('guestPassword').value;
  result.uplinkPassword = el('uplinkPassword').value;
  result.wifi = [...document.querySelectorAll('[data-wifi]')].map(group => ({ section: group.dataset.wifi,
    ssid: group.querySelector('[data-ssid]').value, password: group.querySelector('[data-password]').value,
    ...(group.querySelector('[data-hidden]')?.disabled === false ? {hidden: group.querySelector('[data-hidden]').checked} : {}) }));
  return result;
}
function changesFrom(before, after) {
  const changes = {};
  for (const field of fields) { if (after.mode === 'BRIDGE' && ['lanIp', 'gatewayIp'].includes(field)) continue; if (before[field] !== after[field]) changes[field] = after[field]; }
  for (const field of ['guestPassword', 'uplinkPassword']) if (after[field]) changes[field] = after[field];
  const wifi = after.wifi.map(w => {
    const previous = before.wifi.find(v => v.section === w.section);
    const change = { section: w.section };
    if (previous?.ssid !== w.ssid) change.ssid = w.ssid;
    if (w.password) change.password = w.password;
    if (typeof w.hidden === 'boolean' && previous?.hidden !== w.hidden) change.hidden = w.hidden;
    return change;
  }).filter(w => Object.keys(w).length > 1);
  if (wifi.length) changes.wifi = wifi;
  return changes;
}
function hasUnsavedChanges() { return savedConfig && (Object.keys(changesFrom(savedConfig, readForm())).length || savedConfig.dnsBlocking !== el('dnsBlocking').checked); }
function setStatus(text, tone = 'info') { el('statusBox').hidden = !text; el('statusBox').setAttribute('text', text); el('statusBox').setAttribute('state', tone); }
function updateChangeState() {
  const dirty = Boolean(hasUnsavedChanges());
  el('saveConfig').disabled = !dirty || saving || !currentStatus?.writable || currentStatus.waiting || currentStatus.report?.state === 'pendingConfirmation' && currentStatus.report.pendingUntil * 1000 > Date.now();
  el('discardChanges').disabled = !dirty || saving;
  el('changeState').textContent = saving ? 'Anfrage wird gesendet …' : dirty ? 'Ungespeicherte Änderungen' : 'Keine ungespeicherten Änderungen';
  el('guestFields').hidden = !el('guestNetwork').checked;
  el('uplinkFields').hidden = el('securityMode').value !== 'REPEATER';
  if (currentStatus?.report) for (const id of ['lanIp','gatewayIp']) el(id).disabled = !currentStatus.report.capabilities[id] || el('securityMode').value === 'BRIDGE';
}
function fillForm(values) {
  const config = normalizeConfig(values);
  for (const field of fields) { const input = el(ids[field] || field); if (input.type === 'checkbox') input.checked = config[field]; else input.value = config[field]; }
  el('dnsBlocking').checked = Boolean(currentStatus?.adblock?.desired);
  el('guestPassword').value = ''; el('uplinkPassword').value = '';
  el('wifiFields').replaceChildren();
  for (const wifi of config.wifi) {
    const group = document.createElement('div'); group.dataset.wifi = wifi.section;
    const title = document.createElement('p'); title.textContent = `Heim-WLAN · ${wifi.radio}${wifi.active === false ? " · inaktiv" : ""}`; group.append(title);
    for (const [labelText, type, attribute, value] of [['WLAN-Name', 'text', 'ssid', wifi.ssid], ['Neues WLAN-Passwort', 'password', 'password', '']]) {
      const label = document.createElement('label'); label.className = 'field'; label.append(document.createTextNode(labelText));
      const input = document.createElement('input'); input.type = type; input.dataset[attribute] = ''; input.value = value;
      input.autocomplete = type === 'password' ? 'new-password' : 'off'; if (type === 'password') input.placeholder = 'Leer lassen: beibehalten';
      label.append(input); group.append(label);
    }
    const hiddenLabel = document.createElement('label'); hiddenLabel.className = 'config-row';
    const hiddenText = document.createElement('span'); hiddenText.textContent = 'WLAN-Namen verstecken';
    const hiddenInput = document.createElement('input'); hiddenInput.type = 'checkbox'; hiddenInput.dataset.hidden = '';
    hiddenInput.checked = Boolean(wifi.hidden); hiddenInput.disabled = typeof wifi.hidden !== 'boolean';
    hiddenLabel.append(hiddenText, hiddenInput); group.append(hiddenLabel);
    const help = document.createElement('small'); help.className = 'muted'; help.textContent = hiddenInput.disabled ? 'Für diese Option muss der Router-Agent aktualisiert werden.' : 'Das WLAN bleibt aktiv. Neue Geräte müssen den Namen manuell eingeben. Verstecken bietet keinen zusätzlichen Zugriffsschutz.'; group.append(help);
    el('wifiFields').append(group);
  }
  savedConfig = readForm();
}
function renderRouterDetails(values) {
  const container = el('routerDetails');
  if (!container) return;
  container.replaceChildren();
  const v = values || {};
  const reported = value => value === undefined || value === null || value === '' ? 'Nicht gemeldet' : String(value);
  const items = [
    ['Modell', v.model], ['Firmware', v.firmware], ['Systemversion (Kernel)', v.kernel], ['Zeitzone', v.timezone],
    ['LAN-Adresse', v.lanIp], ['Subnetzmaske', v.netmask], ['Internetverbindung', typeof v.wanUp === 'boolean' ? v.wanUp ? 'Verbunden' : 'Nicht verbunden' : undefined],
    ['Internetadresse (WAN)', v.wanIp], ['Anschlussart', v.wanProtocol], ['Gateway', v.gatewayIp],
    ['Adressvergabe (DHCP)', typeof v.dhcpEnabled === 'boolean' ? v.dhcpEnabled ? 'Aktiv' : 'Ausgeschaltet' : undefined],
    ['DHCP-Leasedauer', v.dhcpLease], ['Gastnetz-Adresse', v.guestIp]
  ];
  for (const [label, value] of items) {
    const row = document.createElement('div'); const term = document.createElement('dt'); const detail = document.createElement('dd');
    term.textContent = label; detail.textContent = reported(value); row.append(term, detail); container.append(row);
  }
}
async function api(path = '', method = 'GET', body) {
  const account = window.parent?.NetheraAccount ?? window.NetheraAccount;
  const auth = (await account?.getAuthHeader?.()) ?? {};
  const response = await fetch(`${API_BASE_URL}/api/router-settings${path}`, { method, headers: { Accept: 'application/json', 'Content-Type': 'application/json', ...auth }, ...(body ? { body: JSON.stringify(body) } : {}) });
  if (!response.ok) throw new Error(response.status === 409 ? 'Routerstatus wurde geändert oder ist veraltet. Bitte neu laden.' : `Routeranfrage fehlgeschlagen (${response.status}).`);
  return response.json();
}
function renderStatus() {
  const report = currentStatus?.report;
  const pending = currentStatus?.fresh && report?.state === 'pendingConfirmation';
  el('configFields').disabled = saving || !currentStatus?.writable || currentStatus.waiting || pending;
  el('confirmation').hidden = !pending;
  el('confirmConfig').disabled = saving || currentStatus?.waiting;
  el('rollbackConfig').disabled = saving || currentStatus?.waiting;
  if (pending) el('confirmationText').textContent = report.error ? 'Die Änderung ist noch nicht bestätigt. Nimm sie zurück oder warte auf die automatische Rücknahme.' : `Bitte prüfe Internet und WLAN. Ohne Bestätigung werden die Änderungen automatisch zurückgenommen (bis ${new Date(report.pendingUntil * 1000).toLocaleTimeString('de-AT', {timeZone:'Europe/Vienna'})}).`;
  if (!currentStatus?.available) setStatus('Die Router-Anbindung für Einstellungen ist noch nicht installiert.', 'info');
  else if (!currentStatus.fresh) setStatus('Keine aktuellen Routerwerte. Bearbeiten ist bis zur nächsten Verbindung gesperrt.', 'info');
  else if (currentStatus.timedOut) setStatus('Der Router hat die Anfrage nicht rechtzeitig bestätigt. Aktuelle Werte neu laden und erneut versuchen.', 'error');
  else if (currentStatus.waiting) setStatus('Anfrage gesendet. Warte auf Rückmeldung vom Router …');
  else if (report.error || report.state === 'rejected' || report.state === 'error') setStatus(report.error || 'Der Router konnte die Einstellungen nicht übernehmen.', 'error');
  else if (pending) setStatus('Am Router übernommen. Bitte Verbindung prüfen und bestätigen.', 'info');
  else if (report.state === 'applied') setStatus('Erfolgreich gespeichert und am Router bestätigt.', 'success');
  else if (report.state === 'rolledBack') setStatus('Die vorherigen Einstellungen wurden wiederhergestellt.');
  else setStatus('Aktuelle Einstellungen vom Router geladen.', 'success');
  if (currentStatus?.adblock && !currentStatus.adblock.confirmed) el('changeState').textContent = 'Werbe- und Trackerschutz: Routerbestätigung ausstehend';
}
async function loadConfigs(force = false) {
  if (saving) return;
  try {
    const router = await NetheraApi.getPrimaryRouter();
    if (saving) return;
    if (router.dataMode !== 'live') {
      renderRouterDetails(null); currentStatus = null; savedConfig = null; el('configFields').disabled = true;
      document.querySelectorAll('#configFields input').forEach(input => { if (input.type === 'checkbox') input.checked = false; else input.value = ''; });
      el('confirmation').hidden = true; el('configName').textContent = router.dataMode === 'demo' ? 'Demo · keine Routeränderungen möglich' : 'Router nicht verfügbar';
      updateChangeState(); return setStatus('Echte Routereinstellungen sind nur mit einem verbundenen Router verfügbar.');
    }
    const next = await api();
    if (saving) return;
    loadedRouterId = router.id;
    const dirty = hasUnsavedChanges();
    const changed = currentStatus?.report?.revision !== next.report?.revision || currentStatus?.waiting && !next.waiting;
    currentStatus = next;
    const report = next.report;
    const ownAck = ownRequestId && report?.requestId === ownRequestId && !next.waiting;
    const successAck = ownAck && ['pendingConfirmation', 'applied', 'rolledBack'].includes(report.state);
    if (report && (force || !savedConfig || successAck || !dirty && changed)) {
      el('uplinkRadio').replaceChildren(...(report.capabilities.uplinkRadios || report.capabilities.radios || []).map(radio => { const option = document.createElement('option'); option.value = radio; option.textContent = radio; return option; }));
      fillForm(report.values);
    }
    if (ownAck) ownRequestId = null;
    renderRouterDetails(report?.values);
    el('configName').textContent = report?.values.routerName || 'Router nicht verfügbar';
    el('configFields').disabled = !next.writable || next.waiting || report?.state === 'pendingConfirmation';
    if (report) {
      const caps = report.capabilities;
      for (const [field, capability] of Object.entries({ routerName: 'routerName', lanIp: 'lanIp', gatewayIp: 'gatewayIp', guestNetwork: 'guestNetwork', updates: 'updates', profiling: 'profiling' })) {
        el(field).disabled = !caps[capability] && !(['updates','guestNetwork'].includes(field) && report.values[field]);
        el(field).title = caps[capability] ? '' : 'Auf diesem Router derzeit nicht verfügbar';
      }
      for (const option of el('securityMode').options) option.disabled = option.value === 'REPEATER' && !caps.repeater || option.value === 'BRIDGE' && !caps.bridge;
      el('firmwareStatus').textContent = `Firmware: ${report.values.firmware || 'nicht gemeldet'} · ${report.maintenance?.error || (report.maintenance?.state === 'running' ? 'Update läuft. Der Router startet möglicherweise neu.' : report.values.updates ? `Automatische Updates aktiv (${report.values.timezone || 'Routerzeit'}).` : 'Automatische Updates ausgeschaltet.')}`;
      el('actualGateway').textContent = `Aktuelles Gateway: ${report.values.gatewayIp || 'nicht gemeldet'}`;
      const m = report.values.metrics;
      el('extraMetrics').textContent = m ? `CPU-Last: ${m.load} · Frei: ${m.availableMb} MB · Laufzeit: ${Math.floor(m.uptimeSeconds / 60)} Minuten` : '';
    }
    el('retryConfig').hidden = false; el('retryConfig').textContent = 'Werte neu laden';
    updateChangeState(); renderStatus();
  } catch (error) {
    if (currentStatus) currentStatus.writable = false;
    el('configFields').disabled = true; el('retryConfig').hidden = false; updateChangeState(); setStatus(error.message, 'error');
  }
}
async function sendAction(action, changes = {}) {
  const baseRevision = currentStatus.report.revision;
  saving = true; updateChangeState();
  try {
    const router = await NetheraApi.requireLive();
    if (String(router.id) !== String(loadedRouterId)) throw new Error('Der ausgewählte Router hat sich geändert. Bitte neu laden.');
    currentStatus = await api('', 'POST', { action, baseRevision, changes });
    ownRequestId = currentStatus.requestId;
    if (action === 'apply') { el('guestPassword').value = ''; el('uplinkPassword').value = ''; document.querySelectorAll('[data-password]').forEach(input => { input.value = ''; }); }
    renderStatus(); }
  finally { saving = false; updateChangeState(); renderStatus(); }
}
async function saveConfig() {
  if (saving || !hasUnsavedChanges() || !currentStatus?.writable) return;
  const values = readForm(); const errors = configErrors(values);
  for (const id of ['routerName', 'securityMode', 'lanIp', 'gatewayIp']) { el(id).removeAttribute('aria-invalid'); el(`${id}Error`).textContent = ''; }
  for (const [id, text] of Object.entries(errors)) { el(id).setAttribute('aria-invalid', 'true'); el(`${id}Error`).textContent = text; }
  if (Object.keys(errors).length) { el('advancedSettings').open = true; el(Object.keys(errors)[0]).focus(); return setStatus('Bitte korrigiere die markierten Eingaben.', 'error'); }
  const changes = changesFrom(savedConfig, values);
  const baseline = savedConfig;
  saving = true; updateChangeState();
  try {
    const router = await NetheraApi.requireLive();
    if (String(router.id) !== String(loadedRouterId)) throw new Error('Der ausgewählte Router hat sich geändert. Bitte neu laden.');
    // Retain the draft through asynchronous source checks and polling.
    if (values.dnsBlocking !== baseline.dnsBlocking) { await api('/adblock', 'PUT', { enabled: values.dnsBlocking }); baseline.dnsBlocking = values.dnsBlocking; }
    if (Object.keys(changes).length) await sendAction('apply', changes);
  } finally { saving = false; updateChangeState(); renderStatus(); }

  await loadConfigs();
}
function discardChanges() { if (currentStatus?.report) { fillForm(currentStatus.report.values); updateChangeState(); } }
if (typeof module !== 'undefined') module.exports = { normalizeConfig, isRouterAddress, configErrors, changesFrom };
if (typeof document !== 'undefined') document.addEventListener('DOMContentLoaded', () => {
  const safe = action => () => action().catch(error => setStatus(error.message, 'error'));
  el('configForm').addEventListener('submit', event => { event.preventDefault(); safe(saveConfig)(); });
  el('retryConfig').addEventListener('click', safe(() => loadConfigs(true)));
  el('configFields').addEventListener('input', updateChangeState); el('configFields').addEventListener('change', updateChangeState);
  el('useNetheraName').addEventListener('click', () => { el('routerName').value = 'Nethera'; updateChangeState(); });
  el('discardChanges').addEventListener('click', discardChanges);
  el('confirmConfig').addEventListener('click', safe(() => sendAction('confirm').then(() => loadConfigs())));
  el('rollbackConfig').addEventListener('click', safe(() => sendAction('rollback').then(() => loadConfigs())));
  window.addEventListener('beforeunload', event => { if (hasUnsavedChanges()) { event.preventDefault(); event.returnValue = ''; } });
  NetheraApi.watchSource(() => { if (!saving) loadConfigs(); });
  loadConfigs(); pollTimer = setInterval(() => { if (!document.hidden && !saving) loadConfigs(); }, 5000);
  window.addEventListener('pagehide', () => clearInterval(pollTimer), { once: true });
});
