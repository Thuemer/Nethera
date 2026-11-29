-- Minimal seed data for Nethera
-- Hibernate creates the schema from JPA entities (drop-and-create).
-- Live data (devices, speed_stat, dns_stat, activity_log) is populated by RouterSyncScheduler.

-- Router — required so the scheduler has a valid entity to reference on first run
INSERT INTO router (name, model, firmware, is_online, last_seen) VALUES
    ('Nethera Router', 'Unbekannt', 'Unbekannt', FALSE, CURRENT_TIMESTAMP);

-- One settings row: the adblock switch (dns_blocking) needs it; off until the user turns it on
INSERT INTO config (router_id, router_name, mode, updates, dns_blocking, lan_ip, gateway_ip, guest_network, profiling) VALUES
    (1, 'Nethera Router', 'Router', TRUE, FALSE, '192.168.1.1', '192.168.1.1', FALSE, FALSE);

-- Blocklisten fuer einfache Presets
INSERT INTO blocklists (routerid, name, sourcetype, urlpattern) VALUES
    (1, 'Kinder Schutz', 'PRESET', 'adult|gambling|violence'),
    (1, 'Social Media Pause', 'PRESET', 'tiktok.com|instagram.com|snapchat.com'),
    (1, 'Lernen / Hausaufgaben', 'PRESET', 'youtube.com|twitch.tv|discord.com'),
    (1, 'Werbung & Tracker', 'DNS', 'ads.example.net|tracker.example.com');

-- Geraetegruppen und Presets (keine Geraete-FKs)
INSERT INTO device_group (router_id, name, description, blocklist_id, color) VALUES
    (1, 'Kinder', 'Handy, Tablet und Laptop mit Abendruhe und Jugendschutz', 1, '#2fb09a'),
    (1, 'Arbeit & Schule', 'Geraete mit Fokus-Regeln waehrend Lernzeiten', 3, '#4f8cff'),
    (1, 'Smart Home', 'Drucker, Lautsprecher und NAS ohne strenge Sperren', 4, '#f59e0b');

INSERT INTO security_preset (router_id, name, description, blocklist_id, time_limit_minutes, blocked_from, blocked_until, parental_mode, priority_mode) VALUES
    (1, 'Schultag', 'Lernen priorisieren, Social Media blockieren, nachts sperren', 3, 180, '21:00', '07:00', true, false),
    (1, 'Abendruhe', 'Alle Unterhaltungsseiten ueber Nacht blockieren', 2, 120, '20:30', '06:30', true, false),
    (1, 'Gaming erlaubt', 'Gaming-PC mit Prioritaet, aber ohne Nachtfreigabe', 2, 240, '23:00', '08:00', false, true),
    (1, 'Nur Schutzfilter', 'Keine Zeitgrenze, aber Werbung und Tracker reduzieren', 4, null, null, null, false, false);

-- Zeitplaene (Phase B). Werden erst mit nethera.time.source=schedules an den Router gesendet.
-- Gruppen-IDs: 1 = Kinder, 2 = Arbeit & Schule (Reihenfolge der device_group-Inserts oben)
INSERT INTO schedule (router_id, name) VALUES
    (1, 'Nachtruhe'),
    (1, 'Lernzeit');

INSERT INTO schedule_window (schedule_id, position, weekdays, from_time, until_time) VALUES
    (1, 0, 'SU,MO,TU,WE,TH', '21:00', '07:00'),
    (1, 1, 'FR,SA', '22:30', '08:00'),
    (2, 0, 'MO,TU,WE,TH,FR', '14:00', '16:00');

INSERT INTO schedule_budget (schedule_id, position, weekdays, minutes) VALUES
    (1, 0, 'MO,TU,WE,TH,FR', 120),
    (1, 1, 'SA,SU', 240);

INSERT INTO schedule_assignment (schedule_id, target_type, target_id, status) VALUES
    (1, 'GROUP', 1, 'active'),
    (2, 'GROUP', 2, 'paused');

-- User-/UI-Einstellungen
INSERT INTO user_setting (setting_key, setting_value) VALUES
    ('account.displayName', 'Deniz'),
    ('account.compactMode', 'true'),
    ('account.defaultPage', 'Dashboard'),
    ('account.routerSync', 'manual'),
    ('account.theme', 'dark'),
    ('account.language', 'de'),
    ('account.showHelp', 'true'),
    ('configuration.autoUpdates', 'true'),
    ('configuration.securityMode', 'Normal'),
    ('configuration.guestPasswordRotation', 'weekly');
