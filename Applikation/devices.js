const state = {
    dataMode: 'unavailable',
    devices: [],
    filteredDevices: [],
    updatedAt: null
};

function toDate(value) {
    if (!value) return null;
    const date = NetheraTime.parse(value);
    return Number.isNaN(date.getTime()) ? null : date;
}

function formatDateTime(value) {
    const date = toDate(value);
    if (!date) return '-';

    return date.toLocaleString('de-AT', { timeZone: 'Europe/Vienna',
        day: '2-digit',
        month: '2-digit',
        year: 'numeric',
        hour: '2-digit',
        minute: '2-digit'
    });
}

function normalizeConnectionType(type) {
    const value = String(type || '').trim().toLowerCase();
    if (value === 'wifi') return 'wifi';
    if (value === 'lan') return 'lan';
    return 'other';
}

function toConnectionLabel(type) {
    if (type === 'wifi') return 'WiFi';
    if (type === 'lan') return 'LAN';
    return 'Sonstige';
}

function escapeHtml(value) {
    return String(value ?? '')
        .replaceAll('&', '&amp;')
        .replaceAll('<', '&lt;')
        .replaceAll('>', '&gt;')
        .replaceAll('"', '&quot;')
        .replaceAll("'", '&#039;');
}

function bySort(sortBy, a, b) {
    if (sortBy === 'hostname') {
        return (a.hostname || '').localeCompare(b.hostname || '', 'de', { sensitivity: 'base' });
    }

    if (sortBy === 'ip') {
        return (a.ipAddress || '').localeCompare(b.ipAddress || '', 'de', { numeric: true, sensitivity: 'base' });
    }

    const aTime = toDate(a.lastSeen)?.getTime() || 0;
    const bTime = toDate(b.lastSeen)?.getTime() || 0;
    return bTime - aTime;
}

function setMessage(message, isError = false) {
    const el = document.getElementById('statusMessage');
    if (!el) return;
    el.hidden = !message;
    el.textContent = message;
    el.classList.toggle('error', isError);
}

function updateStats() {
    // Counts show who is connected right now, like the dashboard; the table lists every known device.
    const online = state.devices.filter(d => d.online);
    const total = online.length;
    const wifi = online.filter(d => d.connectionType === 'wifi').length;
    const lan = online.filter(d => d.connectionType === 'lan').length;

    const available = state.dataMode !== 'unavailable';
    document.getElementById('statTotal').textContent = available ? String(total) : '—';
    document.getElementById('statWifi').textContent = available ? String(wifi) : '—';
    document.getElementById('statLan').textContent = available ? String(lan) : '—';

    const latestSeen = state.devices
        .map(d => toDate(d.lastSeen))
        .filter(Boolean)
        .sort((a, b) => b.getTime() - a.getTime())[0];

    document.getElementById('statUpdated').textContent = latestSeen ? formatDateTime(latestSeen) : '-';
}

function renderTable() {
    const body = document.getElementById('deviceTableBody');
    body.innerHTML = '';

    if (!state.filteredDevices.length) {
        const row = document.createElement('tr');
        row.className = 'empty-row';
        row.innerHTML = `<td colspan="5">${state.dataMode === 'unavailable' ? 'Keine bestätigten Gerätedaten verfügbar.' : 'Keine Clients für die aktuelle Filterung gefunden.'}</td>`;
        body.appendChild(row);
        return;
    }

    state.filteredDevices.forEach((device, index) => {
        const row = document.createElement('tr');
        const detailsId = `client-details-${index}`;
        row.innerHTML = `
            <td class="client-name">${escapeHtml(device.hostname || 'Unbekanntes Gerät')}</td>
            <td class="client-address">${escapeHtml(device.ipAddress || '-')}</td>
            <td><span class="conn-badge ${device.connectionType}">${toConnectionLabel(device.connectionType)}</span></td>
            <td><span class="online-badge ${device.online ? 'online' : 'offline'}"><i aria-hidden="true"></i>${device.online ? 'Online' : 'Offline'}</span></td>
            <td><button class="client-details-toggle" type="button" aria-expanded="false" aria-controls="${detailsId}" aria-label="Details zu ${escapeHtml(device.hostname || 'Unbekanntes Gerät')} anzeigen">Details <svg viewBox="0 0 24 24" aria-hidden="true"><path d="m6 9 6 6 6-6"/></svg></button></td>
        `;
        const detailRow = document.createElement('tr');
        detailRow.className = 'client-detail-row';
        detailRow.id = detailsId;
        detailRow.hidden = true;
        detailRow.innerHTML = `<td colspan="5"><dl class="client-detail-grid">
            <div><dt>MAC-Adresse</dt><dd>${escapeHtml(device.macAddress || '-')}</dd></div>
            <div><dt>Zuletzt gesehen</dt><dd>${escapeHtml(formatDateTime(device.lastSeen))}</dd></div>
        </dl>
          <form class="device-name-editor" data-device-id="${escapeHtml(device.id)}">
            <label>Gerätename<input name="deviceName" maxlength="80" autocomplete="off" value="${escapeHtml(device.hostname || '')}" ${state.dataMode !== 'live' ? 'disabled' : ''}></label>
            <p class="device-default-name">Standardname wird beim Öffnen geladen.</p>
            <div class="device-management-actions">
              <button type="submit" class="small-btn" ${state.dataMode !== 'live' ? 'disabled' : ''}>Namen speichern</button>
              <button type="button" class="small-btn ghost" data-reset-name disabled>Auf Standard zurücksetzen</button>
              <button type="button" class="small-btn ghost" data-remove-device ${state.dataMode !== 'live' ? 'disabled' : ''}>Gerät entfernen</button>
            </div>
            <p class="device-management-status" role="status" aria-live="polite"></p>
          </form>
        </td>`;
        body.appendChild(row);
        body.appendChild(detailRow);
    });
}

function applyFilters() {
    const searchTerm = String(document.getElementById('searchInput').value || '').trim().toLowerCase();
    const connection = document.getElementById('connectionFilter').value;
    const sortBy = document.getElementById('sortBy').value;

    const filtered = state.devices.filter(device => {
        const matchesConnection = connection === 'all' || device.connectionType === connection;

        if (!matchesConnection) {
            return false;
        }

        if (!searchTerm) {
            return true;
        }

        const haystack = [device.hostname, device.ipAddress, device.macAddress]
            .filter(Boolean)
            .join(' ')
            .toLowerCase();

        return haystack.includes(searchTerm);
    });

    state.filteredDevices = filtered.sort((a, b) => bySort(sortBy, a, b));
    renderTable();

    setMessage(state.dataMode === 'unavailable' ? 'Gerätedaten sind derzeit nicht verfügbar.' : `${state.filteredDevices.length} von ${state.devices.length} Clients angezeigt.`);
}

async function loadDevices() {
    setMessage('Lade Clients ...');

    try {
        const router = await NetheraApi.getPrimaryRouter();
        state.dataMode = router.dataMode;
        const rawDevices = Array.isArray(router?.devices) ? router.devices : [];
        const online = new Set(NetheraApi.onlineDevices(router));

        state.devices = rawDevices.map(device => ({
            id: device.id,
            hostname: device.hostname,
            ipAddress: device.ipAddress,
            macAddress: device.macAddress,
            connectionType: normalizeConnectionType(device.connectionType),
            lastSeen: device.lastSeen,
            online: online.has(device)
        }));

        state.updatedAt = new Date();

        updateStats();
        applyFilters();

        setMessage(state.dataMode === 'live' ? 'Geräteübersicht aktualisiert.' : state.dataMode === 'demo' ? '' : 'Keine bestätigten Gerätedaten verfügbar.');
    } catch (error) {
        state.dataMode = 'unavailable';
        state.devices = [];
        state.filteredDevices = [];
        state.updatedAt = null;
        updateStats();
        renderTable();
        setMessage(/\b(401|403)\b/.test(String(error.message))
            ? 'Bitte melde dich erneut an, um deine Geräte zu sehen.'
            : 'Geräte konnten nicht geladen werden. Bitte versuche es erneut.', true);
    }
}

async function deviceManagementRequest(id, method, body, action = 'name') {
    const config=window.NETHERA_CONFIG || {};
    const response=await fetch(`${config.API_BASE_URL || 'http://localhost:8080'}/api/device-management/${encodeURIComponent(id)}/${action}`,{
      method,headers:{Accept:'application/json','Content-Type':'application/json',...await NetheraApi.getAuthHeader()},
      ...(body?{body:JSON.stringify(body)}:{})
    });
    if(!response.ok)throw new Error(response.status===404?'Die Gerätefunktion oder das Gerät ist auf dem Server nicht verfügbar. Backend und Migrationen prüfen.':response.status===401||response.status===403?'Bitte erneut anmelden, um Geräte zu ändern.':response.status===409?'Der Router ist nicht bereit oder das Gerät ist noch per LAN verbunden. Bitte aktuelle Verbindung prüfen.':'Geräteänderung konnte nicht gespeichert oder geladen werden.');
    return response.json();
}
async function loadDeviceName(detailRow) {
    const form=detailRow.querySelector('.device-name-editor');
    const generation=String(Number(form.dataset.nameGeneration || 0)+1);form.dataset.nameGeneration=generation;
    const name=await deviceManagementRequest(form.dataset.deviceId,'GET');
    if(!form.isConnected || form.dataset.nameGeneration!==generation)return;
    form.querySelector('.device-default-name').textContent=`Standardname: ${name.defaultName || 'Unbekanntes Gerät'}`;
    form.dataset.customName=String(Boolean(name.customName));
    form.querySelector('[data-reset-name]').disabled=!name.customName;
}
async function saveDeviceName(form,reset) {
    const status=form.querySelector('.device-management-status');
    if(form.dataset.saving==='true'||state.dataMode!=='live')return;
    const input=form.elements.deviceName;const value=input.value.trim();
    if(!reset&&(!value||[...value].length>80||/[\u0000-\u001f\u007f]/.test(value))){status.textContent='Bitte einen Namen mit 1 bis 80 Zeichen eingeben.';input.focus();return;}
    form.dataset.nameGeneration=String(Number(form.dataset.nameGeneration || 0)+1);
    form.dataset.saving='true';form.querySelectorAll('button').forEach(button=>button.disabled=true);status.textContent='Wird gespeichert …';
    try {
      await NetheraApi.requireLive();
      const name=await deviceManagementRequest(form.dataset.deviceId,reset?'DELETE':'PUT',reset?undefined:{name:value});
      const device=state.devices.find(device=>String(device.id)===form.dataset.deviceId);
      if(device)device.hostname=name.displayName;
      input.value=name.displayName || '';
      const detail=form.closest('tr');detail.previousElementSibling.querySelector('.client-name').textContent=name.displayName || 'Unbekanntes Gerät';
      const toggle=detail.previousElementSibling.querySelector('.client-details-toggle');toggle.setAttribute('aria-label',`Details zu ${name.displayName || 'Unbekanntes Gerät'} ${toggle.getAttribute('aria-expanded')==='true'?'schließen':'anzeigen'}`);
      status.textContent=reset?'Standardname wiederhergestellt.':'Gerätename erfolgreich gespeichert.';
      form.querySelector('.device-default-name').textContent=`Standardname: ${name.defaultName || 'Unbekanntes Gerät'}`;
      form.dataset.customName=String(Boolean(name.customName));
    } catch(error){status.textContent=error.message;}
    finally{delete form.dataset.saving;form.querySelector('button[type="submit"]').disabled=false;form.querySelector('[data-reset-name]').disabled=form.dataset.customName!=='true';form.querySelector('[data-remove-device]').disabled=false;}
}

async function removeDevice(form) {
    if(form.dataset.saving==='true'||state.dataMode!=='live')return;
    const device=state.devices.find(device=>String(device.id)===form.dataset.deviceId);
    const message='Für eine spätere Anmeldung mit erneuter Passworteingabe zuerst am Gerät „Dieses Netzwerk ignorieren“ wählen. Der Router kann das gespeicherte Passwort auf dem Gerät nicht löschen. Ohne diesen Schritt kann sich das Gerät automatisch sofort wieder verbinden.\n\nGerät aus dem Dashboard entfernen und seine WLAN-Verbindung am Router trennen? Seine eigenen Zeitregeln, Gruppenzuordnungen und Priorität werden entfernt. Mit gespeichertem WLAN-Passwort kann es sich wieder verbinden und erneut erscheinen. Bei LAN zuerst das Kabel trennen.';
    if(!window.confirm(message))return;
    const status=form.querySelector('.device-management-status');form.dataset.saving='true';form.querySelectorAll('button').forEach(button=>button.disabled=true);
    try {
      await NetheraApi.requireLive();
      const result=await deviceManagementRequest(form.dataset.deviceId,'POST',undefined,'remove');
      status.textContent='Entfernen angefragt. Warte auf die Bestätigung vom Router …';
      const config=window.NETHERA_CONFIG || {};const deadline=Date.now()+125000;
      while(Date.now()<deadline){
        await new Promise(resolve=>setTimeout(resolve,1500));
        const response=await fetch(`${config.API_BASE_URL || 'http://localhost:8080'}/api/router-settings`,{headers:{Accept:'application/json',...await NetheraApi.getAuthHeader()},cache:'no-store'});
        if(!response.ok)throw new Error('Routerbestätigung konnte nicht abgefragt werden.');
        const next=await response.json();
        if(next.fresh&&next.report?.requestId===result.requestId&&!next.waiting){
          if(next.report.state!=='deviceForgotten')throw new Error(next.report.error || 'Der Router konnte das Gerät nicht entfernen.');
          await loadDevices();setMessage('Gerät entfernt und WLAN-Verbindung getrennt. Bei automatischer Wiederverbindung erscheint es erneut. Für eine neue Passworteingabe am Gerät „Dieses Netzwerk ignorieren“ wählen.');return;
        }
      }
      throw new Error('Keine rechtzeitige Routerbestätigung. Der Geräteeintrag wurde nicht entfernt.');
    }catch(error){status.textContent=error.message;}
    finally{delete form.dataset.saving;if(form.isConnected){form.querySelector('button[type="submit"]').disabled=false;form.querySelector('[data-reset-name]').disabled=form.dataset.customName!=='true';form.querySelector('[data-remove-device]').disabled=false;}}
}

function setupEvents() {
    document.getElementById('deviceTableBody').addEventListener('click', event => {
        const button = event.target.closest('.client-details-toggle');
        if (!button) return;
        const detailRow = document.getElementById(button.getAttribute('aria-controls'));
        if (!detailRow) return;
        const open = button.getAttribute('aria-expanded') !== 'true';
        button.setAttribute('aria-expanded', String(open));
        button.setAttribute('aria-label', `${button.getAttribute('aria-label').replace(/ (anzeigen|schließen)$/, '')} ${open ? 'schließen' : 'anzeigen'}`);
        detailRow.hidden = !open;
        if (open && state.dataMode === 'live') loadDeviceName(detailRow).catch(error => {
          detailRow.querySelector('.device-management-status').textContent = error.message;
        });
    });
    document.getElementById('deviceTableBody').addEventListener('submit', event => {
      const form=event.target.closest('.device-name-editor'); if(!form)return;
      event.preventDefault(); saveDeviceName(form,false);
    });
    document.getElementById('deviceTableBody').addEventListener('click', event => {
      const reset=event.target.closest('[data-reset-name]');if(reset)saveDeviceName(reset.closest('form'),true);
      const remove=event.target.closest('[data-remove-device]');if(remove)removeDevice(remove.closest('form'));
    });
    document.getElementById('searchInput').addEventListener('input', applyFilters);
    document.getElementById('connectionFilter').addEventListener('change', applyFilters);
    document.getElementById('sortBy').addEventListener('change', applyFilters);
    document.getElementById('refreshButton').addEventListener('click', loadDevices);
}

document.addEventListener('DOMContentLoaded', () => {
    setupEvents();
    loadDevices();
    NetheraApi.watchSource(loadDevices);
});
