function escapeHtml(value) {
    return String(value ?? '').replace(/[&<>"']/g, char => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#039;' }[char]));
}

// Basis Card-Komponente
let primaryRouterPromise = null;

function formatDateTime(value) {
    if (!value) return '—';

    const date = NetheraTime.parse(value);
    if (Number.isNaN(date.getTime())) return '—';

    return date.toLocaleString('de-AT', { timeZone: 'Europe/Vienna',
        year: 'numeric',
        month: '2-digit',
        day: '2-digit',
        hour: '2-digit',
        minute: '2-digit'
    });
}

function formatTime(value) {
    if (!value) return '--:--';

    const date = NetheraTime.parse(value);
    if (Number.isNaN(date.getTime())) return '—';

    return date.toLocaleTimeString('de-AT', { timeZone: 'Europe/Vienna',
        hour: '2-digit',
        minute: '2-digit'
    });
}

const SPEED_WINDOW_MS = 60 * 60 * 1000;
const SPEED_GAP_MS = 3 * 60 * 1000;

function sortByTimestamp(items) {
    return [...(items || [])].sort((a, b) => NetheraTime.parse(a.timestamp) - NetheraTime.parse(b.timestamp));
}

function formatSpeed(value) {
    if (value == null || value === '') return '—';
    const number = Number(value);
    if (!Number.isFinite(number)) return '—';
    return `${number.toFixed(1)} Mb/s`;
}

async function getPrimaryRouter() {
    if (!primaryRouterPromise) {
        primaryRouterPromise = NetheraApi.getPrimaryRouter();
    }

    return primaryRouterPromise;
}

class DashboardCard extends HTMLElement {
    constructor() {
        super();
    }

    connectedCallback() {
        this.classList.add('card');
        this.setAttribute('data-section', this.getAttribute('section') || '');
        
        const title = this.getAttribute('title') || 'Card';
        const icon = this.getAttribute('icon') || '';
        
        let headerHTML = `
            <div class="card-header">
                <h2>${escapeHtml(title)}</h2>
                ${icon ? `<span class="icon">${escapeHtml(icon)}</span>` : ''}
            </div>
        `;
        
        let bodyHTML = this.innerHTML;
        this.innerHTML = headerHTML + bodyHTML;
    }
}

// Router Status Komponente
class RouterCard extends HTMLElement {
    constructor() {
        super();
        this.router = null;
    }

    connectedCallback() {
        this.classList.add('card');
        this.setAttribute('data-section', 'status');

        this.render();
        this.loadRouterData();
    }

    async loadRouterData() {
        try {
            this.router = await getPrimaryRouter();
        } catch (error) {
            this.router = null;
            
        }

        this.render();
    }

    render() {
        const devices = this.router && this.router.dataMode !== 'unavailable' ? NetheraApi.onlineDevices(this.router).length : '—';
        const status = typeof this.router?.isOnline !== 'boolean' ? 'Unbekannt' : this.router.isOnline ? 'Online' : 'Offline';
        const lastSeen = formatDateTime(this.router?.lastSeen);
        const firmware = this.router?.firmware || '—';

        const isOnline = this.router?.isOnline;

        this.innerHTML = `
            <div class="card-header">
                <h2>Router</h2>
            </div>

            <div class="card-content-stack">
                <div class="card-kpi-row">
                    <div class="card-kpi">
                        <span class="card-kpi-label">Status</span>
                        <span class="card-kpi-value"><span class="status-pill ${isOnline === false ? 'offline' : ''}"><span class="dot"></span>${status}</span></span>
                    </div>
                    <div class="card-kpi align-right">
                        <span class="card-kpi-label">Clients</span>
                        <span class="card-kpi-value">${devices}</span>
                    </div>
                </div>
                <div class="card-detail-row"><span class="card-detail-label">Zuletzt gesehen</span><span class="card-detail-value">${escapeHtml(lastSeen)}</span></div>
                <div class="card-detail-row"><span class="card-detail-label">Firmware</span><span class="card-detail-value">${escapeHtml(firmware)}</span></div>
            </div>
        `;
    }
}

// Features Komponente
class FeaturesCard extends HTMLElement {
    constructor() {
        super();
        this.router = null;
    }

    connectedCallback() {
        this.classList.add('card');
        this.setAttribute('data-section', 'features');

        this.render();
        this.loadRouterData();
    }

    async loadRouterData() {
        try {
            this.router = await getPrimaryRouter();
        } catch (error) {
            this.router = null;
        }
        // The router list carries no address; the LAN IP lives in the router's configuration.
        try {
            this.config = this.router ? await NetheraApi.getConfiguration(this.router) : null;
        } catch (error) {
            this.config = null;
        }

        this.render();
    }

    render() {
        const ipAddress = this.router?.ipAddress || this.config?.lanIp || this.config?.lan_ip || '—';
        const routerName = this.router?.name || '—';
        const model = this.router?.model || '—';

        this.innerHTML = `
            <div class="card-header">
                <h2>Allgemein</h2>
            </div>
            <ul class="feature-list content-list">
                <li><span class="feature-line"><span class="feature-name">Router-Name</span><span class="feature-value">${escapeHtml(routerName)}</span></span></li>
                <li><span class="feature-line"><span class="feature-name">Modell</span><span class="feature-value">${escapeHtml(model)}</span></span></li>
                <li><span class="feature-line"><span class="feature-name">IP-Adresse</span><span class="feature-value">${escapeHtml(ipAddress)}</span></span></li>
            </ul>
        `;
    }
}

// Speed Chart Komponente
class SpeedCard extends HTMLElement {
    constructor() {
        super();
        this.times = [];
        this.upload = [];
        this.download = [];
        this.labels = [];
        this.padding = {
            // Mehr Platz links, damit die Y-Achsen-Werte sauber links von der Achse stehen.
            left: 108,
            right: 32,
            top: 46,
            bottom: 44
        };
    }

    connectedCallback() {
        this.classList.add('card');
        this.setAttribute('data-section', 'speed');
        
        this.innerHTML = `
            <div class="card-header">
                <h2>Speed</h2>
            </div>
            <div class="speed-summary">
                <div class="card-kpi"><span class="card-kpi-label">Upload</span><span class="card-kpi-value" id="uploadValue">—</span></div>
                <div class="card-kpi align-right"><span class="card-kpi-label">Download</span><span class="card-kpi-value" id="downloadValue">—</span></div>
            </div>
            <div class="speed-card-body">
                <div class="legend" aria-label="Diagramm-Legende">
                    <span class="upload"><i></i>Upload</span>
                    <span class="download"><i></i>Download</span>
                </div>
                <canvas class="speedChart" width="620" height="260"></canvas>
                <div class="chart-tooltip" id="speedTooltip"></div>
            </div>
        `;

        this.loadSpeedData();
        this.setupChartHover();
        this.chartResizeObserver = new ResizeObserver(() => this.drawChart());
        this.chartResizeObserver.observe(this.querySelector('.speedChart'));
    }

    disconnectedCallback() {
        this.chartResizeObserver?.disconnect();
    }

    async loadSpeedData() {
        try {
            const router = await getPrimaryRouter();
            const sorted = sortByTimestamp(router?.speedStats)
                .map(entry => ({ ...entry, time: NetheraTime.parse(entry.timestamp).getTime() }))
                .filter(entry => Number.isFinite(entry.time));
            // The router reports every 30 s; a full day of points is unreadable on a card, so show the last hour.
            const end = sorted.at(-1)?.time;
            const recent = end == null ? [] : sorted.filter(entry => entry.time >= end - SPEED_WINDOW_MS);

            this.times = recent.map(entry => entry.time);
            this.upload = recent.map(entry => Number(entry.uploadSpeed) || 0);
            this.download = recent.map(entry => Number(entry.downloadSpeed) || 0);
            this.labels = recent.map(entry => formatTime(entry.timestamp));

            const latestSpeed = sorted.at(-1);
            const uploadValue = this.querySelector('#uploadValue');
            const downloadValue = this.querySelector('#downloadValue');
            if (uploadValue) uploadValue.textContent = formatSpeed(latestSpeed?.uploadSpeed);
            if (downloadValue) downloadValue.textContent = formatSpeed(latestSpeed?.downloadSpeed);
        } catch (error) {
            this.times = [];
            this.upload = [];
            this.download = [];
            this.labels = [];
        }

        requestAnimationFrame(() => this.drawChart());
    }

    // x position of sample i, by its time (gaps stay visible instead of being squeezed out)
    xAt(canvas, i) {
        const first = this.times[0];
        const span = this.times.at(-1) - first;
        const ratio = span > 0 ? (this.times[i] - first) / span : 0;
        return this.padding.left + ratio * (canvas.width - this.padding.left - this.padding.right);
    }

    yAt(canvas, value, maxY) {
        return canvas.height - this.padding.bottom - (value / maxY) * (canvas.height - this.padding.top - this.padding.bottom);
    }

    // Consecutive samples further apart than this belong to different stretches (router was offline)
    segments() {
        const result = [];
        this.times.forEach((time, i) => {
            if (!i || time - this.times[i - 1] > SPEED_GAP_MS) result.push([]);
            result.at(-1).push(i);
        });
        return result;
    }

    setupChartHover() {
        const canvas = this.querySelector('.speedChart');
        const tooltip = this.querySelector('#speedTooltip');
        if (!canvas || !tooltip) return;

        const updateTooltip = (event) => {
            if (!this.labels.length) return;
            const rect = canvas.getBoundingClientRect();
            const width = this._chartSize?.width || rect.width;
            const relX = Math.min(Math.max(event.clientX - rect.left, this.padding.left), width - this.padding.right);
            const size = { width, height: this._chartSize?.height || rect.height };
            let safeIndex = 0;
            this.times.forEach((_, i) => {
                if (Math.abs(this.xAt(size, i) - relX) < Math.abs(this.xAt(size, safeIndex) - relX)) safeIndex = i;
            });
            tooltip.textContent = `${this.labels[safeIndex]} · ↓ ${formatSpeed(this.download[safeIndex])} · ↑ ${formatSpeed(this.upload[safeIndex])}`;
            tooltip.style.left = `${event.clientX - rect.left}px`;
            tooltip.style.top = `${event.clientY - rect.top}px`;
            tooltip.classList.add('visible');
        };

        canvas.addEventListener('mousemove', updateTooltip);
        canvas.addEventListener('mouseleave', () => tooltip.classList.remove('visible'));
    }

    drawChart() {
        const canvas = this.querySelector('.speedChart');
        if (!canvas) return;

        const rect = canvas.getBoundingClientRect();
        const dpr = window.devicePixelRatio || 1;
        const width = Math.max(1, Math.round(rect.width || 620));
        const height = Math.max(1, Math.round(rect.height || 150));
        if (canvas.width !== Math.round(width * dpr) || canvas.height !== Math.round(height * dpr)) {
            canvas.width = Math.round(width * dpr);
            canvas.height = Math.round(height * dpr);
        }
        const ctx = canvas.getContext('2d');
        ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
        ctx.clearRect(0, 0, width, height);

        if (!this.times.length || !this.upload.length || !this.download.length) {
            ctx.fillStyle = 'rgba(229,235,231,.72)';
            ctx.font = '14px Avenir Next, Segoe UI, sans-serif';
            ctx.textAlign = 'center';
            ctx.fillText('Keine Messwerte verfügbar', width / 2, height / 2);
            return;
        }

        this._chartSize = { width, height };
        this.padding.left = width < 430 ? 64 : 78;
        this.padding.right = width < 430 ? 18 : 26;
        this.padding.top = 20;
        this.padding.bottom = 34;
        const maxY = Math.max(1, Math.max(...this.upload, ...this.download) * 1.1);

        this.drawAxes(ctx, this._chartSize, maxY);
        this.drawLine(ctx, this._chartSize, this.upload, getComputedStyle(document.documentElement).getPropertyValue('--chart-upload').trim(), maxY);
        this.drawLine(ctx, this._chartSize, this.download, getComputedStyle(document.documentElement).getPropertyValue('--chart-download').trim(), maxY);
    }

    drawAxes(ctx, canvas, maxY) {
        ctx.strokeStyle = "rgba(229,235,231,.28)";
        ctx.lineWidth = 1;

        // Y-Achse
        ctx.beginPath();
        ctx.moveTo(this.padding.left, this.padding.top);
        ctx.lineTo(this.padding.left, canvas.height - this.padding.bottom);
        ctx.stroke();

        // X-Achse
        ctx.beginPath();
        ctx.moveTo(this.padding.left, canvas.height - this.padding.bottom);
        ctx.lineTo(canvas.width - this.padding.right, canvas.height - this.padding.bottom);
        ctx.stroke();

        // Y Labels
        ctx.fillStyle = "rgba(229,235,231,.72)";
        ctx.font = "600 12px Avenir Next, Segoe UI, sans-serif";
        ctx.textAlign = "right";
        ctx.textBaseline = "middle";
        const steps = 4;

        for (let i = 0; i <= steps; i++) {
            const val = Math.round((maxY / steps) * i);
            const y =
                canvas.height -
                this.padding.bottom -
                (i / steps) *
                    (canvas.height - this.padding.top - this.padding.bottom);

            ctx.fillText(`${val}`, this.padding.left - 12, y);

            ctx.strokeStyle = "rgba(229,235,231,.07)";
            ctx.beginPath();
            ctx.moveTo(this.padding.left, y);
            ctx.lineTo(canvas.width - this.padding.right, y);
            ctx.stroke();
        }

        ctx.fillStyle = "rgba(229,235,231,.70)";
        ctx.textAlign = "center";
        ctx.textBaseline = "alphabetic";
        ctx.font = "600 12px Avenir Next, Segoe UI, sans-serif";
        const labelIndexes = new Set();
        if (this.labels.length === 1) {
            labelIndexes.add(0);
        } else {
            labelIndexes.add(0);
            labelIndexes.add(Math.round((this.labels.length - 1) / 2));
            labelIndexes.add(this.labels.length - 1);
        }
        this.labels.forEach((label, i) => {
            if (!labelIndexes.has(i)) return;
            ctx.textAlign = i === 0 && this.labels.length > 1 ? 'left' : i === this.labels.length - 1 && i > 0 ? 'right' : 'center';
            ctx.fillText(label, this.xAt(canvas, i), canvas.height - 10);
        });
    }

    drawLine(ctx, canvas, data, color, maxY) {
        const baseline = canvas.height - this.padding.bottom;
        ctx.strokeStyle = color;
        ctx.fillStyle = color;
        ctx.lineWidth = 2.5;
        ctx.lineCap = 'round';
        ctx.lineJoin = 'round';

        this.segments().forEach(segment => {
            const points = segment.map(i => [this.xAt(canvas, i), this.yAt(canvas, data[i], maxY)]);
            if (points.length === 1) {
                // A lone measurement between gaps: a dot is all there is to draw
                ctx.beginPath();
                ctx.arc(points[0][0], points[0][1], 3, 0, Math.PI * 2);
                ctx.fill();
                return;
            }

            const trace = () => {
                ctx.moveTo(points[0][0], points[0][1]);
                for (let i = 1; i < points.length; i++) {
                    // Smooth curve through the midpoints, so 30 s jitter does not look like a saw blade
                    const [px, py] = points[i - 1];
                    const [x, y] = points[i];
                    ctx.quadraticCurveTo(px, py, (px + x) / 2, (py + y) / 2);
                }
                ctx.lineTo(points.at(-1)[0], points.at(-1)[1]);
            };

            ctx.save();
            ctx.globalAlpha = 0.12;
            ctx.beginPath();
            trace();
            ctx.lineTo(points.at(-1)[0], baseline);
            ctx.lineTo(points[0][0], baseline);
            ctx.closePath();
            ctx.fill();
            ctx.restore();

            ctx.beginPath();
            trace();
            ctx.stroke();
        });

        const last = data.length - 1;
        ctx.beginPath();
        ctx.arc(this.xAt(canvas, last), this.yAt(canvas, data[last], maxY), 3.5, 0, Math.PI * 2);
        ctx.fill();
    }
}

// Activity Komponente
class ActivityCard extends HTMLElement {
    constructor() {
        super();
        this.logs = [];
    }

    connectedCallback() {
        this.classList.add('card');
        this.setAttribute('data-section', 'activity');

        this.render();
        this.loadActivityData();
    }

    async loadActivityData() {
        try {
            const router = await getPrimaryRouter();
            this.logs = sortByTimestamp(router?.activityLogs).reverse();
        } catch (error) {
            this.logs = [];
            
        }

        this.render();
    }

    getTypeClass(eventType) {
        if (eventType === 'CONNECTED') return 'ok';
        if (eventType === 'DISCONNECTED') return 'offline';
        if (eventType === 'BLOCKED_URL') return 'warn';
        return '';
    }

    getTypeLabel(eventType) {
        if (eventType === 'CONNECTED') return 'verbunden';
        if (eventType === 'DISCONNECTED') return 'Getrennt';
        if (eventType === 'BLOCKED_URL') return 'Blockiert';
        return 'Ereignis';
    }

    render() {
        const visibleLogs = this.logs.slice(0, 2);

        const logHtml = visibleLogs.length
            ? visibleLogs
                .map(log => `
                    <div class="activity ${this.getTypeClass(log.eventType)}">
                        <div class="activity-top">
                            <span class="activity-badge">${this.getTypeLabel(log.eventType)}</span>
                            <span class="activity-time">${formatDateTime(log.timestamp)}</span>
                        </div>
                        <div class="activity-text">
                            <span class="activity-message">${escapeHtml(log.details || 'Keine Details vorhanden')}</span>
                        </div>
                    </div>
                `)
                .join('')
            : '<div class="activity activity-empty">Keine Aktivitäten vorhanden</div>';

        this.innerHTML = `
            <div class="card-header">
                <h2>Aktivität</h2>
            </div>
            <div class="allAcitivities">
                ${logHtml}
            </div>
        `;
    }
}

// DNS Komponente
class DnsCard extends HTMLElement {
    constructor() {
        super();
        this.dnsStats = [];
    }

    connectedCallback() {
        this.classList.add('card');
        this.setAttribute('data-section', 'dns');

        this.render();
        this.loadDnsData();
    }

    async loadDnsData() {
        try {
            const router = await getPrimaryRouter();
            this.dnsStats = sortByTimestamp(router?.dnsStats || []);
        } catch (error) {
            this.dnsStats = [];
            
        }

        this.render();
    }

    render() {
        const totals = this.dnsStats.reduce(
            (acc, entry) => ({
                blocked: acc.blocked + (Number(entry.blockedQueries) || 0),
                trackers: acc.trackers + (Number(entry.trackersDetected) || 0),
                total: acc.total + (Number(entry.totalQueries) || 0)
            }),
            { blocked: 0, trackers: 0, total: 0 }
        );

        const latestEntry = this.dnsStats.at(-1) || null;
        const blocked = this.dnsStats.length ? totals.blocked : '—';
        const trackers = this.dnsStats.length ? totals.trackers : '—';
        const total = this.dnsStats.length ? totals.total : '—';
        const timestamp = formatDateTime(latestEntry?.timestamp);

        this.innerHTML = `
            <div class="card-header">
                <h2>DNS-Übersicht</h2>
            </div>
            <div class="dns_all">
                <div class="dns dns-list">
                    <div class="dns-row"><span class="dns-label">Blockierte Anfragen</span><strong class="dns-value">${blocked}</strong></div>
                    <div class="dns-row"><span class="dns-label">Tracker verhindert</span><strong class="dns-value">${trackers}</strong></div>
                    <div class="dns-row"><span class="dns-label">Anfragen gesamt</span><strong class="dns-value">${total}</strong></div>
                    <div class="dns-row"><span class="dns-label">Letztes Update</span><strong class="dns-value">${escapeHtml(timestamp)}</strong></div>
                </div>
            </div>
        `;
    }
}

// Clients Komponente
class ClientsCard extends HTMLElement {
    constructor() {
        super();
        this.devices = [];
    }

    connectedCallback() {
        this.classList.add('card');
        this.setAttribute('data-section', 'clients');

        this.render();
        this.loadClientData();
    }

    async loadClientData() {
        try {
            const router = await getPrimaryRouter();
            this.available = router?.dataMode !== 'unavailable';
            this.devices = NetheraApi.onlineDevices(router)
                .slice().sort((a, b) => NetheraTime.parse(b.lastSeen || 0) - NetheraTime.parse(a.lastSeen || 0));
        } catch (error) {
            this.available = false;
            this.devices = [];
        }

        this.render();
    }

    render() {
        const total = this.devices.length;
        const wifi = this.devices.filter(device => String(device.connectionType || '').toLowerCase() === 'wifi').length;
        const lan = this.devices.filter(device => String(device.connectionType || '').toLowerCase() === 'lan').length;
        const latest = this.devices.slice(0, 3);

        const deviceList = latest.length
            ? latest.map(device => `
                <div class="client-row">
                    <span class="client-name">${escapeHtml(device.hostname || 'Unbekannter Client')}</span>
                    <strong class="client-type">${escapeHtml(String(device.connectionType || '—').toUpperCase())}</strong>
                </div>
            `).join('')
            : '<div class="client-row"><span class="client-name">Keine Clients online</span><strong class="client-type">—</strong></div>';

        this.innerHTML = `
            <div class="card-header">
                <h2>Clients</h2>
            </div>
            <div class="card-content-stack">
                <div class="card-kpi-row">
                    <div class="card-kpi">
                        <span class="card-kpi-label">Online</span>
                        <span class="card-kpi-value">${this.available ? total : '—'}</span>
                    </div>
                    <div class="card-kpi align-right">
                        <span class="card-kpi-label">LAN / WLAN</span>
                        <span class="card-kpi-value">${lan} / ${wifi}</span>
                    </div>
                </div>
                <div class="client-list">${deviceList}</div>
            </div>
        `;
    }
}

// Bottom Navigation Komponente
class DashboardNav extends HTMLElement {
    constructor() {
        super();
    }

    connectedCallback() {
        this.setupListeners();
    }

    setupListeners() {
        const buttons = this.querySelectorAll('button');
        const dashboard = document.querySelector('dashboard-container');
        
        buttons.forEach(button => {
            button.addEventListener('click', () => {
                const filter = button.dataset.filter;
                dashboard?.toggleSection(filter, button);
            });
        });
    }

    toggleButton(filter) {
        const button = this.querySelector(`[data-filter="${filter}"]`);
        if (button) {
            button.classList.toggle('active');
        }
    }
}

// Layout Controls Komponente
class LayoutControls extends HTMLElement {
    constructor() {
        super();
    }

    connectedCallback() {
        this.setupListeners();
    }

    setupListeners() {
        const editBtn = this.querySelector('#editToggle');
        const resetBtn = this.querySelector('#resetLayout');
        const dashboard = document.querySelector('dashboard-container');
        
        editBtn?.addEventListener('click', () => {
            dashboard?.toggleEditMode();
        });
        
        resetBtn?.addEventListener('click', () => {
            dashboard?.resetLayout();
        });
    }

    updateEditMode(isActive) {
        const btn = this.querySelector('#editToggle');
        if (btn) {
            btn.classList.toggle('active', isActive);
            btn.setAttribute('aria-pressed', String(isActive));
            btn.querySelector('span').textContent = isActive ? 'Fertig' : 'Dashboard anpassen';
            btn.setAttribute('aria-expanded', String(isActive));
        }
    }
}

// Hauptcontainer für das Dashboard
class DashboardContainer extends HTMLElement {
    constructor() {
        super();
        this.cards = [];
        this.buttons = [];
        this.editMode = false;
    }

    connectedCallback() {
        this.classList.add('dashboard-wrapper');
        
        // Warte, bis alle Custom Elements geladen sind
        requestAnimationFrame(() => {
            this.initializeDashboard();
        });
        
        window.addEventListener('resize', () => this.fitCardsPool());
        window.addEventListener('load', () => this.fitCardsPool());
    }

    initializeDashboard() {
        const dashboard = this.querySelector('.dashboard') || this;
        this.cards = Array.from(dashboard.querySelectorAll('.card'));
        this.buttons = Array.from(document.querySelectorAll('dashboard-nav button'));
        
        this.setupCardDragAndDrop();
        this.loadMobileOrder();
        this.fitCardsPool();
        this.loadLayout();
    }

    toggleSection(filter, button) {
        this.cards.forEach(card => {
            if (card.dataset.section === filter) {
                card.classList.toggle('hidden');
            }
        });
        
        button?.classList.toggle('active');
        button?.setAttribute('aria-pressed', String(button.classList.contains('active')));
        setTimeout(() => this.fitCardsPool(), 50);
    }

    toggleEditMode() {
        this.editMode = !this.editMode;
        document.body.classList.toggle('edit-mode', this.editMode);
        
        const controls = document.querySelector('layout-controls');
        controls?.updateEditMode(this.editMode);
        if ((this.querySelector('.dashboard') || this).clientWidth < 900) {
            this.ensureMobileControls();
            this.showLayoutFeedback(this.editMode ? 'Dashboard-Karten mit den Tasten neu anordnen.' : 'Reihenfolge gespeichert.');
            return;
        }
        this.showLayoutFeedback(this.editMode ? 'Nur Dashboard-Karten verschieben.' : 'Layout gespeichert.');
        
        if (!this.editMode) {
            this.snapAllCards();
            this.saveLayout();
        }
    }

    fitCardsPool() {
        const dashboard = this.querySelector('.dashboard') || this;
        const visibleCards = this.cards.filter(c => !c.classList.contains('hidden'));
        const gap = 14;

        const vw = dashboard.clientWidth;
        dashboard.classList.toggle('flow-layout', vw < 900);
        if (vw < 900) {
            if (this.editMode) this.ensureMobileControls();
            dashboard.style.display = 'grid';
            dashboard.style.gridTemplateColumns = vw < 700 ? '1fr' : 'repeat(2, minmax(0, 1fr))';
            dashboard.style.gap = `${gap}px`;
            dashboard.style.height = 'auto';
            dashboard.style.minHeight = '0';
            this.cards.forEach(card => {
                card.style.position = 'static';
                card.style.width = '100%';
                card.style.height = 'auto';
                card.style.left = '';
                card.style.top = '';
                card.style.display = card.classList.contains('hidden') ? 'none' : '';
            });
            return;
        }

        dashboard.style.display = '';
        dashboard.style.gridTemplateColumns = '';
        dashboard.style.gap = '';
        dashboard.style.minHeight = '';
        this.cards.forEach(card => { card.style.display = ''; });
        if (this.editMode) return;

        const dashboardTop = dashboard.getBoundingClientRect().top;
        const vh = Math.max(360, window.innerHeight - dashboardTop - 12);

        const count = visibleCards.length;
        if (!count) return;

        const cols = count <= 2 ? count : count === 4 ? 2 : Math.min(3, count);

        const rows = Math.ceil(count / cols);

        const cardWidth = count === 1 ? Math.min(vw, 720) : (vw - gap * (cols - 1)) / cols;
        const cardHeight = Math.max(300, Math.min((vh - gap * (rows - 1)) / rows, 430));
        dashboard.style.height = `${rows * cardHeight + gap * (rows - 1)}px`;

        const totalGridWidth = cols * cardWidth + gap * (cols - 1);
        const startX = (vw - totalGridWidth) / 2;

        visibleCards.forEach((card, i) => {
            const row = Math.floor(i / cols);
            const col = i % cols;

            const isLastRow = row === rows - 1;
            const itemsInLastRow = count % cols === 0 ? cols : count % cols;

            let x = startX + col * (cardWidth + gap);

            if (isLastRow && itemsInLastRow < cols) {
                const rowWidth = itemsInLastRow * cardWidth + (itemsInLastRow - 1) * gap;
                const offset = (totalGridWidth - rowWidth) / 2;
                x = startX + offset + col * (cardWidth + gap);
            }

            card.style.position = 'absolute';
            card.style.width = `${cardWidth}px`;
            card.style.height = `${cardHeight}px`;
            card.style.left = `${x}px`;
            card.style.top = `${row * (cardHeight + gap)}px`;
        });
    }

    ensureMobileControls() {
        this.cards.forEach(card => {
            if (card.querySelector(':scope > .mobile-card-actions')) return;
            const actions = document.createElement('div');
            actions.className = 'mobile-card-actions';
            const title = card.querySelector('h2')?.textContent?.trim() || 'Box';
            for (const [label, direction] of [['Nach oben', -1], ['Nach unten', 1]]) {
                const button = document.createElement('button');
                button.type = 'button';
                button.textContent = label;
                button.setAttribute('aria-label', `${title} ${label.toLowerCase()}`);
                button.addEventListener('click', () => this.moveMobileCard(card, direction));
                actions.appendChild(button);
            }
            card.appendChild(actions);
        });
    }

    moveMobileCard(card, direction) {
        const ordered = [...this.cards].sort((a, b) => Number(a.style.order) - Number(b.style.order));
        const visible = ordered.filter(item => !item.classList.contains('hidden'));
        const index = visible.indexOf(card);
        const neighbor = visible[index + direction];
        if (!neighbor) return;
        const oldOrder = card.style.order;
        card.style.order = neighbor.style.order;
        neighbor.style.order = oldOrder;
        try { localStorage.setItem('dashboardMobileOrder', JSON.stringify(
            [...this.cards].sort((a, b) => Number(a.style.order) - Number(b.style.order)).map(item => item.dataset.section)
        )); } catch { /* Keep the in-memory order. */ }
    }

    loadMobileOrder() {
        let order = [];
        try { order = JSON.parse(localStorage.getItem('dashboardMobileOrder') || '[]'); } catch (_) { /* ignore invalid saved layout */ }
        this.cards.forEach((card, index) => {
            const savedIndex = Array.isArray(order) ? order.indexOf(card.dataset.section) : -1;
            card.style.order = String(savedIndex >= 0 ? savedIndex : index);
        });
    }

    setupCardDragAndDrop() {
        this.cards.forEach(card => {
            let offsetX, offsetY, dragging = false;
            // Drag
            card.addEventListener('mousedown', e => {
                if (!this.editMode) return;
                if (e.target.closest('button, a, input, select, textarea')) return;
                dragging = true;
                offsetX = e.clientX - card.offsetLeft;
                offsetY = e.clientY - card.offsetTop;
                card.style.zIndex = 1000;
                card.classList.add('is-moving');
                this.showLayoutFeedback('Box verschieben – Raster rastet automatisch ein.');
            });

            document.addEventListener('mousemove', e => {
                if (!dragging) return;
                const dashboard = this.querySelector('.dashboard') || this;
                const maxLeft = Math.max(0, dashboard.clientWidth - card.offsetWidth);
                const maxTop = Math.max(0, dashboard.clientHeight - card.offsetHeight);
                const nextLeft = Math.min(Math.max(0, e.clientX - offsetX), maxLeft);
                const nextTop = Math.min(Math.max(0, e.clientY - offsetY), maxTop);
                requestAnimationFrame(() => {
                    card.style.left = `${nextLeft}px`;
                    card.style.top = `${nextTop}px`;
                });
            });

            document.addEventListener('mouseup', () => {
                if (dragging) {
                    this.snapCard(card);
                    this.showLayoutFeedback('Position eingerastet.');
                }
                dragging = false;
                card.classList.remove('is-moving');
                card.style.zIndex = '';
            });
        });
    }

    snap(value) {
        const grid = 16;
        return Math.round(value / grid) * grid;
    }

    snapCard(card) {
        card.style.left = `${this.snap(card.offsetLeft)}px`;
        card.style.top = `${this.snap(card.offsetTop)}px`;
    }

    snapAllCards() {
        this.cards.forEach(card => this.snapCard(card));
    }

    showLayoutFeedback(message) {
        const hint = document.querySelector('#layoutHint');
        if (hint) hint.textContent = message;
        let toast = document.querySelector('.layout-toast');
        if (!toast) {
            toast = document.createElement('div');
            toast.className = 'layout-toast';
            document.body.appendChild(toast);
        }
        toast.textContent = message;
        toast.classList.add('show');
        clearTimeout(this._toastTimer);
        this._toastTimer = setTimeout(() => toast.classList.remove('show'), 1500);
    }

    saveLayout() {
        const layout = {};
        this.cards.forEach(card => {
            layout[card.dataset.section] = {
                left: card.style.left,
                top: card.style.top
            };
        });
        try { localStorage.setItem('dashboardLayout', JSON.stringify(layout)); } catch { /* Layout remains usable without browser storage. */ }
    }

    loadLayout() {
        if ((this.querySelector('.dashboard') || this).clientWidth < 900) return;
        let layout;
        try { layout = JSON.parse(localStorage.getItem('dashboardLayout') || 'null'); } catch { return; }
        if (!layout || typeof layout !== 'object' || Array.isArray(layout)) return;
        this.cards.forEach(card => {
            const l = layout[card.dataset.section];
            if (!l) return;

            card.style.left = l.left || card.style.left;
            card.style.top = l.top || card.style.top;
            card.style.position = 'absolute';
        });
    }

    resetLayout() {
        try { localStorage.removeItem('dashboardLayout'); localStorage.removeItem('dashboardMobileOrder'); } catch { /* Reset the visible layout even if storage is disabled. */ }

        this.editMode = false;
        document.body.classList.remove('edit-mode');

        const controls = document.querySelector('layout-controls');
        controls?.updateEditMode(false);

        this.cards.forEach((card, index) => {
            card.style.left = '';
            card.style.top = '';
            card.style.width = '';
            card.style.height = '';
            card.style.position = '';
            card.style.zIndex = '';
            card.style.order = String(index);
        });

        setTimeout(() => this.fitCardsPool(), 50);
    }
}

// Custom Elements registrieren
customElements.define('dashboard-card', DashboardCard);
customElements.define('router-card', RouterCard);
customElements.define('features-card', FeaturesCard);
customElements.define('speed-card', SpeedCard);
customElements.define('activity-card', ActivityCard);
customElements.define('dns-card', DnsCard);
customElements.define('clients-card', ClientsCard);
customElements.define('dashboard-nav', DashboardNav);
customElements.define('layout-controls', LayoutControls);
customElements.define('dashboard-container', DashboardContainer);
