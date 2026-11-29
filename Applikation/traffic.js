// Datenverkehr Seite - JavaScript

function escapeHtml(value) {
    return String(value ?? '')
        .replaceAll('&', '&amp;')
        .replaceAll('<', '&lt;')
        .replaceAll('>', '&gt;')
        .replaceAll('"', '&quot;')
        .replaceAll("'", '&#039;');
}

async function loadTrafficData() {
    let router = null;
    let connections = [];
    let routerError = null;
    let connectionError = null;

    try {
        router = await NetheraApi.getPrimaryRouter();
    } catch (error) {
        routerError = error;
    }

    try {
        const data = router ? await NetheraApi.getConnections(router) : [];
        connections = Array.isArray(data) ? data : [];
    } catch (error) {
        connectionError = error;
    }

    const notice = document.getElementById('trafficNotice');
    if (notice) {
        const authExpired = [routerError, connectionError].some(error => /\b(401|403)\b/.test(String(error?.message)));
        notice.hidden = !routerError && !connectionError;
        notice.textContent = authExpired
            ? 'Deine Anmeldung ist abgelaufen. Bitte melde dich erneut an.'
            : 'Ein Teil der Verkehrsdaten ist gerade nicht erreichbar. Bitte versuche es erneut.';
    }
    updateStatsDisplay(router, connections, !routerError && router?.dataMode !== 'unavailable', !connectionError && !!router && router.dataMode !== 'unavailable');
    const emptyMessage = connectionError ? 'Keine Verbindungsdaten verfügbar.' : 'Noch keine Verbindungen vorhanden.';
    updateTrafficTable(connections, emptyMessage);
    updateTrafficChart(connections, emptyMessage);
}

function formatMbit(value) {
    if (value == null || value === '') return '-- Mb/s';
    const number = Number(value);
    if (!Number.isFinite(number)) return '-- Mb/s';
    return `${number.toFixed(number >= 100 ? 0 : 1)} Mb/s`;
}

function sortByTimestamp(items = []) {
    return [...items].sort((a, b) => NetheraTime.parse(a.timestamp) - NetheraTime.parse(b.timestamp));
}

function updateStatsDisplay(router, connections = [], routerAvailable = true, connectionsAvailable = true) {
    const speedStats = sortByTimestamp(Array.isArray(router?.speedStats) ? router.speedStats : []);
    const latestSpeed = speedStats.length > 0 ? speedStats[speedStats.length - 1] : null;
    const connectionDownload = connections.reduce((sum, c) => sum + Number(c.download || 0), 0);
    const connectionUpload = connections.reduce((sum, c) => sum + Number(c.upload || 0), 0);

    document.getElementById('statDownload').textContent = latestSpeed && routerAvailable
        ? formatMbit(latestSpeed.downloadSpeed)
        : connectionsAvailable && connections.length ? formatMbit(connectionDownload) : '—';
    document.getElementById('statUpload').textContent = latestSpeed && routerAvailable
        ? formatMbit(latestSpeed.uploadSpeed)
        : connectionsAvailable && connections.length ? formatMbit(connectionUpload) : '—';
    document.getElementById('statConnections').textContent = connectionsAvailable ? String(connections.length) : '—';
    // Rates cannot be converted to a daily volume without a cumulative counter.
    document.getElementById('statVolume').textContent = '—';
}

function normalizeConnection(connection) {
    return {
        client: connection.client ?? connection.hostname ?? '-',
        ip: connection.ip ?? connection.ipAddress ?? '-',
        protocol: connection.protocol ?? connection.connectionType ?? '-',
        download: Number(connection.download ?? connection.downloadSpeed ?? 0),
        upload: Number(connection.upload ?? connection.uploadSpeed ?? 0)
    };
}

function updateTrafficTable(connections = [], emptyMessage = 'Noch keine Verbindungen vorhanden.') {
    const tableBody = document.getElementById('traffic-table-body');
    if (!tableBody) return;

    const rows = connections.map(normalizeConnection)
        .sort((a, b) => (b.download + b.upload) - (a.download + a.upload));

    if (rows.length === 0) {
        tableBody.innerHTML = `<tr role="row"><td role="cell" colspan="5">${escapeHtml(emptyMessage)}</td></tr>`;
        return;
    }

    tableBody.innerHTML = rows.map(connection => `
        <tr role="row">
            <td role="cell" data-label="Client"><strong>${escapeHtml(connection.client)}</strong></td>
            <td role="cell" data-label="IP-Adresse">${escapeHtml(connection.ip)}</td>
            <td role="cell" data-label="Protokoll"><span class="protocol-pill">${escapeHtml(connection.protocol)}</span></td>
            <td role="cell" data-label="Download">${formatMbit(connection.download)}</td>
            <td role="cell" data-label="Upload">${formatMbit(connection.upload)}</td>
        </tr>
    `).join('');
}

function updateTrafficChart(connections = [], emptyMessage = 'Noch keine Verbindungen vorhanden.') {
    const chart = document.getElementById('connectionBars');
    if (!chart) return;

    const rows = connections.map(normalizeConnection);

    if (rows.length === 0) {
        chart.innerHTML = `<div class="connection-empty">${escapeHtml(emptyMessage)}</div>`;
        return;
    }

    const max = Math.max(1, ...rows.map(c => Math.max(c.download, c.upload)));

    chart.innerHTML = rows.map(connection => {
        const downloadWidth = Math.max(4, (connection.download / max) * 100);
        const uploadWidth = Math.max(4, (connection.upload / max) * 100);

        return `
            <div class="connection-bar-row">
                <div class="connection-bar-label">
                    <strong>${escapeHtml(connection.client)}</strong>
                    <span>${escapeHtml(connection.protocol)}</span>
                </div>
                <div class="connection-bars">
                    <div class="bar-line"><span class="bar download-bar" style="width:${downloadWidth}%"></span><em>${formatMbit(connection.download)}</em></div>
                    <div class="bar-line"><span class="bar upload-bar" style="width:${uploadWidth}%"></span><em>${formatMbit(connection.upload)}</em></div>
                </div>
            </div>
        `;
    }).join('');
}

function setupEvents() {
    const btn = document.getElementById('refreshButton');
    if (btn) {
        btn.addEventListener('click', loadTrafficData);
    }
}

setupEvents();
loadTrafficData();
NetheraApi.watchSource(loadTrafficData);
