# Frontend-Pruefprotokoll

## Lokale Konsistenzpruefung 29.11.2026

Branch `fix/frontend-consistency`, separater Worktree `/private/tmp/nethera-frontend-consistency`, saubere Basis `796f5e2`. `git fetch origin --prune --tags` vor Beginn erfolgreich; `origin/main=1f48193` ist bereits enthalten. Die lokale Abnahme erfolgte vor Commit, Push und Rollout. Der bestehende Release-Worktree wurde nicht veraendert. Anschliessend wurde der reine Frontend-Release ausdruecklich freigegeben.

### Umfang

- Topologie: ausschliesslich neue Auswahl `Alle Geraete / Nur online` mit ausgewaehltem Zustand und den bestehenden Modell-Zahlen. Mehrfaches Anklicken invertiert die Auswahl nicht; bei Ladefehlern sind beide Optionen gesperrt und alte Zaehler entfernt. Nach Nutzerklarstellung wurden die zusaetzlichen Aenderungen an den anderen Toolbar-Buttons entfernt. Graph, Farben, Anordnung, Klassisch/Baum, Rendering und Gruppenfilter sind unveraendert.
- Schutz: dieselbe explizite Anzeigeauswahl ueber `NetheraSelect.setOnlineOnly`. Keine Aenderung an Speichern, API-Payloads, Routerbestaetigungen oder Freigabepruefungen.
- Gemeinsame Formularstile: native Select-Indikatoren, nicht schrumpfende Checkboxen, dezente Hilfstexte, Links und Badges.
- Konfiguration: gleich breite Spalten, zweispaltige kompakte Routerinformationen auf Mobilgeraeten, kurze Nebenaktionen und klar eingerahmte Bestaetigung. `configuration.js` unveraendert.

### Nachweise

| Pruefung | Ergebnis |
| --- | --- |
| Node-Tests fuer App, Website und Release-Generator | 127 erfolgreich |
| `tests/browser-smoke.cjs` | 83 Szenarien vor und nach den Anpassungen erfolgreich |
| `tests/presentation-polish-browser.cjs` | 42 Szenarien erfolgreich; alle sechs Schutz-Tabs, Entwuerfe, Tastatur, Account und Navigation |
| `tests/priority-time-browser.cjs` | Prioritaet/Bandbreite, DNS-/Werbeschutz-Schreibpfade und Router-ACKs erfolgreich |
| `tests/time-control-browser.cjs` | Speichern, Readback, Pausieren, Loeschen und stabile Formularauswahl erfolgreich |
| `tests/router-settings-browser.cjs` | Konfiguration, Dirty-State, gezielte Aenderungen, Bestaetigung, Fehler, Offline/Demo und vier Breiten erfolgreich |
| `tests/device-management-browser.cjs` | Nicos Umbenennen, Standardname, Fehlerentwurf und bestaetigte Entfernung erfolgreich |
| `tests/topology-browser.cjs` | Beide Layouts, neue Auswahl, Fehler/Wiederherstellung, Suche, Zoom/Reset, Vollbild und vier Breiten erfolgreich; nach Scope-Korrektur erneut ausgefuehrt |
| `tests/presentation-browser.cjs` | Demo/Live-Trennung, zwei Geraete mit genau einem Online-Geraet, Zaehler, Tastaturauswahl und unveraenderte Verbindungsdaten erfolgreich |
| `npm run build -- --outDir /private/tmp/nethera-consistency-build` | Erfolgreich; vorhandene Vite-Hinweise zu klassischen Script-Tags bleiben bestehen. Kein produktives Image gebaut |
| `git diff --check` | Erfolgreich |
| Scope-Pruefung | Keine Aenderungen an Website, API, Account/Login, Backend, Router, Deployment oder Topologie-Modell/Renderern |

Browser: vorhandenes Chromium 1228, gesteuert ueber die passende lokale Test-Laufzeit mit explizitem Executable-Pfad. Das per Lockfile installierte Playwright erwartet eine andere Browserrevision; deshalb wurde nur fuer diese Ausfuehrung `/private/tmp/nethera-browser-runtime.cjs` vorgeschaltet, ohne Paket-/Lockfile-Aenderungen. Screenshots fuer Desktop/Mobil sowie alle Schutz-Tabs wurden angesehen. Breiten: 320, 390, 768, 1440 px. Bilder: `/private/tmp/nethera-consistency-all`, `/private/tmp/nethera-consistency-after`, `/private/tmp/nethera-consistency-settings-final`, `/private/tmp/nethera-consistency-topology-final`.

Alle schreibenden Feature-Tests fangen ihre API-Anfragen im Browser ab. Keine Routerregel wurde dadurch geaendert. Die Tests belegen die UI-Vertraege der fuenf Features, nicht eine neue physische Routerabnahme. Echtkonto-Login, Safari-/Firefox-Volltests und OpenSpec-CLI-Validierung wurden nicht durchgefuehrt; die OpenSpec CLI ist nicht installiert.

### Vorschau und spaeterer Release

`node Applikation/tests/local-preview.cjs` startet die Vorschau nur auf `127.0.0.1:5541` (Port ueber `PORT` anpassbar). App: <http://127.0.0.1:5541/index.html?entry=website>; unveraenderte Website: <http://127.0.0.1:5541/>. Die App zeigt vorhandene Beispieldaten und ein synthetisches Demo-Konto. Kein echter Keycloak, keine echten Tokens, kein Proxy. Non-GET/HEAD-Aufrufe werden mit 405 abgelehnt; CSP beschraenkt Verbindungen und Formulare auf den lokalen Ursprung. Schreibsperre am lokalen `/api/router-settings` geprueft. Schutz-Entwuerfe bleiben im Tab, Internetzeiten und Routerkonfiguration bleiben in der Demo schreibgeschuetzt.

Der Vorschau-Server ist eine Testdatei und liegt ausserhalb der produktiven Docker-COPY-Muster. Der nach Abnahme freigegebene kompatible Release nimmt auch die neuen gemeinsamen Styles `nethera-theme.css` und `topologie.css` auf. HTML, UI-JS und Styles werden gemeinsam ausgeliefert; der lokale Vorschau-Server gehoert nicht zum Image.

### Freigegebener Frontend-Release

Erneuter Team-Abgleich ohne neue Commits; LeoCloud-/GHCR-Anleitungen aktuell, alle vier Zugangspruefungen erfolgreich. Nur Frontend freigegeben, keine Datenbankmigration, kein Backend-/Keycloak-/Routerupdate. Rollback-Digest und lesende Vorherwerte unter `~/NetheraBackups/20261129-frontend-consistency/` gesichert. Secret-Inhalte werden nicht gelesen; nur UID/Ressourcenversion fuer den Vergleich.

128 Node-Tests im Quellstand bestanden. Zusaetzlicher Release-Test rekonstruiert den laufenden Quellstand `164201c` und erlaubt genau neun ueberarbeitete Frontend-Dateien; alle anderen Produktionsdateien einschliesslich Website, Login und des gesamten generierten Backends sind bytegleich. Im kompatiblen Release bestehen alle 121 anwendbaren Tests. Der erste ungefilterte Lauf enthaelt auch fuenf `account-router.test.cjs`-Faelle zur absichtlich nicht ausgerollten Ownership-Anmeldung; diese schlagen dort erwartungsgemaess fehl und sind nur im Quellstand anwendbar. Kein Produktivcode wurde an diese Tests angepasst.

Quellcommit `813dbc3` normal auf `origin/fix/frontend-consistency` gepusht. Image `20261129-162621`, Digest `sha256:44f88784f386f2daf9af3986c3ae3dd693b914391b4061fd593808c421756964`, linux/amd64, dieselben acht Nginx-Basislayers und dieselbe Serverkonfiguration wie zuvor. Alle 83 Container-Dateien gegen den Quellstand und die Cloud-Vorherhashes geprueft: exakt die neun erlaubten UI-Dateien geaendert, keine Vorschau-/Testdatei im Image.

Alle acht Browser-Suiten gegen das fertige Image bzw. dessen identische Quelldateien bestanden: Prioritaet/Bandbreite und DNS/AdBlocker, Zeitsteuerung, Routerkonfiguration, Geraeteverwaltung, Praesentation, 42 Polish-Szenarien, beide Topologie-Layouts, 83 allgemeine Browser-Szenarien. Desktop-/Mobilbilder aus dem Release angesehen; Artefakte unter `/private/tmp/nethera-consistency-image-check/`.

Nach atomarem, mit Ressourcenversions-/Spec-Vorbedingungen geschuetztem Patch ausschliesslich des Frontend-Imagefelds erfolgreich ausgerollt. Um 17:32 Wien alle 83 produktiven Dateien ueber HTTPS per SHA-256 identisch mit dem geprueften Image; Startseite 200 und Pod-Digest identisch mit Registry. Die bereits laufenden Cache-Header fuer HTML/CSS/JS bleiben `no-cache, must-revalidate`; keine neue Cache- oder Authentifizierungslogik. Praesentationsregression, 42 Polish-Szenarien und beide Topologie-Layouts zusaetzlich an den echten Cloud-Dateien bestanden, weiterhin mit vollstaendig abgefangenen API-Testantworten.

Vorher-/Nachhervergleich bestaetigt unveraenderte fuenf geschuetzte Deployments und ihre Pods (UID, ImageID, Restartzahl), 14 weitere Ressourcen sowie vier Secret-Metadaten. Backend, Keycloak, Konten, Volumes, Datenbanken und Router wurden nicht veraendert; keine schreibenden Live-Tests oder Migrationen. Bestehender Keycloak-Discovery-Endpunkt antwortet 200, geschuetzte API ohne Anmeldung erwartungsgemaess 401. Erneuter echter Passwort-Login und physische Routerwirkung sind bei diesem UI-Rollout nicht getestet. Rollback, genaue Images und Reproduktionsbefehl stehen in `deploy/leocloud/README.md`; OpenSpec-CLI-Validierung bleibt mangels installierter CLI offen.

Die folgenden Abschnitte dokumentieren ausschliesslich den historischen Stand vom 19.11.2026.

Datum: 19.11.2026. Branch: `fix/frontend-presentation-polish`, urspruengliche Basis: `94b7009`.
Status: lokal umgesetzt und angesehen, anschliessend zusammen mit der beauftragten Topologie-Integration aus `8382f01` als reines Frontend ausgerollt. Details: `deploy/leocloud/README.md`, Image `20261119-105348`. Die folgenden Abschnitte halten den jeweiligen Zwischenstand fest; die manuelle Echtkonto-Pruefung bleibt offen.

Team-Abgleich: `git fetch origin --prune --tags` meldete `origin/main=0d08547` und den neuen Vorschlagsbranch `router-time-limits=5bf6e67`. Die 35 uncommittierten Dateien wurden zusaetzlich unter `/private/tmp/nethera-release-2026-11-19T10-27-57-052Z` gesichert; Manus ausschliesslich neue OpenSpec-/Mockup-Dateien wurden anschliessend per Fast-Forward uebernommen. Keine fremden Commits ersetzt, keine Backend-Aenderungen integriert. Der Entwurf `topology-visual-refresh` ist noch keine fertige App-Implementierung; die gewuenschte Auswahl bleibt bis zur Klaerung offen. Cache-Version fuer die geaenderten Frontend-Assets: `20261119-polish`.

## Ergebnis

Nachtraegliche Freigabe: Der Nutzer hat die Implementierung von Manus Klassisch-/Baum-Plan und den gemeinsamen Frontend-Rollout ausdruecklich angefordert. Die zuvor offene Klaerung ist damit erledigt. Umsetzung und Tests stehen separat in [topology-visual-refresh/verification.md](../topology-visual-refresh/verification.md); die unten stehende unveraenderte Topologie bezieht sich nur auf den urspruenglichen Polish-Scope.

- Bestehende Nethera-Farben, Seitenaufteilung und Funktionen bleiben erhalten.
- Schutz: kompakter Bearbeitungsstatus, weniger doppelte Angaben, ruhigere Listen; lokale Aenderungen werden gezielt gekennzeichnet, auch beim Entfernen einer Zuweisung.
- Prioritaeten: nicht gemeldete Werte bleiben unbekannt; unveraenderte Beispiele werden nicht als eigene lokale Aenderungen bezeichnet.
- Internetzeiten: Vorschau passt sich ihrem Inhalt an; weniger verschachtelte Rahmen, Routerbestaetigung bleibt sichtbar.
- Konfiguration: kompakte Router-/Speicherinformation, einheitlichere Formularzeilen.
- Status: fehlende Telemetrie ist neutral und nicht null Geraete oder bestaetigt offline.
- Datenverkehr: alle Tabellenspalten auf Mobilgeraeten lesbar; Download-/Upload-Legende.

## Automatische Pruefungen

| Pruefung | Ergebnis |
| --- | --- |
| `npm test` in `Applikation` | 120 Tests erfolgreich, einschliesslich der nachtraeglichen Demo-Hinweis-Pruefungen |
| `tests/browser-smoke.cjs` | 83 Browser-Szenarien erfolgreich |
| `tests/presentation-polish-browser.cjs` | 42 gezielte Szenarien erfolgreich |
| `tests/presentation-browser.cjs` | Demo-Opt-in, normale Konten, Datenquellenwechsel und lokale Entwuerfe erfolgreich |
| Docker-Build mit bestehendem Frontend-Dockerfile | erfolgreich; nur lokales Image `nethera-frontend:presentation-polish-local` |
| Bestehendes lokales Keycloak | Vorschau-Redirect akzeptiert; bestehende Sitzung sichtbar und Abmelden erfolgreich; dokumentierte Standardanmeldung fuer `demo` beim manuellen Folgecheck abgewiesen |
| `git diff --check` | erfolgreich |
| Scope-Vergleich | 212 ausgeschlossene Dateien unveraendert, darunter Topologie, Website, Backend, Router und Deployment |

Browser: Chromium, Breiten 320/390/768/1440 px. Alle API-Anfragen in den Interaktionstests werden abgefangen; keine Testschreibzugriffe erreichen Backend oder Router. Screenshots wurden fuer Dashboard, Clients, Status, Schutz, Internetzeiten, Datenverkehr, Konfiguration, Account und Navigation angesehen. Alle sechs Schutz-Tabs und die Gruppenverwaltung sind zusaetzlich auf schmalen Displays geprueft. Die Navigationspruefung wartet auf das Ende der Breitenanimation (Desktop 248/72 px, mobil volle Breite).

Wiederholung gegen einen lokalen Frontend-Server mit installiertem Playwright/Chromium:

```sh
cd Applikation
npm test
NETHERA_TEST_URL=http://127.0.0.1:5500/presentation-preview node tests/browser-smoke.cjs
NETHERA_TEST_URL=http://127.0.0.1:5500/presentation-preview node tests/presentation-polish-browser.cjs
NETHERA_TEST_URL=http://127.0.0.1:5500/presentation-preview node tests/presentation-browser.cjs
```

`NETHERA_SCREENSHOTS` setzt optional den Ausgabeordner. Auf diesem Mac wurde die bereitgestellte Playwright-Laufzeit mit ihrem Chromium verwendet. Bilder liegen temporaer unter `/private/tmp/nethera-polish/screenshots` und `/private/tmp/nethera-polish/detail-screenshots`, nicht im Git-Repository.

## Lokale Vorschau

Designabnahme ohne Anmeldung: http://127.0.0.1:5501/index.html?entry=website&demo=1

Nach fehlgeschlagener Anmeldung am bestehenden Demokonto wurde ein separater Loopback-Server unter `/private/tmp/nethera-polish/demo-server.cjs` gestartet. Er liefert dieselben statischen Vorschau-Dateien, eine rein synthetische Demo-Identitaet und lokale API-Fixtures aus. Keine echten Tokens, kein Proxy, keine Aenderungen am Keycloak oder produktiven Authentifizierungscode. Alle Methoden ausser GET/HEAD werden mit 405 abgelehnt; echte `/api/`-Routen existieren nicht. Die Content-Security-Policy beschraenkt Netzwerkverbindungen auf den eigenen Ursprung. Start bei freiem Port: `node /private/tmp/nethera-polish/demo-server.cjs`. Diese temporaere Laufzeit gehoert nicht zum Release.

Manuell sichtbar geprueft: Dashboard mit acht Geraeten und Diagrammen; Topologie mit acht Knoten und Gruppenlegende; Schutz mit Gruppen-/Vorlagenzuweisungen; Internetzeiten mit vier Beispielregeln; schreibgeschuetztes und klar gekennzeichnetes Beispielkonto. HTTP-Pruefung bestaetigt lesbare Fixtures (200), abgelehnte Schreibzugriffe (405), fehlende reale API (404) und gesetzte Netzwerk-CSP. Im eingebetteten Browser wurde Fullscreen verweigert und der vorgesehene Hinweis angezeigt; Safari/Chrome-Vollbild bleibt bei der manuellen Sichtabnahme zu pruefen. Die urspruengliche lokale Demo-Anmeldung ist weiterhin offen.

Integration mit echter lokaler Anmeldung:

URL: http://127.0.0.1:5500/presentation-preview/index.html

Die Vorschau ist ein separater Unterordner im bereits laufenden lokalen Frontend-Container. Die bisherigen Seiten unter `/` und `/index.html` wurden nicht ersetzt. Der Pfad nutzt die bereits zugelassene lokale Keycloak-Adresse; Realm, Konten und Passwoerter wurden nicht veraendert. Nach einem Neuerstellen des Frontend-Containers muss die temporaere Vorschau erneut bereitgestellt werden.

Wichtig fuer die spaetere Integration: Der lokale Vorschau-Build verwendet weiterhin die kompatible `account.js` aus dem vorigen Frontend-Release (Basis `c88bfd3`, mit bestehender Demo-Logout-Bereinigung). Die im Repository neuere Router-Ownership-Anmeldung benoetigt die passende Backend-Version. Diese wurde bewusst weder zurueckgesetzt noch ausgerollt. Details stehen im Release-Eintrag vom 19.11.2026 in `deploy/leocloud/README.md`.

## Grenzen und Freigabe

Nachtrag zur Demo-Anzeige: Lange Demo-/Nur-Ansicht-Hinweise werden nicht mehr auf jeder Seite wiederholt. Die App kennzeichnet den Modus einmal dezent beim Logo, einzeln geoeffnete Seiten mit dem kurzen Label `Demo`. Echte Fehler, Live-/Unbekannt-Hinweise und lokale Entwurfsstatus bleiben sichtbar. Topologie-Aenderung hier ausschliesslich: redundante Demo-Bildunterschrift entfernt, kein Design- oder Funktionsumbau. 120 JavaScript-Tests und die erweiterten Praesentationsregressionen fuer acht Seiten sowie Demo/Live-Wechsel bestanden; kein API-Schreibzugriff. Die bisherige Scope-Pruefung oben bezieht sich auf den Stand vor diesem Text-Nachtrag.

- `npm run build` konnte mangels installierter Vite-Binaerdatei nicht starten. Der tatsaechlich verwendete statische Nginx-/Docker-Build war erfolgreich; keine Abhaengigkeiten wurden nachinstalliert.
- OpenSpec CLI ist nicht installiert. Struktur und Verlinkungen sind vorbereitet; `openspec validate frontend-presentation-polish --strict` bleibt offen.
- Kein erfolgreicher neuer Login mit Passwort: Die dokumentierte Standardanmeldung fuer das lokale Demokonto wurde beim manuellen Folgecheck abgewiesen. Anmeldung an Deniz uebergeben; keine Konten oder Passwoerter geaendert. Physische Routeraktionen bleiben ungetestet. Fixture-Tests sind keine Garantie fuer jede Netzwerk-/Hardwarekonstellation und keine End-to-End-Abnahme von #23/#24/#25/#27.
- Keine Aenderung an Manus Topologie-Design. Bereits vorher vorhandene Topologie-/Release-Aenderungen bleiben getrennt vom Polish-Scope erhalten.
- Die Cache-Version wurde fuer den angefragten Frontend-Release aktualisiert; neue Image-Metadaten erst nach erfolgreichem Rollout eintragen. Vor jedem Push Team-Stand erneut abrufen und ohne Force-Push arbeiten.

## Kurzer Praesentationscheck

1. Mit bestehendem Konto anmelden und auf dem Vorfuehrgeraet Navigation, Abmelden und erneutes Anmelden testen.
2. Bei verbundenem Router den Live-Hinweis und echte Geraetenamen zeigen; keine Demodaten als Routerdaten darstellen.
3. Eine lokale Gruppe/Vorlage zuweisen, den Entwurfs-Hinweis zeigen, neu laden und danach den Entwurf verwerfen. Keine Routerwirkung versprechen.
4. Internetzeiten und Werbeschutz nur mit ihrem tatsaechlichen Bestaetigungsstatus vorfuehren; kein neues Feature als fertig praesentieren.
5. Manus Topologie separat mit ihm abstimmen. Nach einem genehmigten Rollout denselben Kurztest auf LeoCloud wiederholen.
